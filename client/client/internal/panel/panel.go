package panel

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/subtle"
	_ "embed"
	"encoding/hex"
	"errors"
	"fmt"
	"html/template"
	"log"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/carlosrabelo/denali/client/client/internal/config"
	"github.com/carlosrabelo/denali/client/client/internal/form"
	"github.com/carlosrabelo/denali/client/client/internal/identity"
	"github.com/carlosrabelo/denali/client/client/internal/register"
	"github.com/carlosrabelo/denali/client/client/internal/run"
	"github.com/carlosrabelo/denali/client/client/internal/tray"
)

const (
	maxBodyBytes  = 1 << 16
	leaveTimeout  = 4 * time.Second
	actionTimeout = 5 * time.Second
)

//go:embed page.html
var pageHTML string

//go:embed theme.css
var themeCSS string

var pageTmpl = template.Must(template.New("page.html").Parse(pageHTML))

// Page manages workstation connection state, tray dialogs, and the loopback HTTP panel.
type Page struct {
	ctx      context.Context
	quit     func()
	path     string
	csrf     string
	machine  string
	interval time.Duration
	joined   func() bool
	notify   func([]register.Hold)

	openMu sync.Mutex

	mu          sync.RWMutex
	server      string
	user        string
	signedIn    bool
	client      register.Client
	stopSession context.CancelFunc
	sessionDone <-chan struct{}
	errMsg      string
	onChange    func()
}

type pageData struct {
	Lang          string
	Style         template.CSS
	CSRF          string
	SignedIn      bool
	NeedPassword  bool
	Lead          string
	ServerLabel   string
	UserLabel     string
	PasswordLabel string
	PasswordNote  string
	ConnectLabel  string
	LeaveLabel    string
	QuitLabel     string
	Server        string
	User          string
	Error         string
	Status        form.Status
}

// New constructs a Page backed by saved preferences at path.
func New(ctx context.Context, quit func(), path string) *Page {
	if ctx == nil {
		ctx = context.Background()
	}
	prefs := loadPrefs(path)
	host, _ := os.Hostname()
	return &Page{
		ctx:      ctx,
		quit:     quit,
		path:     path,
		csrf:     randomToken(16),
		machine:  strings.TrimSpace(host),
		interval: time.Minute,
		joined:   identity.Joined,
		notify:   defaultNotice,
		server:   prefs.Server,
		user:     prefs.User,
	}
}

// Run launches the workstation tray loop, falling back to a native window if no tray is available.
func Run(ctx context.Context, cfg config.Config) error {
	detachConsole()

	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	p := New(runCtx, cancel, DefaultPath())
	if m := strings.TrimSpace(cfg.Machine); m != "" {
		p.machine = m
	}
	if cfg.Interval > 0 {
		p.interval = cfg.Interval
	}
	defer p.Leave()

	if cfg.Demo && strings.TrimSpace(cfg.Server) != "" && strings.TrimSpace(cfg.User) != "" {
		if err := p.Connect(cfg.Server, cfg.User, cfg.Password); err != nil {
			log.Printf("demo sign-in: %v", err)
		}
	}

	menu := tray.Menu{
		OpenLabel: func() string {
			if p.SignedIn() {
				return phrase("status")
			}
			return phrase("connect")
		},
		ExtraLabel: func() string {
			if p.SignedIn() {
				return phrase("station")
			}
			return ""
		},
		QuitLabel: phrase("quit"),
		OnOpen: func() {
			_ = p.OpenDialog()
		},
		OnExtra: func() {
			if err := p.OpenStation(); err != nil {
				_ = form.Alert("Denali", err.Error())
			}
		},
		OnQuit: func() {
			p.Leave()
			cancel()
		},
		Bind: p.bindUpdate,
	}

	err := tray.Run(runCtx, menu)
	if err == nil || errors.Is(err, context.Canceled) {
		return nil
	}

	dlgErr := p.OpenDialog()
	if p.SignedIn() {
		<-runCtx.Done()
		return nil
	}
	if dlgErr != nil {
		return dlgErr
	}
	return nil
}

// SignedIn reports whether a workstation session is currently active.
func (p *Page) SignedIn() bool {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.signedIn
}

// Connect authenticates against server, starts the renewal loop, and saves non-secret preferences.
func (p *Page) Connect(server, user, password string) error {
	server = strings.TrimSpace(server)
	user = strings.TrimSpace(user)
	if server == "" || user == "" {
		return errors.New(phrase("missing"))
	}

	wifi := !p.isJoined()
	if wifi {
		if !register.Reachable(p.ctx, server) {
			return errors.New(phrase("server_down"))
		}
		if strings.TrimSpace(password) == "" {
			return errors.New(phrase("missing"))
		}
	}

	p.Leave()

	sessionCtx, stop := context.WithCancel(p.ctx)
	done := make(chan struct{})
	readyCh := make(chan struct{})
	var readyOnce sync.Once
	errCh := make(chan error, 1)

	cfg := config.Config{
		Server:   server,
		Machine:  p.machine,
		WiFi:     wifi,
		User:     user,
		Password: password,
		Interval: p.interval,
		Ready: func(c register.Client) {
			p.mu.Lock()
			p.client = c
			p.mu.Unlock()
			readyOnce.Do(func() {
				close(readyCh)
			})
		},
		Notice: p.notify,
	}

	go func() {
		defer close(done)
		errCh <- run.Run(sessionCtx, cfg)
	}()

	select {
	case <-readyCh:
	case err := <-errCh:
		stop()
		<-done
		if err != nil {
			return errors.New(phrase("failed"))
		}
		return errors.New(phrase("failed"))
	case <-p.ctx.Done():
		stop()
		<-done
		return p.ctx.Err()
	}

	p.mu.Lock()
	p.server = server
	p.user = user
	p.signedIn = true
	p.stopSession = stop
	p.sessionDone = done
	p.errMsg = ""
	onChange := p.onChange
	p.mu.Unlock()

	_ = savePrefs(p.path, Prefs{Server: server, User: user})
	if onChange != nil {
		onChange()
	}
	return nil
}

// Leave ends any active workstation session and notifies listeners.
func (p *Page) Leave() {
	p.mu.Lock()
	stop := p.stopSession
	done := p.sessionDone
	p.stopSession = nil
	p.sessionDone = nil
	p.signedIn = false
	p.client = register.Client{}
	onChange := p.onChange
	p.mu.Unlock()

	if stop != nil {
		stop()
	}
	if done != nil {
		select {
		case <-done:
		case <-time.After(leaveTimeout):
		}
	}
	if onChange != nil {
		onChange()
	}
}

// OpenStation requests a one-time handoff ticket and opens the release station in a browser.
func (p *Page) OpenStation() error {
	p.mu.RLock()
	signedIn := p.signedIn
	client := p.client
	p.mu.RUnlock()

	if !signedIn {
		return errors.New(phrase("failed"))
	}

	ctx, cancel := context.WithTimeout(p.ctx, actionTimeout)
	defer cancel()

	addr, err := client.Open(ctx)
	if err != nil {
		return err
	}
	return openURL(addr)
}

// OpenDialog opens the native connect or status dialog for the current state.
func (p *Page) OpenDialog() error {
	p.openMu.Lock()
	defer p.openMu.Unlock()

	if !p.SignedIn() {
		p.mu.RLock()
		server := p.server
		user := p.user
		p.mu.RUnlock()

		passLabel := ""
		if !p.isJoined() {
			passLabel = phrase("password")
		}
		vals, ok, err := form.Show(form.Fields{
			Title:    "Denali",
			Text:     phrase("lead"),
			Server:   phrase("server"),
			User:     phrase("user"),
			Password: passLabel,
			OK:       phrase("connect"),
			Cancel:   phrase("cancel"),
			Values: form.Values{
				Server: server,
				User:   user,
			},
		})
		if err != nil || !ok {
			return err
		}
		if err := p.Connect(vals.Server, vals.User, vals.Password); err != nil {
			_ = form.Alert("Denali", err.Error())
			return err
		}
		return nil
	}

	action, err := form.ShowStatus(p.currentStatus())
	if err != nil {
		return err
	}
	switch action {
	case form.ActionStation:
		if err := p.OpenStation(); err != nil {
			_ = form.Alert("Denali", err.Error())
			return err
		}
	case form.ActionLeave:
		p.Leave()
	}
	return nil
}

// ServeHTTP handles the loopback browser panel routes with CSRF and origin guards.
func (p *Page) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")

	if !isLoopback(r.RemoteAddr) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	switch r.URL.Path {
	case "/":
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		p.renderHome(w)
	case "/connect":
		if !p.requirePostCSRF(w, r) {
			return
		}
		server := r.FormValue("server")
		user := r.FormValue("user")
		password := r.FormValue("password")
		if err := p.Connect(server, user, password); err != nil {
			p.mu.Lock()
			p.errMsg = err.Error()
			p.mu.Unlock()
		}
		http.Redirect(w, r, "/", http.StatusSeeOther)
	case "/leave":
		if !p.requirePostCSRF(w, r) {
			return
		}
		p.Leave()
		http.Redirect(w, r, "/", http.StatusSeeOther)
	case "/quit":
		if !p.requirePostCSRF(w, r) {
			return
		}
		p.Leave()
		if p.quit != nil {
			p.quit()
		}
		w.WriteHeader(http.StatusOK)
		_, _ = fmt.Fprintln(w, "ok")
	default:
		http.NotFound(w, r)
	}
}

func (p *Page) renderHome(w http.ResponseWriter) {
	p.mu.RLock()
	signedIn := p.signedIn
	server := p.server
	user := p.user
	errMsg := p.errMsg
	p.mu.RUnlock()

	lang := "en"
	if isPortuguese() {
		lang = "pt"
	}

	data := pageData{
		Lang:          lang,
		Style:         template.CSS(themeCSS),
		CSRF:          p.csrf,
		SignedIn:      signedIn,
		NeedPassword:  !p.isJoined(),
		Lead:          phrase("lead"),
		ServerLabel:   phrase("server"),
		UserLabel:     phrase("user"),
		PasswordLabel: phrase("password"),
		PasswordNote:  phrase("password_note"),
		ConnectLabel:  phrase("connect"),
		LeaveLabel:    phrase("leave"),
		QuitLabel:     phrase("quit"),
		Server:        server,
		User:          user,
		Error:         errMsg,
	}
	if signedIn {
		data.Status = p.currentStatus()
	}

	var buf bytes.Buffer
	if err := pageTmpl.Execute(&buf, data); err != nil {
		log.Printf("render panel page: %v", err)
		http.Error(w, "render error", http.StatusInternalServerError)
		return
	}
	_, _ = buf.WriteTo(w)
}

func (p *Page) requirePostCSRF(w http.ResponseWriter, r *http.Request) bool {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return false
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return false
	}
	got := r.FormValue("csrf")
	if len(got) == 0 || subtle.ConstantTimeCompare([]byte(got), []byte(p.csrf)) != 1 {
		http.Error(w, "invalid session", http.StatusBadRequest)
		return false
	}
	return true
}

func (p *Page) currentStatus() form.Status {
	p.mu.RLock()
	server := p.server
	user := p.user
	client := p.client
	p.mu.RUnlock()

	ctx, cancel := context.WithTimeout(p.ctx, actionTimeout)
	defer cancel()

	rep, err := client.Usage(ctx)
	if err != nil {
		rep = register.Report{User: user}
	}
	return statusView(server, user, rep)
}

func (p *Page) isJoined() bool {
	if p.joined != nil {
		return p.joined()
	}
	return identity.Joined()
}

func (p *Page) bindUpdate(fn func()) {
	p.mu.Lock()
	p.onChange = fn
	p.mu.Unlock()
}

func defaultNotice(items []register.Hold) {
	for _, item := range items {
		_ = form.Alert("Denali", item.Document+"\n"+heldPhrase(item.Reason))
	}
}

func isLoopback(remoteAddr string) bool {
	host, _, err := net.SplitHostPort(strings.TrimSpace(remoteAddr))
	if err != nil {
		host = strings.TrimSpace(remoteAddr)
	}
	host = strings.Trim(host, "[]")
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func randomToken(n int) string {
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		panic(err)
	}
	return hex.EncodeToString(buf)
}
