// Package admin serves the isolated server administration web interface.
package admin

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	_ "embed"
	"encoding/hex"
	"fmt"
	"html/template"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/carlosrabelo/denali/server/server/internal/account"
	"github.com/carlosrabelo/denali/server/server/internal/config"
	"github.com/carlosrabelo/denali/server/server/internal/desk"
	"github.com/carlosrabelo/denali/server/server/internal/directory"
	"github.com/carlosrabelo/denali/server/server/internal/i18n"
	"github.com/carlosrabelo/denali/server/server/internal/printers"
	"github.com/carlosrabelo/denali/server/server/internal/record"
	"github.com/carlosrabelo/denali/server/server/internal/session"
	"github.com/carlosrabelo/denali/server/server/internal/settings"
	"github.com/carlosrabelo/denali/server/server/internal/ui"
)

const (
	ownerUser     = "owner"
	sessionCookie = "denali_admin"
	csrfCookie    = "denali_admin_csrf"
	sessionLength = 12 * time.Hour
	authTimeout   = 5 * time.Second
	maxBodyBytes  = 1 << 16
)

//go:embed admin.html
var adminHTML string

var adminTmpl = template.Must(template.New("admin.html").Parse(adminHTML))

// Switcher switches the active virtual print queue live.
type Switcher interface {
	Use(name string) error
}

// Binder rebinds HTTP listeners live when listen addresses change.
type Binder interface {
	Listen(addr string) error
	ListenAdmin(addr string) error
}

type seat struct {
	user  string
	until time.Time
}

// Server serves HTTP routes for printer, directory, and access administration.
type Server struct {
	cfg           config.Config
	live          *settings.Live
	catalog       printers.Catalog
	sessionsStore *session.Store
	board         *desk.Board
	dir           directory.Directory

	mu         sync.RWMutex
	sessions   map[string]seat
	queues     Switcher
	binder     Binder
	stationURL func() string
	book       *directory.Book
	blocks     *record.Blocks
	prints     *record.Prints
	filesDir   string
	quotas     *record.Quotas
	syncFn     func(context.Context) error
}

type pageLabels struct {
	Brand              string
	NavAdmin           string
	NavStation         string
	NavLogout          string
	PagePrinters       string
	PageDirectory      string
	PageUsers          string
	PageRecord         string
	PageAccess         string
	LoginLead          string
	LoginClosed        string
	BadLogin           string
	User               string
	Password           string
	Submit             string
	PrintersTitle      string
	PrintersLead       string
	Virtual            string
	Real               string
	SavePrinters       string
	ShareQueue         string
	QueuesTitle        string
	QueuesEmpty        string
	QueueName          string
	QueueSharing       string
	HeldTitle          string
	HeldEmpty          string
	RecentTitle        string
	RecentEmpty        string
	ColID              string
	ColUser            string
	ColDisplay         string
	ColMachine         string
	ColDocument        string
	ColPages           string
	ColState           string
	ColActions         string
	ColAction          string
	ColWhen            string
	ColPrinter         string
	ColFile            string
	ColOrigin          string
	DirTitle           string
	DirLead            string
	DirStatus          string
	DirSyncTitle       string
	DirSyncAt          string
	DirSyncEnabled     string
	DirSyncNow         string
	DirURL             string
	DirBase            string
	DirBind            string
	DirPassword        string
	DirPasswordStored  string
	DirDomain          string
	DirGroup           string
	DirSyncMinutes     string
	DirSave            string
	UsersTitle         string
	UsersLead          string
	UsersSynced        string
	UsersEmptySynced   string
	UsersBlock         string
	UsersUnblock       string
	UsersBlockTitle    string
	UsersBlockUser     string
	UsersBlockSubmit   string
	UsersBlockedTitle  string
	UsersEmptyBlocked  string
	UsersAdminsTitle   string
	UsersAdminsLead    string
	UsersAdminsUser    string
	UsersAdminsAdd     string
	UsersAdminsRemove  string
	UsersEmptyAdmins   string
	UsersSessionsTitle string
	UsersSessionsLead  string
	UsersSessionsEnd   string
	UsersSessionsEmpty string
	UsersUsed          string
	QuotaTitle         string
	QuotaLead          string
	QuotaScope         string
	QuotaAll           string
	QuotaGroup         string
	QuotaAccount       string
	QuotaTarget        string
	QuotaPages         string
	QuotaPeriod        string
	QuotaSave          string
	PeriodDay          string
	PeriodWeek         string
	PeriodMonth        string
	RecordTitle        string
	RecordLead         string
	RecordUser         string
	RecordFrom         string
	RecordTo           string
	RecordFilter       string
	RecordCSV          string
	RecordDownload     string
	RecordExpired      string
	RecordEmpty        string
	AccessTitle        string
	AccessLead         string
	Listen             string
	AdminListen        string
	DateFormat         string
	DateISO            string
	DateDMY            string
	DateMDY            string
	Language           string
	LangEN             string
	LangPT             string
	StationPassword    string
	AdminPassword      string
	KeepPassword       string
	AccessRecord       string
	AccessKeep         string
	AccessDays         string
	SaveAccess         string
}

type queueRow struct {
	Name        string
	SharedLabel string
}

type heldRow struct {
	User     string
	Machine  string
	Document string
	Pages    uint32
}

type eventRow struct {
	ID       uint32
	User     string
	Document string
	Action   string
}

type syncedRow struct {
	User       string
	Display    string
	StateLabel string
	Usage      string
	Disabled   bool
	Blocked    bool
}

type sessionRow struct {
	ID      string
	User    string
	Machine string
	Origin  string
}

type recordRow struct {
	At       string
	User     string
	Machine  string
	Document string
	Pages    uint32
	Printer  string
	File     string
	HasFile  bool
}

type pageData struct {
	Page               string
	Style              template.CSS
	Lang               string
	CSRF               string
	Open               bool
	LoginError         bool
	StationURL         string
	Notice             string
	NoticeError        bool
	Virtual            string
	Real               string
	Queues             []queueRow
	Held               []heldRow
	Events             []eventRow
	Synced             []syncedRow
	Blocked            []string
	Admins             []string
	ActiveSessions     []sessionRow
	Records            []recordRow
	FilterUser         string
	FilterFrom         string
	FilterTo           string
	CSVQuery           string
	DirBadgeState      string
	DirBadgeLabel      string
	SyncBadgeState     string
	SyncBadgeLabel     string
	SyncSynced         bool
	SyncAt             string
	SyncEnabled        int
	SyncFailure        string
	LDAPURL            string
	LDAPBase           string
	LDAPBind           string
	LDAPPasswordStored bool
	LDAPDomain         string
	LDAPGroup          string
	SyncMinutes        int
	Listen             string
	AdminListen        string
	DateFormat         string
	Language           string
	RecordPrints       bool
	KeepFiles          bool
	KeepDays           int
	Text               pageLabels
}

// New constructs an administration Server.
func New(cfg config.Config, live *settings.Live, catalog printers.Catalog, sessions *session.Store, board *desk.Board, dir directory.Directory) *Server {
	if board == nil {
		board = desk.New("")
	}
	return &Server{
		cfg:           cfg,
		live:          live,
		catalog:       catalog,
		sessionsStore: sessions,
		board:         board,
		dir:           dir,
		sessions:      make(map[string]seat),
	}
}

// Watch registers the live queue switcher invoked from the Printers tab.
func (s *Server) Watch(queues Switcher) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.queues = queues
}

// Bind registers the live listener binder invoked from the Access tab.
func (s *Server) Bind(binder Binder) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.binder = binder
}

// UseStationURL registers the callback returning the Release Station URL.
func (s *Server) UseStationURL(fn func() string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.stationURL = fn
}

func (s *Server) adminSecret() string {
	if s.live == nil {
		return ""
	}
	return s.live.Get().AdminPassword
}

func sameSecret(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	ha := sha256.Sum256([]byte(a))
	hb := sha256.Sum256([]byte(b))
	return subtle.ConstantTimeCompare(ha[:], hb[:]) == 1
}

func randomHex(n int) string {
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		panic(err)
	}
	return hex.EncodeToString(buf)
}

func (s *Server) ensureCSRF(w http.ResponseWriter, r *http.Request) string {
	if c, err := r.Cookie(csrfCookie); err == nil && len(c.Value) == 32 {
		if _, decErr := hex.DecodeString(c.Value); decErr == nil {
			return c.Value
		}
	}
	token := randomHex(16)
	http.SetCookie(w, &http.Cookie{
		Name:     csrfCookie,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
	return token
}

func parseForm(w http.ResponseWriter, r *http.Request) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	return r.ParseForm()
}

func validCSRF(r *http.Request) bool {
	c, err := r.Cookie(csrfCookie)
	if err != nil {
		return false
	}
	return sameSecret(c.Value, r.FormValue("csrf"))
}

func (s *Server) authenticated(r *http.Request) bool {
	if s.adminSecret() == "" {
		return false
	}
	c, err := r.Cookie(sessionCookie)
	if err != nil || c.Value == "" {
		return false
	}

	now := time.Now()
	s.mu.Lock()
	for k, item := range s.sessions {
		if !now.Before(item.until) {
			delete(s.sessions, k)
		}
	}
	item, ok := s.sessions[c.Value]
	s.mu.Unlock()

	if !ok || !now.Before(item.until) {
		return false
	}
	if strings.EqualFold(item.user, ownerUser) {
		return true
	}
	return s.live != nil && account.Listed(s.live.Get().Administrators, item.user)
}

func (s *Server) newSession(w http.ResponseWriter, user string) {
	token := randomHex(16)

	s.mu.Lock()
	s.sessions[token] = seat{user: user, until: time.Now().Add(sessionLength)}
	s.mu.Unlock()

	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    token,
		Path:     "/",
		MaxAge:   int(sessionLength.Seconds()),
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet, http.MethodHead:
		s.renderLogin(w, r, r.URL.Query().Get("err") == "1")
	case http.MethodPost:
		if err := parseForm(w, r); err != nil {
			writeTextError(w, http.StatusBadRequest, "bad request")
			return
		}
		if !validCSRF(r) {
			writeTextError(w, http.StatusBadRequest, "expired session")
			return
		}
		user := strings.TrimSpace(r.FormValue("user"))
		pass := r.FormValue("password")
		if user == "" || pass == "" {
			http.Redirect(w, r, "/login?err=1", http.StatusSeeOther)
			return
		}
		if strings.EqualFold(user, ownerUser) {
			secret := s.adminSecret()
			if secret == "" || !sameSecret(pass, secret) {
				http.Redirect(w, r, "/login?err=1", http.StatusSeeOther)
				return
			}
			s.newSession(w, ownerUser)
			http.Redirect(w, r, "/", http.StatusSeeOther)
			return
		}
		if s.dir != nil && s.live != nil && account.Listed(s.live.Get().Administrators, user) {
			authCtx, cancel := context.WithTimeout(r.Context(), authTimeout)
			err := s.dir.Authenticate(authCtx, user, pass)
			cancel()
			if err == nil {
				s.newSession(w, account.Name(user))
				http.Redirect(w, r, "/", http.StatusSeeOther)
				return
			}
		}
		http.Redirect(w, r, "/login?err=1", http.StatusSeeOther)
	default:
		writeTextError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeTextError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if err := parseForm(w, r); err != nil {
		writeTextError(w, http.StatusBadRequest, "bad request")
		return
	}
	if !validCSRF(r) {
		writeTextError(w, http.StatusBadRequest, "expired session")
		return
	}
	if c, err := r.Cookie(sessionCookie); err == nil && c.Value != "" {
		s.mu.Lock()
		delete(s.sessions, c.Value)
		s.mu.Unlock()
	}
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

func (s *Server) renderLogin(w http.ResponseWriter, r *http.Request, loginErr bool) {
	lang := s.currentLang()
	s.render(w, pageData{
		Page:       "login",
		Style:      ui.Style,
		Lang:       lang,
		CSRF:       s.ensureCSRF(w, r),
		Open:       s.adminSecret() != "",
		LoginError: loginErr,
		Text:       buildLabels(lang),
	})
}

func (s *Server) render(w http.ResponseWriter, data pageData) {
	var buf bytes.Buffer
	if err := adminTmpl.Execute(&buf, data); err != nil {
		log.Printf("render %s template: %v", data.Page, err)
		writeTextError(w, http.StatusInternalServerError, "render error")
		return
	}
	_, _ = buf.WriteTo(w)
}

func (s *Server) currentLang() string {
	if s.live == nil {
		return i18n.Normalize("")
	}
	return i18n.Normalize(s.live.Get().Language)
}

func (s *Server) currentStationURL() string {
	s.mu.RLock()
	fn := s.stationURL
	s.mu.RUnlock()

	if fn == nil {
		return ""
	}
	return fn()
}

func buildLabels(lang string) pageLabels {
	return pageLabels{
		Brand:              i18n.T(lang, "brand"),
		NavAdmin:           i18n.T(lang, "nav.admin"),
		NavStation:         i18n.T(lang, "nav.station"),
		NavLogout:          i18n.T(lang, "nav.logout"),
		PagePrinters:       i18n.T(lang, "page.printers"),
		PageDirectory:      i18n.T(lang, "page.directory"),
		PageUsers:          i18n.T(lang, "page.users"),
		PageRecord:         i18n.T(lang, "page.record"),
		PageAccess:         i18n.T(lang, "page.access"),
		LoginLead:          i18n.T(lang, "login.admin_lead"),
		LoginClosed:        i18n.T(lang, "login.closed"),
		BadLogin:           i18n.T(lang, "access.bad_login"),
		User:               i18n.T(lang, "access.user"),
		Password:           i18n.T(lang, "login.password"),
		Submit:             i18n.T(lang, "login.submit"),
		PrintersTitle:      i18n.T(lang, "printers.title"),
		PrintersLead:       i18n.T(lang, "printers.lead"),
		Virtual:            i18n.T(lang, "printers.virtual"),
		Real:               i18n.T(lang, "printers.real"),
		SavePrinters:       i18n.T(lang, "printers.save"),
		ShareQueue:         i18n.T(lang, "printers.share"),
		QueuesTitle:        i18n.T(lang, "printers.queues"),
		QueuesEmpty:        i18n.T(lang, "printers.empty"),
		QueueName:          i18n.T(lang, "printers.name"),
		QueueSharing:       i18n.T(lang, "printers.sharing"),
		HeldTitle:          i18n.T(lang, "printers.held"),
		HeldEmpty:          i18n.T(lang, "empty.held"),
		RecentTitle:        i18n.T(lang, "printers.recent"),
		RecentEmpty:        i18n.T(lang, "history.empty"),
		ColID:              i18n.T(lang, "col.id"),
		ColUser:            i18n.T(lang, "col.user"),
		ColDisplay:         i18n.T(lang, "col.display"),
		ColMachine:         i18n.T(lang, "col.machine"),
		ColDocument:        i18n.T(lang, "col.document"),
		ColPages:           i18n.T(lang, "col.pages"),
		ColState:           i18n.T(lang, "col.state"),
		ColActions:         i18n.T(lang, "col.actions"),
		ColAction:          i18n.T(lang, "col.action"),
		ColWhen:            i18n.T(lang, "col.when"),
		ColPrinter:         i18n.T(lang, "col.printer"),
		ColFile:            i18n.T(lang, "col.file"),
		ColOrigin:          i18n.T(lang, "col.origin"),
		DirTitle:           i18n.T(lang, "directory.title"),
		DirLead:            i18n.T(lang, "directory.lead"),
		DirStatus:          i18n.T(lang, "directory.status"),
		DirSyncTitle:       i18n.T(lang, "directory.sync_title"),
		DirSyncAt:          i18n.T(lang, "directory.sync_at"),
		DirSyncEnabled:     i18n.T(lang, "directory.sync_enabled"),
		DirSyncNow:         i18n.T(lang, "directory.sync_now"),
		DirURL:             i18n.T(lang, "directory.url"),
		DirBase:            i18n.T(lang, "directory.base"),
		DirBind:            i18n.T(lang, "directory.bind"),
		DirPassword:        i18n.T(lang, "directory.password"),
		DirPasswordStored:  i18n.T(lang, "directory.password_stored"),
		DirDomain:          i18n.T(lang, "directory.domain"),
		DirGroup:           i18n.T(lang, "directory.group"),
		DirSyncMinutes:     i18n.T(lang, "directory.sync_minutes"),
		DirSave:            i18n.T(lang, "directory.save"),
		UsersTitle:         i18n.T(lang, "users.title"),
		UsersLead:          i18n.T(lang, "users.lead"),
		UsersSynced:        i18n.T(lang, "users.synced"),
		UsersEmptySynced:   i18n.T(lang, "users.empty_synced"),
		UsersBlock:         i18n.T(lang, "users.block"),
		UsersUnblock:       i18n.T(lang, "users.unblock"),
		UsersBlockTitle:    i18n.T(lang, "users.block_title"),
		UsersBlockUser:     i18n.T(lang, "users.block_user"),
		UsersBlockSubmit:   i18n.T(lang, "users.block_submit"),
		UsersBlockedTitle:  i18n.T(lang, "users.blocked_title"),
		UsersEmptyBlocked:  i18n.T(lang, "users.empty_blocked"),
		UsersAdminsTitle:   i18n.T(lang, "users.admins_title"),
		UsersAdminsLead:    i18n.T(lang, "users.admins_lead"),
		UsersAdminsUser:    i18n.T(lang, "users.admins_user"),
		UsersAdminsAdd:     i18n.T(lang, "users.admins_add"),
		UsersAdminsRemove:  i18n.T(lang, "users.admins_remove"),
		UsersEmptyAdmins:   i18n.T(lang, "users.empty_admins"),
		UsersSessionsTitle: i18n.T(lang, "users.sessions_title"),
		UsersSessionsLead:  i18n.T(lang, "users.sessions_lead"),
		UsersSessionsEnd:   i18n.T(lang, "users.sessions_end"),
		UsersSessionsEmpty: i18n.T(lang, "users.sessions_empty"),
		UsersUsed:          i18n.T(lang, "users.used"),
		QuotaTitle:         i18n.T(lang, "users.quota_title"),
		QuotaLead:          i18n.T(lang, "users.quota_lead"),
		QuotaScope:         i18n.T(lang, "users.quota_scope"),
		QuotaAll:           i18n.T(lang, "users.quota_all"),
		QuotaGroup:         i18n.T(lang, "users.quota_group"),
		QuotaAccount:       i18n.T(lang, "users.quota_account"),
		QuotaTarget:        i18n.T(lang, "users.quota_target"),
		QuotaPages:         i18n.T(lang, "users.quota_pages"),
		QuotaPeriod:        i18n.T(lang, "users.quota_period"),
		QuotaSave:          i18n.T(lang, "users.quota_save"),
		PeriodDay:          i18n.T(lang, "period.day_label"),
		PeriodWeek:         i18n.T(lang, "period.week_label"),
		PeriodMonth:        i18n.T(lang, "period.month_label"),
		RecordTitle:        i18n.T(lang, "record.title"),
		RecordLead:         i18n.T(lang, "record.lead"),
		RecordUser:         i18n.T(lang, "record.user"),
		RecordFrom:         i18n.T(lang, "record.from"),
		RecordTo:           i18n.T(lang, "record.to"),
		RecordFilter:       i18n.T(lang, "record.filter"),
		RecordCSV:          i18n.T(lang, "record.csv"),
		RecordDownload:     i18n.T(lang, "record.download"),
		RecordExpired:      i18n.T(lang, "record.expired"),
		RecordEmpty:        i18n.T(lang, "record.empty"),
		AccessTitle:        i18n.T(lang, "access.title"),
		AccessLead:         i18n.T(lang, "access.lead"),
		Listen:             i18n.T(lang, "access.listen"),
		AdminListen:        i18n.T(lang, "access.admin_listen"),
		DateFormat:         i18n.T(lang, "access.date_format"),
		DateISO:            i18n.T(lang, "access.date_iso"),
		DateDMY:            i18n.T(lang, "access.date_dmy"),
		DateMDY:            i18n.T(lang, "access.date_mdy"),
		Language:           i18n.T(lang, "access.language"),
		LangEN:             i18n.T(lang, "lang.en"),
		LangPT:             i18n.T(lang, "lang.pt"),
		StationPassword:    i18n.T(lang, "access.station_password"),
		AdminPassword:      i18n.T(lang, "access.admin_password"),
		KeepPassword:       i18n.T(lang, "access.keep_password"),
		AccessRecord:       i18n.T(lang, "access.record"),
		AccessKeep:         i18n.T(lang, "access.keep"),
		AccessDays:         i18n.T(lang, "access.days"),
		SaveAccess:         i18n.T(lang, "access.save"),
	}
}

func setSecurityHeaders(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")
}

func writeTextError(w http.ResponseWriter, status int, msg string) {
	w.WriteHeader(status)
	fmt.Fprintln(w, msg)
}
