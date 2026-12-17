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

	"github.com/carlosrabelo/denali/server/server/internal/account"
	"github.com/carlosrabelo/denali/server/server/internal/admin"
	"github.com/carlosrabelo/denali/server/server/internal/agent"
	"github.com/carlosrabelo/denali/server/server/internal/api"
	"github.com/carlosrabelo/denali/server/server/internal/config"
	"github.com/carlosrabelo/denali/server/server/internal/demo"
	"github.com/carlosrabelo/denali/server/server/internal/desk"
	"github.com/carlosrabelo/denali/server/server/internal/directory"
	"github.com/carlosrabelo/denali/server/server/internal/forward"
	"github.com/carlosrabelo/denali/server/server/internal/gate"
	"github.com/carlosrabelo/denali/server/server/internal/job"
	"github.com/carlosrabelo/denali/server/server/internal/notify"
	"github.com/carlosrabelo/denali/server/server/internal/pass"
	"github.com/carlosrabelo/denali/server/server/internal/paths"
	"github.com/carlosrabelo/denali/server/server/internal/printers"
	"github.com/carlosrabelo/denali/server/server/internal/record"
	"github.com/carlosrabelo/denali/server/server/internal/session"
	"github.com/carlosrabelo/denali/server/server/internal/settings"
	"github.com/carlosrabelo/denali/server/server/internal/spool"
	"github.com/carlosrabelo/denali/server/server/internal/stamp"
	"github.com/carlosrabelo/denali/server/server/internal/web"
)

const (
	defaultSyncMinutes   = 15
	directorySyncTimeout = 20 * time.Second
	defaultKeepDays      = 7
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
	blocks, err := record.OpenBlocks(roots.Blocks())
	if err != nil {
		return err
	}
	if len(cur.Blocked) > 0 {
		for _, blockedUser := range cur.Blocked {
			if account.Name(blockedUser) != "" {
				if err := blocks.Add(blockedUser); err != nil {
					return err
				}
			}
		}
		cur.Blocked = nil
		changed = true
	}
	if changed {
		if err := live.Save(cur); err != nil {
			return err
		}
	}

	book := directory.NewBook()
	var lookupDir func() directory.Directory
	if cfg.Demo {
		items, passwords := demoAccounts(sample)
		var demoDir *directory.Memory
		if len(items) > 0 {
			demoDir = directory.FromAccounts(items, passwords)
			book.Replace(items, time.Now().UTC())
		} else {
			demoDir = directory.Demo()
			if demoItems, syncErr := demoDir.Sync(ctx, ""); syncErr == nil {
				book.Replace(demoItems, time.Now().UTC())
			}
		}
		lookupDir = func() directory.Directory { return demoDir }
	} else {
		savedAccounts, loadErr := record.LoadAccounts(roots.Accounts())
		if loadErr != nil {
			log.Printf("load accounts: %v", loadErr)
		} else if !savedAccounts.At.IsZero() || len(savedAccounts.Accounts) > 0 {
			book.Replace(toDirectoryAccounts(savedAccounts.Accounts), savedAccounts.At)
		}
		lookupDir = func() directory.Directory { return openDirectory(live.Get()) }
	}
	dir := &directory.Current{Lookup: lookupDir}

	prints, err := record.OpenPrints(roots.Prints())
	if err != nil {
		return err
	}
	quotas, err := record.OpenQuotas(roots.Quotas())
	if err != nil {
		return err
	}

	quotaPermit := func(item job.Job) (bool, string) {
		rule, ok := quotas.RuleFor(item.User, book.Groups(item.User)...)
		if !ok {
			return true, ""
		}
		used := prints.Used(item.User, record.Start(time.Now().UTC(), rule.Period))
		if used+item.TotalPages > rule.Pages {
			return false, "quota"
		}
		return true, ""
	}

	sessions := session.New()
	passes := pass.New()

	decision := &gate.Gate{
		Dir:      dir,
		Book:     book,
		Sessions: sessions,
		Denied:   blocks.Has,
		Quota:    quotaPermit,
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
		Queue:    queue,
		Catalog:  catalog,
		Live:     live,
		Board:    board,
		Virtual:  queue.Name,
		Prints:   prints,
		FilesDir: roots.Files(),
		Record:   func() bool { return live.Get().RecordPrints },
		Keep:     func() bool { return live.Get().KeepFiles },
		KeepDays: func() int {
			s := live.Get()
			if !s.KeepFiles && s.KeepDays <= 0 {
				return defaultKeepDays
			}
			return s.KeepDays
		},
	}

	page := web.New(queue, board)
	page.UsePasses(passes)
	page.UsePassword(func() string { return live.Get().StationPassword })
	page.UseDirectory(lookupDir)
	page.UseStaff(func(user string) bool { return account.Listed(live.Get().Administrators, user) })
	page.UsePermit(quotaPermit)
	page.UseRemain(func(user string) (uint32, bool) {
		rule, ok := quotas.RuleFor(user, book.Groups(user)...)
		if !ok {
			return 0, false
		}
		used := prints.Used(user, record.Start(time.Now().UTC(), rule.Period))
		if used >= rule.Pages {
			return 0, true
		}
		return rule.Pages - used, true
	})
	page.UseSpend(func(user string) web.Spend {
		rule, ok := quotas.RuleFor(user, book.Groups(user)...)
		period := "month"
		var limit uint32
		if ok {
			period = rule.Period
			limit = rule.Pages
		}
		start := record.Start(time.Now().UTC(), period)
		return web.Spend{
			Pages:  prints.Used(user, start),
			Limit:  limit,
			Period: period,
			Items:  prints.List(user, start, time.Time{}),
		}
	})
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

	adminPage := admin.New(cfg, live, catalog, sessions, board, dir)
	adminPage.Watch(queue)
	adminPage.UseBook(book)
	adminPage.UseBlocks(blocks)
	adminPage.UsePrints(prints, roots.Files())
	adminPage.UseQuotas(quotas)
	adminPage.UseSync(func(reqCtx context.Context) error {
		return syncOnce(reqCtx, dir, live, book, roots.Accounts(), cfg.Demo)
	})

	var stationHost *webHost
	apiServer := &api.Server{
		Dir:      dir,
		Sessions: sessions,
		Usage: func(user string) api.Report {
			rule, ok := quotas.RuleFor(user, book.Groups(user)...)
			period := "month"
			var limit uint32
			if ok {
				period = rule.Period
				limit = rule.Pages
			}
			start := record.Start(time.Now().UTC(), period)
			items := prints.List(user, start, time.Time{})
			df := stamp.Key(live.Get().DateFormat)
			lines := make([]api.Line, 0, len(items))
			for _, item := range items {
				lines = append(lines, api.Line{
					When:     stamp.Format(df, item.At),
					Document: item.Document,
					Pages:    item.Pages,
					Printer:  item.Printer,
				})
			}
			return api.Report{
				Ok:     true,
				User:   account.Name(user),
				Pages:  prints.Used(user, start),
				Limit:  limit,
				Period: period,
				Prints: lines,
			}
		},
		Held: func() []api.HeldJob {
			entries, _ := board.Snapshot()
			out := make([]api.HeldJob, 0, len(entries))
			for _, entry := range entries {
				if entry.Job.Spooling() {
					continue
				}
				out = append(out, api.HeldJob{
					ID:       entry.Job.ID,
					User:     entry.Job.User,
					Machine:  entry.Job.Machine,
					Document: entry.Job.Document,
					Pages:    entry.Job.TotalPages,
					Reason:   entry.Note,
				})
			}
			return out
		},
		Passes: passes,
		Page:   func() string { return settings.PageURL(stationHost.Addr()) },
	}

	stationHost = newWebHost("release station", stationRoutes(page, apiServer))
	adminHost := newWebHost("administration", adminPage)
	defer func() { _ = stationHost.Close() }()
	defer func() { _ = adminHost.Close() }()

	page.UseAdminURL(func() string { return settings.PageURL(adminHost.Addr()) })
	adminPage.UseStationURL(func() string { return settings.PageURL(stationHost.Addr()) })
	adminPage.Bind(addressBinder{station: stationHost, admin: adminHost})

	ag = agent.New(queue, notify.Log{}, cfg.Interval)
	ag.Watch(board)
	ag.Route(decision, fwd)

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

	syncCtx, stopSync := context.WithCancel(ctx)
	var syncWG sync.WaitGroup
	syncWG.Add(1)
	go func() {
		defer syncWG.Done()
		syncDirectory(syncCtx, dir, live, book, roots.Accounts(), cfg.Demo)
	}()
	defer func() {
		stopSync()
		syncWG.Wait()
	}()

	return ag.Run(ctx)
}

func stationRoutes(page, clientAPI http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if clientAPI != nil && strings.HasPrefix(r.URL.Path, "/api/") {
			clientAPI.ServeHTTP(w, r)
			return
		}
		if page != nil {
			page.ServeHTTP(w, r)
			return
		}
		http.NotFound(w, r)
	})
}

func demoAccounts(sample demo.File) ([]directory.Account, map[string]string) {
	items := make([]directory.Account, 0, len(sample.Accounts))
	passwords := make(map[string]string, len(sample.Accounts))
	for _, acc := range sample.Accounts {
		name := account.Name(acc.User)
		if name == "" {
			continue
		}
		items = append(items, directory.Account{
			User:     name,
			Display:  strings.TrimSpace(acc.Display),
			Disabled: !acc.Enabled,
		})
		if acc.Password != "" {
			passwords[strings.ToLower(name)] = acc.Password
		}
	}
	return items, passwords
}

func openDirectory(s settings.Settings) directory.Directory {
	if strings.TrimSpace(s.LDAPURL) == "" {
		return nil
	}
	return &directory.LDAP{
		URL:          strings.TrimSpace(s.LDAPURL),
		BaseDN:       strings.TrimSpace(s.LDAPBase),
		BindDN:       strings.TrimSpace(s.LDAPBind),
		BindPassword: s.LDAPPassword,
		Domain:       strings.TrimSpace(s.LDAPDomain),
	}
}

func toDirectoryAccounts(items []record.Account) []directory.Account {
	out := make([]directory.Account, len(items))
	for i, item := range items {
		out[i] = directory.Account{
			User:     item.User,
			Display:  item.Display,
			Disabled: item.Disabled,
			Groups:   append([]string(nil), item.Groups...),
		}
	}
	return out
}

func toRecordAccounts(items []directory.Account) []record.Account {
	out := make([]record.Account, len(items))
	for i, item := range items {
		out[i] = record.Account{
			User:     item.User,
			Display:  item.Display,
			Disabled: item.Disabled,
			Groups:   append([]string(nil), item.Groups...),
		}
	}
	return out
}

func syncInterval(s settings.Settings) time.Duration {
	minutes := s.SyncMinutes
	if minutes <= 0 {
		minutes = defaultSyncMinutes
	}
	return time.Duration(minutes) * time.Minute
}

func syncOnce(
	ctx context.Context,
	dir directory.Directory,
	live *settings.Live,
	book *directory.Book,
	accountsPath string,
	isDemo bool,
) error {
	cur := live.Get()
	if !isDemo && strings.TrimSpace(cur.LDAPURL) == "" {
		return nil
	}
	syncCtx, cancel := context.WithTimeout(ctx, directorySyncTimeout)
	defer cancel()

	items, err := dir.Sync(syncCtx, strings.TrimSpace(cur.LDAPGroup))
	if err != nil {
		book.Fail(err)
		log.Printf("directory sync: %v", err)
		return err
	}

	now := time.Now().UTC()
	book.Replace(items, now)
	file := record.AccountFile{
		At:       now,
		Accounts: toRecordAccounts(items),
	}
	if err := record.SaveAccounts(accountsPath, file); err != nil {
		log.Printf("save accounts: %v", err)
	}
	return nil
}

func syncDirectory(
	ctx context.Context,
	dir directory.Directory,
	live *settings.Live,
	book *directory.Book,
	accountsPath string,
	isDemo bool,
) {
	_ = syncOnce(ctx, dir, live, book, accountsPath, isDemo)

	for {
		timer := time.NewTimer(syncInterval(live.Get()))
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
			_ = syncOnce(ctx, dir, live, book, accountsPath, isDemo)
		}
	}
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
