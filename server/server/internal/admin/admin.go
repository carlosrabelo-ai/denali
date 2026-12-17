package admin

import (
	"log"
	"net"
	"net/http"
	"strconv"
	"strings"

	"github.com/carlosrabelo/denali/server/server/internal/i18n"
	"github.com/carlosrabelo/denali/server/server/internal/settings"
	"github.com/carlosrabelo/denali/server/server/internal/stamp"
	"github.com/carlosrabelo/denali/server/server/internal/ui"
)

const defaultKeepDays = 7

// ServeHTTP enforces security headers and dispatches administration routes.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	setSecurityHeaders(w)

	switch r.URL.Path {
	case "/":
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			writeTextError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		if !s.authenticated(r) {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}
		s.show(w, r, "printers")
	case "/printers":
		s.savePrinters(w, r)
	case "/directory":
		switch r.Method {
		case http.MethodGet, http.MethodHead:
			if !s.authenticated(r) {
				http.Redirect(w, r, "/login", http.StatusSeeOther)
				return
			}
			s.show(w, r, "directory")
		case http.MethodPost:
			s.saveDirectory(w, r)
		default:
			writeTextError(w, http.StatusMethodNotAllowed, "method not allowed")
		}
	case "/directory/sync":
		s.runDirectorySync(w, r)
	case "/users":
		switch r.Method {
		case http.MethodGet, http.MethodHead:
			if !s.authenticated(r) {
				http.Redirect(w, r, "/login", http.StatusSeeOther)
				return
			}
			s.show(w, r, "users")
		case http.MethodPost:
			s.saveUsers(w, r)
		default:
			writeTextError(w, http.StatusMethodNotAllowed, "method not allowed")
		}
	case "/administrators":
		s.saveAdministrators(w, r)
	case "/sessions/end":
		s.endSession(w, r)
	case "/quota":
		s.saveQuota(w, r)
	case "/record":
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			writeTextError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		if !s.authenticated(r) {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}
		s.show(w, r, "record")
	case "/record.csv":
		s.serveRecordCSV(w, r)
	case "/record/file":
		s.serveRecordFile(w, r)
	case "/access":
		switch r.Method {
		case http.MethodGet, http.MethodHead:
			if !s.authenticated(r) {
				http.Redirect(w, r, "/login", http.StatusSeeOther)
				return
			}
			s.show(w, r, "access")
		case http.MethodPost:
			s.saveAccess(w, r)
		default:
			writeTextError(w, http.StatusMethodNotAllowed, "method not allowed")
		}
	case "/login":
		s.handleLogin(w, r)
	case "/logout":
		s.handleLogout(w, r)
	default:
		writeTextError(w, http.StatusNotFound, "not found")
	}
}

func (s *Server) show(w http.ResponseWriter, r *http.Request, page string) {
	cur := s.currentSettings()
	lang := s.currentLang()
	listen, adminListen := s.effectiveAddrs(cur)

	notice := ""
	noticeErr := false
	switch okVal := r.URL.Query().Get("ok"); okVal {
	case "printers", "access", "directory", "sync", "blocked", "unblocked", "session":
		notice = i18n.T(lang, "notice."+okVal)
	case "admin":
		notice = i18n.T(lang, "notice.administrator")
	case "admin_removed":
		notice = i18n.T(lang, "notice.administrator_removed")
	case "quota":
		notice = i18n.T(lang, "notice.quota_saved")
	case "failed":
		notice = i18n.T(lang, "notice.failed")
		noticeErr = true
	}

	keepDays := cur.KeepDays
	if !cur.KeepFiles && keepDays <= 0 {
		keepDays = defaultKeepDays
	}

	data := pageData{
		Page:         page,
		Style:        ui.Style,
		Lang:         lang,
		CSRF:         s.ensureCSRF(w, r),
		StationURL:   s.currentStationURL(),
		Notice:       notice,
		NoticeError:  noticeErr,
		Virtual:      cur.Virtual,
		Real:         cur.Real,
		Listen:       listen,
		AdminListen:  adminListen,
		DateFormat:   stamp.Key(cur.DateFormat),
		Language:     lang,
		RecordPrints: cur.RecordPrints,
		KeepFiles:    cur.KeepFiles,
		KeepDays:     keepDays,
		Text:         buildLabels(lang),
	}

	switch page {
	case "printers":
		if s.catalog != nil {
			list, err := s.catalog.List(r.Context())
			if err != nil {
				log.Printf("list printers: %v", err)
			} else {
				data.Queues = make([]queueRow, 0, len(list))
				for _, item := range list {
					sharedKey := "shared.no"
					if item.Shared {
						sharedKey = "shared.yes"
					}
					data.Queues = append(data.Queues, queueRow{
						Name:        item.Name,
						SharedLabel: i18n.T(lang, sharedKey),
					})
				}
			}
		}

		entries, events := s.board.Snapshot()
		data.Held = make([]heldRow, 0, len(entries))
		for _, entry := range entries {
			data.Held = append(data.Held, heldRow{
				User:     entry.Job.User,
				Machine:  entry.Job.Machine,
				Document: entry.Job.Document,
				Pages:    entry.Job.TotalPages,
			})
		}
		data.Events = make([]eventRow, 0, len(events))
		for _, ev := range events {
			data.Events = append(data.Events, eventRow{
				ID:       ev.ID,
				User:     ev.User,
				Document: ev.Document,
				Action:   i18n.T(lang, "event."+ev.Action),
			})
		}
	case "directory":
		s.populateDirectory(r, &data, cur, lang)
	case "users":
		s.populateUsers(&data, cur, lang)
	case "record":
		s.populateRecord(r, &data, cur, lang)
	}

	s.render(w, data)
}

func (s *Server) savePrinters(w http.ResponseWriter, r *http.Request) {
	if !s.requirePost(w, r) {
		return
	}

	virtual := strings.TrimSpace(r.FormValue("virtual"))
	realName := strings.TrimSpace(r.FormValue("real"))
	action := strings.TrimSpace(r.FormValue("action"))

	if action == "share" {
		if s.catalog == nil {
			http.Redirect(w, r, "/?ok=failed", http.StatusSeeOther)
			return
		}
		if err := s.catalog.EnsureShared(r.Context(), virtual); err != nil {
			log.Printf("ensure shared queue %q: %v", virtual, err)
			http.Redirect(w, r, "/?ok=failed", http.StatusSeeOther)
			return
		}
	}

	s.mu.RLock()
	queues := s.queues
	s.mu.RUnlock()

	cur := s.currentSettings()
	if queues != nil {
		if err := queues.Use(virtual); err != nil {
			log.Printf("switch queue %q: %v", virtual, err)
			if realName != "" && s.live != nil {
				cur.Real = realName
				_ = s.live.Save(cur)
			}
			http.Redirect(w, r, "/?ok=failed", http.StatusSeeOther)
			return
		}
	}

	cur.Virtual = virtual
	cur.Real = realName
	if s.live != nil {
		if err := s.live.Save(cur); err != nil {
			log.Printf("save printer settings: %v", err)
			http.Redirect(w, r, "/?ok=failed", http.StatusSeeOther)
			return
		}
	}
	http.Redirect(w, r, "/?ok=printers", http.StatusSeeOther)
}

func (s *Server) saveAccess(w http.ResponseWriter, r *http.Request) {
	if !s.requirePost(w, r) {
		return
	}

	cur := s.currentSettings()
	oldListen, oldAdmin := s.effectiveAddrs(cur)

	listen := strings.TrimSpace(r.FormValue("listen"))
	if listen == "" {
		listen = oldListen
	}
	adminListen := strings.TrimSpace(r.FormValue("admin_listen"))
	if adminListen == "" {
		adminListen = oldAdmin
	}
	if _, _, err := net.SplitHostPort(listen); err != nil {
		http.Redirect(w, r, "/access?ok=failed", http.StatusSeeOther)
		return
	}
	if _, _, err := net.SplitHostPort(adminListen); err != nil {
		http.Redirect(w, r, "/access?ok=failed", http.StatusSeeOther)
		return
	}
	if listen == adminListen {
		http.Redirect(w, r, "/access?ok=failed", http.StatusSeeOther)
		return
	}

	if err := s.rebind(oldListen, listen, oldAdmin, adminListen); err != nil {
		log.Printf("rebind listeners: %v", err)
		http.Redirect(w, r, "/access?ok=failed", http.StatusSeeOther)
		return
	}

	cur.Listen = listen
	cur.AdminListen = adminListen
	cur.DateFormat = stamp.Key(r.FormValue("date_format"))
	cur.Language = i18n.Normalize(r.FormValue("language"))
	cur.RecordPrints = r.FormValue("record_prints") != ""
	cur.KeepFiles = r.FormValue("keep_files") != ""
	if rawDays := strings.TrimSpace(r.FormValue("keep_days")); rawDays != "" {
		days, err := strconv.Atoi(rawDays)
		if err != nil || days < 0 {
			http.Redirect(w, r, "/access?ok=failed", http.StatusSeeOther)
			return
		}
		cur.KeepDays = days
	}
	if p := r.FormValue("station_password"); p != "" {
		cur.StationPassword = p
	}
	if p := r.FormValue("admin_password"); p != "" {
		cur.AdminPassword = p
	}

	if s.live != nil {
		if err := s.live.Save(cur); err != nil {
			log.Printf("save access settings: %v", err)
			http.Redirect(w, r, "/access?ok=failed", http.StatusSeeOther)
			return
		}
	}
	http.Redirect(w, r, "/access?ok=access", http.StatusSeeOther)
}

func (s *Server) rebind(oldListen, newListen, oldAdmin, newAdmin string) error {
	s.mu.RLock()
	binder := s.binder
	s.mu.RUnlock()

	if binder == nil {
		return nil
	}
	listenChanged := newListen != oldListen
	if listenChanged {
		if err := binder.Listen(newListen); err != nil {
			return err
		}
	}
	if newAdmin != oldAdmin {
		if err := binder.ListenAdmin(newAdmin); err != nil {
			if listenChanged {
				_ = binder.Listen(oldListen)
			}
			return err
		}
	}
	return nil
}

func (s *Server) requirePost(w http.ResponseWriter, r *http.Request) bool {
	if r.Method != http.MethodPost {
		writeTextError(w, http.StatusMethodNotAllowed, "method not allowed")
		return false
	}
	if !s.authenticated(r) {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return false
	}
	if err := parseForm(w, r); err != nil {
		writeTextError(w, http.StatusBadRequest, "bad request")
		return false
	}
	if !validCSRF(r) {
		writeTextError(w, http.StatusBadRequest, "expired session")
		return false
	}
	return true
}

func (s *Server) currentSettings() settings.Settings {
	if s.live == nil {
		return settings.Settings{}
	}
	return s.live.Get()
}

func (s *Server) effectiveAddrs(cur settings.Settings) (string, string) {
	listen := strings.TrimSpace(cur.Listen)
	if listen == "" {
		listen = strings.TrimSpace(s.cfg.Listen)
	}
	adminListen := strings.TrimSpace(cur.AdminListen)
	if adminListen == "" {
		adminListen = strings.TrimSpace(s.cfg.Admin)
	}
	return listen, adminListen
}
