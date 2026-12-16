// Package station wires configuration, settings persistence, spool queues,
// the release station board/web server, and the polling hold agent.
package station

import (
	"context"
	"errors"
	"log"
	"net"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"github.com/carlosrabelo/denali/server/server/internal/agent"
	"github.com/carlosrabelo/denali/server/server/internal/config"
	"github.com/carlosrabelo/denali/server/server/internal/demo"
	"github.com/carlosrabelo/denali/server/server/internal/desk"
	"github.com/carlosrabelo/denali/server/server/internal/forward"
	"github.com/carlosrabelo/denali/server/server/internal/job"
	"github.com/carlosrabelo/denali/server/server/internal/notify"
	"github.com/carlosrabelo/denali/server/server/internal/paths"
	"github.com/carlosrabelo/denali/server/server/internal/printers"
	"github.com/carlosrabelo/denali/server/server/internal/settings"
	"github.com/carlosrabelo/denali/server/server/internal/spool"
	"github.com/carlosrabelo/denali/server/server/internal/web"
)

// Run loads settings, opens the active virtual print queue, serves the release
// station UI when configured, and runs the hold polling agent until ctx is cancelled.
func Run(ctx context.Context, cfg config.Config) error {
	var sample demo.File
	if cfg.Demo {
		var err error
		sample, err = demo.Load(cfg.DemoPath)
		if err != nil {
			return err
		}
	}

	roots := resolveRoots(cfg)
	settingsPath := cfg.SettingsPath
	if settingsPath == "" {
		settingsPath = roots.Settings()
	}

	live, err := settings.Open(settingsPath)
	if err != nil {
		return err
	}

	cur := live.Get()
	changed := cur.ApplyInitial()
	if cfg.Demo {
		if cur.Virtual == "" && sample.Virtual != "" {
			cur.Virtual = sample.Virtual
			changed = true
		}
		if cur.Real == "" && sample.Real != "" {
			cur.Real = sample.Real
			changed = true
		}
	}
	if changed {
		if err := live.Save(cur); err != nil {
			return err
		}
	}

	var name string
	var initial spool.Queue
	switch {
	case cfg.Demo:
		name = cur.Virtual
		initial = spool.NewMemory(sample.QueueJobs()...)
	case cur.Virtual == "":
		initial = spool.Idle{}
	default:
		name = cur.Virtual
		opened, err := spool.Open(name)
		if err != nil {
			return err
		}
		initial = opened
	}

	board := desk.New(name)
	var ag *agent.Agent
	queue := spool.NewFollow(
		name,
		initial,
		cfg.Demo,
		func() string { return live.Get().Virtual },
		spool.Open,
		func(next string) {
			if ag != nil {
				ag.Reset()
			}
			board.Rename(next)
		},
	)
	defer queue.Close()

	if name == "" {
		log.Printf("no queue selected")
	} else {
		log.Printf("watching queue %s", name)
	}

	var catalog printers.Catalog
	if cfg.Demo {
		catalog = demoCatalog(cur)
	} else {
		catalog = printers.System()
	}

	fwd := &forward.Forwarder{
		Queue:   queue,
		Catalog: catalog,
		Live:    live,
		Board:   board,
		Virtual: queue.Name,
	}

	page := web.New(queue, board)
	page.UsePassword(func() string { return live.Get().StationPassword })
	page.UseLanguage(func() string { return live.Get().Language })
	page.UseDate(func() string { return live.Get().DateFormat })
	page.UseRelease(func(sendCtx context.Context, item job.Job) error {
		if err := fwd.Send(sendCtx, item); err != nil {
			return err
		}
		log.Printf(
			"[FORWARDED] JobID: %d | User: %s | Host: %s | Doc: %s",
			item.ID,
			item.User,
			item.Machine,
			item.Document,
		)
		return nil
	})

	ag = agent.New(queue, notify.Log{}, cfg.Interval)
	ag.Watch(board)

	listenAddr := strings.TrimSpace(cur.Listen)
	if listenAddr == "" {
		listenAddr = strings.TrimSpace(cfg.Listen)
	}
	if listenAddr == "" {
		return ag.Run(ctx)
	}

	return serveAndRun(ctx, listenAddr, page, ag)
}

func demoCatalog(cur settings.Settings) *printers.Memory {
	var list []printers.Printer
	if cur.Virtual != "" {
		list = append(list, printers.Printer{Name: cur.Virtual, Shared: true})
	}
	if cur.Real != "" && !strings.EqualFold(cur.Real, cur.Virtual) {
		list = append(list, printers.Printer{Name: cur.Real, Shared: false})
	}
	return printers.NewMemory(list)
}

func serveAndRun(ctx context.Context, addr string, handler http.Handler, ag *agent.Agent) error {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}

	srv := &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
	}
	log.Printf("release station at %s", settings.PageURL(ln.Addr().String()))

	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	serveErr := make(chan error, 1)
	go func() {
		err := srv.Serve(ln)
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			serveErr <- err
			cancel()
			return
		}
		serveErr <- nil
	}()

	agentErr := ag.Run(runCtx)

	shutCtx, shutCancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer shutCancel()
	_ = srv.Shutdown(shutCtx)

	httpErr := <-serveErr
	if agentErr != nil {
		return agentErr
	}
	return httpErr
}

func resolveRoots(cfg config.Config) paths.Roots {
	def := paths.Default()
	if cfg.SettingsPath == "" || filepath.Clean(cfg.SettingsPath) == filepath.Clean(def.Settings()) {
		return def
	}
	dir := filepath.Dir(cfg.SettingsPath)
	return paths.Roots{Config: dir, Data: dir}
}
