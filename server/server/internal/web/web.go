// Package web serves the browser-based print release station UI.
package web

import (
	"bytes"
	"context"
	_ "embed"
	"fmt"
	"html/template"
	"log"
	"net/http"
	"strconv"
	"sync"

	"github.com/carlosrabelo/denali/server/server/internal/desk"
	"github.com/carlosrabelo/denali/server/server/internal/directory"
	"github.com/carlosrabelo/denali/server/server/internal/i18n"
	"github.com/carlosrabelo/denali/server/server/internal/job"
	"github.com/carlosrabelo/denali/server/server/internal/pass"
	"github.com/carlosrabelo/denali/server/server/internal/record"
	"github.com/carlosrabelo/denali/server/server/internal/spool"
	"github.com/carlosrabelo/denali/server/server/internal/stamp"
	"github.com/carlosrabelo/denali/server/server/internal/ui"
)

//go:embed page.html
var pageHTML string

var pageTmpl = template.Must(template.New("page.html").Parse(pageHTML))

// Spend summarizes a directory account's page usage, active quota limit, and printed jobs.
type Spend struct {
	Pages  uint32
	Limit  uint32
	Period string
	Items  []record.Print
}

// Server serves HTTP routes for the release station.
type Server struct {
	queue spool.Queue
	board *desk.Board

	mu       sync.RWMutex
	sessions map[string]seat
	password func() string
	dir      func() directory.Directory
	staffFn  func(string) bool
	passes   *pass.Store
	release  func(context.Context, job.Job) error
	permitFn func(job.Job) (bool, string)
	remainFn func(string) (uint32, bool)
	spendFn  func(string) Spend
	lang     func() string
	date     func() string
	adminURL func() string
}

type pageLabels struct {
	Brand         string
	NavStation    string
	NavUsage      string
	NavAdmin      string
	NavLogout     string
	StationTitle  string
	StationLead   string
	StationOwn    string
	StationQueue  string
	StationNoQ    string
	StationWait   string
	StationPages  string
	StationHeld   string
	UsageTitle    string
	UsageLead     string
	UsageAccount  string
	UsagePages    string
	UsageLimit    string
	UsageNoLimit  string
	UsagePeriod   string
	UsageHistory  string
	UsageEmpty    string
	UsageShared   string
	LoginTitle    string
	LoginLead     string
	LoginDirLead  string
	LoginUser     string
	LoginPassword string
	LoginSubmit   string
	LoginBad      string
	LoginBadDir   string
	LoginClosed   string
	ColID         string
	ColUser       string
	ColMachine    string
	ColDocument   string
	ColPages      string
	ColHeldAt     string
	ColStatus     string
	ColActions    string
	ColTime       string
	ColAction     string
	ColWhen       string
	ColPrinter    string
	Receiving     string
	Release       string
	Cancel        string
	ConfirmCancel string
	EmptyHeld     string
	HistoryTitle  string
	HistoryEmpty  string
}

type heldRow struct {
	ID       uint32
	User     string
	Machine  string
	Document string
	Pages    uint32
	HeldAt   string
	Spooling bool
	Note     string
}

type eventRow struct {
	At       string
	ID       uint32
	User     string
	Document string
	Action   string
}

type usageRow struct {
	At       string
	Machine  string
	Document string
	Pages    uint32
	Printer  string
}

type pageData struct {
	Page           string
	Style          template.CSS
	Lang           string
	CSRF           string
	Open           bool
	DirectoryLogin bool
	OwnOnly        bool
	SharedSession  bool
	UsageUser      string
	SpendPages     uint32
	SpendLimit     uint32
	SpendPeriod    string
	LoginError     bool
	Printer        string
	Waiting        int
	TotalPages     uint32
	Notice         string
	NoticeError    bool
	AdminURL       string
	Held           []heldRow
	Events         []eventRow
	UsageRows      []usageRow
	Text           pageLabels
}

// New constructs a release station Server backed by queue and board.
func New(queue spool.Queue, board *desk.Board) *Server {
	if queue == nil {
		queue = spool.Idle{}
	}
	if board == nil {
		board = desk.New("")
	}
	return &Server{
		queue:    queue,
		board:    board,
		sessions: make(map[string]seat),
	}
}

// UsePassword registers the callback returning the current station password.
func (s *Server) UsePassword(fn func() string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.password = fn
}

// UseDirectory registers the callback returning the active directory provider.
func (s *Server) UseDirectory(fn func() directory.Directory) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.dir = fn
}

// UseStaff registers the callback reporting whether a directory user has operator access.
func (s *Server) UseStaff(fn func(string) bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.staffFn = fn
}

// UsePasses registers the single-use ticket store used by /enter.
func (s *Server) UsePasses(store *pass.Store) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.passes = store
}

// UseRelease registers the callback invoked to release a held job.
func (s *Server) UseRelease(fn func(context.Context, job.Job) error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.release = fn
}

// UsePermit registers the callback evaluating whether a job may be manually released.
func (s *Server) UsePermit(fn func(job.Job) (bool, string)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.permitFn = fn
}

// UseRemain registers the callback returning remaining quota pages for a user.
func (s *Server) UseRemain(fn func(string) (uint32, bool)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.remainFn = fn
}

// UseSpend registers the callback returning a directory user's usage summary.
func (s *Server) UseSpend(fn func(string) Spend) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.spendFn = fn
}

// UseLanguage registers the callback returning the active UI language code.
func (s *Server) UseLanguage(fn func() string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.lang = fn
}

// UseDate registers the callback returning the active timestamp format key.
func (s *Server) UseDate(fn func() string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.date = fn
}

// UseAdminURL registers the callback returning the administration base URL.
func (s *Server) UseAdminURL(fn func() string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.adminURL = fn
}

// SetPrinter updates the displayed virtual queue name and clears held entries.
func (s *Server) SetPrinter(name string) {
	s.board.Rename(name)
}

// ServeHTTP enforces security headers and dispatches release station routes.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")

	switch r.URL.Path {
	case "/":
		s.handleHome(w, r)
	case "/usage":
		s.handleUsage(w, r)
	case "/enter":
		s.handleEnter(w, r)
	case "/login":
		s.handleLogin(w, r)
	case "/release":
		s.handleRelease(w, r)
	case "/cancel":
		s.handleCancel(w, r)
	case "/logout":
		s.handleLogout(w, r)
	default:
		writeTextError(w, http.StatusNotFound, "not found")
	}
}

func (s *Server) handleHome(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		writeTextError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	user, ok := s.sessionUser(r)
	if !ok {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}

	lang := s.currentLang()
	dateKey := s.currentDateKey()
	printer := s.board.Printer()
	entries, events := s.board.Snapshot()

	isOp := s.operator(user)
	ownOnly := !isOp
	adminURL := ""
	if isOp {
		adminURL = s.currentAdminURL()
	} else {
		entries = ownJobs(entries, user)
		events = ownEvents(events, user)
	}

	var totalPages uint32
	held := make([]heldRow, 0, len(entries))
	for _, entry := range entries {
		totalPages += entry.Job.TotalPages
		held = append(held, heldRow{
			ID:       entry.Job.ID,
			User:     entry.Job.User,
			Machine:  entry.Job.Machine,
			Document: entry.Job.Document,
			Pages:    entry.Job.TotalPages,
			HeldAt:   stamp.Format(dateKey, entry.HeldAt),
			Spooling: entry.Job.Spooling(),
			Note:     reasonLabel(lang, entry.Note),
		})
	}

	eventRows := make([]eventRow, 0, len(events))
	for _, ev := range events {
		eventRows = append(eventRows, eventRow{
			At:       stamp.Format(dateKey, ev.At),
			ID:       ev.ID,
			User:     ev.User,
			Document: ev.Document,
			Action:   i18n.T(lang, "event."+ev.Action),
		})
	}

	notice := ""
	noticeErr := false
	switch okVal := r.URL.Query().Get("ok"); okVal {
	case "released", "cancelled":
		notice = i18n.T(lang, "notice."+okVal)
	case "quota":
		noticeErr = true
		if left, convErr := strconv.ParseUint(r.URL.Query().Get("left"), 10, 32); convErr == nil && left > 0 {
			notice = fmt.Sprintf(i18n.T(lang, "notice.quota_left"), left)
		} else {
			notice = i18n.T(lang, "notice.quota")
		}
	case "failed":
		notice = i18n.T(lang, "notice.failed")
		noticeErr = true
	}

	s.render(w, pageData{
		Page:        "station",
		Style:       ui.Style,
		Lang:        lang,
		CSRF:        s.ensureCSRF(w, r),
		OwnOnly:     ownOnly,
		Printer:     printer,
		Waiting:     len(held),
		TotalPages:  totalPages,
		Notice:      notice,
		NoticeError: noticeErr,
		AdminURL:    adminURL,
		Held:        held,
		Events:      eventRows,
		Text:        buildLabels(lang),
	})
}

func (s *Server) renderLogin(w http.ResponseWriter, r *http.Request, loginErr bool) {
	lang := s.currentLang()
	s.render(w, pageData{
		Page:           "login",
		Style:          ui.Style,
		Lang:           lang,
		CSRF:           s.ensureCSRF(w, r),
		Open:           s.open(),
		DirectoryLogin: s.ldap() != nil,
		LoginError:     loginErr,
		Text:           buildLabels(lang),
	})
}

func (s *Server) handleUsage(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		writeTextError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	user, ok := s.sessionUser(r)
	if !ok {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}

	lang := s.currentLang()
	dateKey := s.currentDateKey()
	adminURL := ""
	if s.operator(user) {
		adminURL = s.currentAdminURL()
	}

	data := pageData{
		Page:     "usage",
		Style:    ui.Style,
		Lang:     lang,
		CSRF:     s.ensureCSRF(w, r),
		AdminURL: adminURL,
		Text:     buildLabels(lang),
	}

	if user == "" {
		data.SharedSession = true
		s.render(w, data)
		return
	}

	spend := s.spend(user)
	rows := make([]usageRow, 0, len(spend.Items))
	for _, item := range spend.Items {
		rows = append(rows, usageRow{
			At:       stamp.Format(dateKey, item.At),
			Machine:  item.Machine,
			Document: item.Document,
			Pages:    item.Pages,
			Printer:  item.Printer,
		})
	}
	data.UsageUser = user
	data.SpendPages = spend.Pages
	data.SpendLimit = spend.Limit
	data.SpendPeriod = i18n.T(lang, "period."+record.NormalizePeriod(spend.Period))
	data.UsageRows = rows
	s.render(w, data)
}

func (s *Server) permit(item job.Job) (bool, string) {
	s.mu.RLock()
	fn := s.permitFn
	s.mu.RUnlock()
	if fn == nil {
		return true, ""
	}
	return fn(item)
}

func (s *Server) remain(user string) (uint32, bool) {
	s.mu.RLock()
	fn := s.remainFn
	s.mu.RUnlock()
	if fn == nil {
		return 0, false
	}
	return fn(user)
}

func (s *Server) spend(user string) Spend {
	s.mu.RLock()
	fn := s.spendFn
	s.mu.RUnlock()
	if fn == nil {
		return Spend{}
	}
	return fn(user)
}

func (s *Server) render(w http.ResponseWriter, data pageData) {
	var buf bytes.Buffer
	if err := pageTmpl.Execute(&buf, data); err != nil {
		log.Printf("render %s template: %v", data.Page, err)
		writeTextError(w, http.StatusInternalServerError, "render error")
		return
	}
	_, _ = buf.WriteTo(w)
}

func (s *Server) currentLang() string {
	s.mu.RLock()
	fn := s.lang
	s.mu.RUnlock()

	if fn == nil {
		return i18n.Normalize("")
	}
	return i18n.Normalize(fn())
}

func (s *Server) currentDateKey() string {
	s.mu.RLock()
	fn := s.date
	s.mu.RUnlock()

	if fn == nil {
		return stamp.Key("")
	}
	return stamp.Key(fn())
}

func (s *Server) currentAdminURL() string {
	s.mu.RLock()
	fn := s.adminURL
	s.mu.RUnlock()

	if fn == nil {
		return ""
	}
	return fn()
}

func buildLabels(lang string) pageLabels {
	return pageLabels{
		Brand:         i18n.T(lang, "brand"),
		NavStation:    i18n.T(lang, "nav.station"),
		NavUsage:      i18n.T(lang, "nav.usage"),
		NavAdmin:      i18n.T(lang, "nav.admin"),
		NavLogout:     i18n.T(lang, "nav.logout"),
		StationTitle:  i18n.T(lang, "station.title"),
		StationLead:   i18n.T(lang, "station.lead"),
		StationOwn:    i18n.T(lang, "station.own"),
		StationQueue:  i18n.T(lang, "station.printer"),
		StationNoQ:    i18n.T(lang, "station.no_printer"),
		StationWait:   i18n.T(lang, "station.waiting"),
		StationPages:  i18n.T(lang, "station.pages"),
		StationHeld:   i18n.T(lang, "station.held"),
		UsageTitle:    i18n.T(lang, "usage.title"),
		UsageLead:     i18n.T(lang, "usage.lead"),
		UsageAccount:  i18n.T(lang, "usage.account"),
		UsagePages:    i18n.T(lang, "usage.pages"),
		UsageLimit:    i18n.T(lang, "usage.limit"),
		UsageNoLimit:  i18n.T(lang, "usage.no_limit"),
		UsagePeriod:   i18n.T(lang, "usage.period"),
		UsageHistory:  i18n.T(lang, "usage.history"),
		UsageEmpty:    i18n.T(lang, "usage.empty"),
		UsageShared:   i18n.T(lang, "usage.shared"),
		LoginTitle:    i18n.T(lang, "login.title"),
		LoginLead:     i18n.T(lang, "login.lead"),
		LoginDirLead:  i18n.T(lang, "login.directory_lead"),
		LoginUser:     i18n.T(lang, "login.user"),
		LoginPassword: i18n.T(lang, "login.password"),
		LoginSubmit:   i18n.T(lang, "login.submit"),
		LoginBad:      i18n.T(lang, "login.bad"),
		LoginBadDir:   i18n.T(lang, "login.bad_directory"),
		LoginClosed:   i18n.T(lang, "login.closed"),
		ColID:         i18n.T(lang, "col.id"),
		ColUser:       i18n.T(lang, "col.user"),
		ColMachine:    i18n.T(lang, "col.machine"),
		ColDocument:   i18n.T(lang, "col.document"),
		ColPages:      i18n.T(lang, "col.pages"),
		ColHeldAt:     i18n.T(lang, "col.held_at"),
		ColStatus:     i18n.T(lang, "col.status"),
		ColActions:    i18n.T(lang, "col.actions"),
		ColTime:       i18n.T(lang, "col.time"),
		ColAction:     i18n.T(lang, "col.action"),
		ColWhen:       i18n.T(lang, "col.when"),
		ColPrinter:    i18n.T(lang, "col.printer"),
		Receiving:     i18n.T(lang, "tag.receiving"),
		Release:       i18n.T(lang, "action.release"),
		Cancel:        i18n.T(lang, "action.cancel"),
		ConfirmCancel: i18n.T(lang, "action.confirm_cancel"),
		EmptyHeld:     i18n.T(lang, "empty.held"),
		HistoryTitle:  i18n.T(lang, "history.title"),
		HistoryEmpty:  i18n.T(lang, "history.empty"),
	}
}

func writeTextError(w http.ResponseWriter, status int, msg string) {
	w.WriteHeader(status)
	fmt.Fprintln(w, msg)
}

func reasonLabel(lang, note string) string {
	if note == "" {
		return ""
	}
	key := "reason." + note
	label := i18n.T(lang, key)
	if label == key {
		return note
	}
	return label
}
