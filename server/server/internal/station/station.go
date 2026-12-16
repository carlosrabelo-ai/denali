// Package station wires configuration, settings persistence, spool queues,
// the release station and admin web servers, and the polling hold agent.
package station

import (
	"context"
	"errors"
	"log"
	"net"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/carlosrabelo/denali/server/server/internal/admin"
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

type webHost struct {
	label   string
	handler http.Handler

	mu    sync.Mutex
	addr  string
	bound string
	srv   *http.Server
}

func newWebHost(label string, handler http.Handler) *webHost {
	return &webHost{label: label, handler: handler}
}

func (h *webHost) Listen(addr string) error {
	addr = strings.TrimSpace(addr)
	if addr == "" {
		return errors.New("listen address is required")
	}

	h.mu.Lock()
	if h.srv != nil && h.addr == addr {
		h.mu.Unlock()
		return nil
	}

	ln, err := net.Listen("tcp", addr)
	if err != nil {
		h.mu.Unlock()
		return err
	}

	next := &http.Server{
		Handler:           h.handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
	}
	old := h.srv
	h.srv = next
	h.addr = addr
	h.bound = ln.Addr().String()
	bound := h.bound
	h.mu.Unlock()

	go func() {
		if err := next.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Printf("%s: %v", h.label, err)
		}
	}()
	log.Printf("%s at %s", h.label, settings.PageURL(bound))

	if old != nil {
		go func(s *http.Server) {
			shutCtx, shutCancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer shutCancel()
			_ = s.Shutdown(shutCtx)
		}(old)
	}
	return nil
}

func (h *webHost) Addr() string {
	h.mu.Lock()
	defer h.mu.Unlock()

	return h.bound
}

func (h *webHost) Close() error {
	h.mu.Lock()
	old := h.srv
	h.srv = nil
	h.addr = ""
	h.bound = ""
	h.mu.Unlock()

	if old == nil {
		return nil
	}
	shutCtx, shutCancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer shutCancel()
	return old.Shutdown(shutCtx)
}

type addressBinder struct {
	station *webHost
	admin   *webHost
}

func (b addressBinder) Listen(addr string) error {
	if b.station == nil {
		return nil
	}
	return b.station.Listen(addr)
}

func (b addressBinder) ListenAdmin(addr string) error {
	if b.admin == nil {
		return nil
	}
	return b.admin.Listen(addr)
}

// Run loads settings, opens the active virtual print queue, serves the release
// station and admin UIs when configured, and runs the hold agent until ctx is cancelled.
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
		memCat := demoCatalog(cur)
		memCat.SetOutputDir(demoPDFDir(roots))
		catalog = memCat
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

	adminPage := admin.New(cfg, live, catalog, nil, board, nil)
	adminPage.Watch(queue)

	stationHost := newWebHost("release station", page)
	adminHost := newWebHost("administration", adminPage)
	defer func() { _ = stationHost.Close() }()
	defer func() { _ = adminHost.Close() }()

	page.UseAdminURL(func() string { return settings.PageURL(adminHost.Addr()) })
	adminPage.UseStationURL(func() string { return settings.PageURL(stationHost.Addr()) })
	adminPage.Bind(addressBinder{station: stationHost, admin: adminHost})

	ag = agent.New(queue, notify.Log{}, cfg.Interval)
	ag.Watch(board)

	listenAddr := strings.TrimSpace(cur.Listen)
	if listenAddr == "" {
		listenAddr = strings.TrimSpace(cfg.Listen)
	}
	adminAddr := strings.TrimSpace(cur.AdminListen)
	if adminAddr == "" {
		adminAddr = strings.TrimSpace(cfg.Admin)
	}

	if listenAddr != "" {
		if err := stationHost.Listen(listenAddr); err != nil {
			return err
		}
	}
	if adminAddr != "" {
		if err := adminHost.Listen(adminAddr); err != nil {
			return err
		}
	}

	return ag.Run(ctx)
}

func demoPDFDir(roots paths.Roots) string {
	if filepath.Base(roots.Data) == "data" {
		return filepath.Join(filepath.Dir(roots.Data), "pdf")
	}
	return filepath.Join(roots.Data, "pdf")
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

func resolveRoots(cfg config.Config) paths.Roots {
	def := paths.Default()
	if cfg.SettingsPath == "" || filepath.Clean(cfg.SettingsPath) == filepath.Clean(def.Settings()) {
		return def
	}
	dir := filepath.Dir(cfg.SettingsPath)
	return paths.Roots{Config: dir, Data: dir}
}
