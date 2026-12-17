package admin

import (
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/carlosrabelo/denali/server/server/internal/account"
	"github.com/carlosrabelo/denali/server/server/internal/directory"
	"github.com/carlosrabelo/denali/server/server/internal/i18n"
	"github.com/carlosrabelo/denali/server/server/internal/record"
	"github.com/carlosrabelo/denali/server/server/internal/session"
	"github.com/carlosrabelo/denali/server/server/internal/settings"
	"github.com/carlosrabelo/denali/server/server/internal/stamp"
)

const (
	pingTimeout        = 2 * time.Second
	defaultSyncMinutes = 15
)

// UseBook registers the synchronized directory book displayed on Directory and Users tabs.
func (s *Server) UseBook(book *directory.Book) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.book = book
}

// UseSync registers the callback triggered by manual directory synchronization.
func (s *Server) UseSync(fn func(context.Context) error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.syncFn = fn
}

// UseBlocks registers the local blocked-account store managed on the Users tab.
func (s *Server) UseBlocks(blocks *record.Blocks) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.blocks = blocks
}

// UsePrints registers the print log store and archived spool directory.
func (s *Server) UsePrints(prints *record.Prints, filesDir string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.prints = prints
	s.filesDir = filesDir
}

// UseQuotas registers the page quota rule store managed on the Users tab.
func (s *Server) UseQuotas(quotas *record.Quotas) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.quotas = quotas
}

func (s *Server) pingBadge(ctx context.Context, cur settings.Settings, lang string) (string, string) {
	if s.cfg.Demo {
		return "demo", i18n.T(lang, "directory.badge_demo")
	}
	if s.dir == nil || strings.TrimSpace(cur.LDAPURL) == "" {
		return "missing", i18n.T(lang, "directory.badge_missing")
	}

	pingCtx, cancel := context.WithTimeout(ctx, pingTimeout)
	defer cancel()

	err := s.dir.Ping(pingCtx)
	if err == nil {
		return "ok", i18n.T(lang, "directory.badge_ok")
	}
	if errors.Is(err, directory.ErrNotConfigured) {
		return "missing", i18n.T(lang, "directory.badge_missing")
	}
	return "down", i18n.T(lang, "directory.badge_down")
}

func (s *Server) populateDirectory(r *http.Request, data *pageData, cur settings.Settings, lang string) {
	data.DirBadgeState, data.DirBadgeLabel = s.pingBadge(r.Context(), cur, lang)

	s.mu.RLock()
	book := s.book
	s.mu.RUnlock()

	if book == nil {
		data.SyncBadgeState = "never"
		data.SyncBadgeLabel = i18n.T(lang, "directory.sync_never")
	} else {
		st := book.Status()
		switch {
		case st.Failure != "":
			data.SyncBadgeState = "failed"
			data.SyncBadgeLabel = i18n.T(lang, "directory.sync_failed")
		case st.Synced:
			data.SyncBadgeState = "ok"
			data.SyncBadgeLabel = i18n.T(lang, "directory.sync_ok")
		default:
			data.SyncBadgeState = "never"
			data.SyncBadgeLabel = i18n.T(lang, "directory.sync_never")
		}
		data.SyncSynced = st.Synced
		data.SyncEnabled = st.Enabled
		data.SyncFailure = st.Failure
		if !st.At.IsZero() {
			data.SyncAt = stamp.Format(stamp.Key(cur.DateFormat), st.At)
		}
	}

	minutes := cur.SyncMinutes
	if minutes <= 0 {
		minutes = defaultSyncMinutes
	}

	data.LDAPURL = cur.LDAPURL
	data.LDAPBase = cur.LDAPBase
	data.LDAPBind = cur.LDAPBind
	data.LDAPPasswordStored = cur.LDAPPassword != ""
	data.LDAPDomain = cur.LDAPDomain
	data.LDAPGroup = cur.LDAPGroup
	data.SyncMinutes = minutes
}

func (s *Server) saveDirectory(w http.ResponseWriter, r *http.Request) {
	if !s.requirePost(w, r) {
		return
	}

	minutes := defaultSyncMinutes
	if raw := strings.TrimSpace(r.FormValue("sync_minutes")); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 0 {
			http.Redirect(w, r, "/directory?ok=failed", http.StatusSeeOther)
			return
		}
		if parsed > 0 {
			minutes = parsed
		}
	}

	cur := s.currentSettings()
	cur.LDAPURL = strings.TrimSpace(r.FormValue("ldap_url"))
	cur.LDAPBase = strings.TrimSpace(r.FormValue("ldap_base"))
	cur.LDAPBind = strings.TrimSpace(r.FormValue("ldap_bind"))
	cur.LDAPDomain = strings.TrimSpace(r.FormValue("ldap_domain"))
	cur.LDAPGroup = strings.TrimSpace(r.FormValue("ldap_group"))
	cur.SyncMinutes = minutes
	if pass := r.FormValue("ldap_password"); pass != "" {
		cur.LDAPPassword = pass
	}

	if s.live != nil {
		if err := s.live.Save(cur); err != nil {
			log.Printf("save directory settings: %v", err)
			http.Redirect(w, r, "/directory?ok=failed", http.StatusSeeOther)
			return
		}
	}
	http.Redirect(w, r, "/directory?ok=directory", http.StatusSeeOther)
}

func (s *Server) runDirectorySync(w http.ResponseWriter, r *http.Request) {
	if !s.requirePost(w, r) {
		return
	}

	s.mu.RLock()
	syncFn := s.syncFn
	s.mu.RUnlock()

	if syncFn == nil {
		http.Redirect(w, r, "/directory?ok=failed", http.StatusSeeOther)
		return
	}
	if err := syncFn(r.Context()); err != nil {
		log.Printf("manual directory sync: %v", err)
		http.Redirect(w, r, "/directory?ok=failed", http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, "/directory?ok=sync", http.StatusSeeOther)
}

func (s *Server) populateUsers(data *pageData, cur settings.Settings, lang string) {
	s.mu.RLock()
	book := s.book
	blocks := s.blocks
	prints := s.prints
	quotas := s.quotas
	s.mu.RUnlock()

	now := time.Now().UTC()
	noLimit := i18n.T(lang, "usage.no_limit")
	monthLabel := i18n.T(lang, "period.month")

	if book != nil {
		accounts := book.Accounts()
		data.Synced = make([]syncedRow, 0, len(accounts))
		for _, acc := range accounts {
			stateLabel := i18n.T(lang, "state.enabled")
			if acc.Disabled {
				stateLabel = i18n.T(lang, "state.disabled")
			}
			usage := ""
			if quotas != nil {
				if rule, ok := quotas.RuleFor(acc.User, acc.Groups...); ok {
					var used uint32
					if prints != nil {
						used = prints.Used(acc.User, record.Start(now, rule.Period))
					}
					periodLabel := i18n.T(lang, "period."+record.NormalizePeriod(rule.Period))
					usage = fmt.Sprintf("%d / %d (%s)", used, rule.Pages, periodLabel)
				}
			}
			if usage == "" {
				var used uint32
				if prints != nil {
					used = prints.Used(acc.User, record.Start(now, "month"))
				}
				usage = fmt.Sprintf("%d / %s (%s)", used, noLimit, monthLabel)
			}
			data.Synced = append(data.Synced, syncedRow{
				User:       acc.User,
				Display:    acc.Display,
				StateLabel: stateLabel,
				Usage:      usage,
				Disabled:   acc.Disabled,
				Blocked:    blocks != nil && blocks.Has(acc.User),
			})
		}
	}

	if blocks != nil {
		data.Blocked = blocks.List()
	}

	if len(cur.Administrators) > 0 {
		admins := append([]string(nil), cur.Administrators...)
		sortNames(admins)
		data.Admins = admins
	}

	if s.sessionsStore != nil {
		items := s.sessionsStore.List()
		data.ActiveSessions = make([]sessionRow, 0, len(items))
		for _, item := range items {
			originLabel := string(item.Origin)
			if item.Origin == session.OriginDomain || item.Origin == session.OriginWiFi {
				originLabel = i18n.T(lang, "origin."+string(item.Origin))
			}
			data.ActiveSessions = append(data.ActiveSessions, sessionRow{
				ID:      item.ID,
				User:    item.User,
				Machine: item.Machine,
				Origin:  originLabel,
			})
		}
	}
}

func (s *Server) endSession(w http.ResponseWriter, r *http.Request) {
	if !s.requirePost(w, r) {
		return
	}
	id := strings.TrimSpace(r.FormValue("id"))
	if id == "" || s.sessionsStore == nil {
		http.Redirect(w, r, "/users?ok=failed", http.StatusSeeOther)
		return
	}
	s.sessionsStore.End(id)
	http.Redirect(w, r, "/users?ok=session", http.StatusSeeOther)
}

func (s *Server) saveUsers(w http.ResponseWriter, r *http.Request) {
	if !s.requirePost(w, r) {
		return
	}

	s.mu.RLock()
	blocks := s.blocks
	s.mu.RUnlock()

	if blocks == nil {
		http.Redirect(w, r, "/users?ok=failed", http.StatusSeeOther)
		return
	}

	action := strings.TrimSpace(r.FormValue("action"))
	user := account.Name(r.FormValue("user"))
	if user == "" {
		http.Redirect(w, r, "/users?ok=failed", http.StatusSeeOther)
		return
	}

	switch action {
	case "block":
		if err := blocks.Add(user); err != nil {
			log.Printf("block user %q: %v", user, err)
			http.Redirect(w, r, "/users?ok=failed", http.StatusSeeOther)
			return
		}
		http.Redirect(w, r, "/users?ok=blocked", http.StatusSeeOther)
	case "unblock":
		if err := blocks.Remove(user); err != nil {
			log.Printf("unblock user %q: %v", user, err)
			http.Redirect(w, r, "/users?ok=failed", http.StatusSeeOther)
			return
		}
		http.Redirect(w, r, "/users?ok=unblocked", http.StatusSeeOther)
	default:
		http.Redirect(w, r, "/users?ok=failed", http.StatusSeeOther)
	}
}

func (s *Server) saveAdministrators(w http.ResponseWriter, r *http.Request) {
	if !s.requirePost(w, r) {
		return
	}

	action := strings.TrimSpace(r.FormValue("action"))
	user := account.Name(r.FormValue("user"))
	if user == "" || strings.EqualFold(user, ownerUser) {
		http.Redirect(w, r, "/users?ok=failed", http.StatusSeeOther)
		return
	}

	cur := s.currentSettings()
	switch action {
	case "add":
		if !account.Listed(cur.Administrators, user) {
			cur.Administrators = append(cur.Administrators, user)
		}
		sortNames(cur.Administrators)
		if s.live != nil {
			if err := s.live.Save(cur); err != nil {
				log.Printf("save administrators: %v", err)
				http.Redirect(w, r, "/users?ok=failed", http.StatusSeeOther)
				return
			}
		}
		http.Redirect(w, r, "/users?ok=admin", http.StatusSeeOther)
	case "remove":
		next := make([]string, 0, len(cur.Administrators))
		for _, item := range cur.Administrators {
			if strings.EqualFold(account.Name(item), user) {
				continue
			}
			next = append(next, item)
		}
		cur.Administrators = next
		if s.live != nil {
			if err := s.live.Save(cur); err != nil {
				log.Printf("remove administrator: %v", err)
				http.Redirect(w, r, "/users?ok=failed", http.StatusSeeOther)
				return
			}
		}
		http.Redirect(w, r, "/users?ok=admin_removed", http.StatusSeeOther)
	default:
		http.Redirect(w, r, "/users?ok=failed", http.StatusSeeOther)
	}
}

func sortNames(names []string) {
	sort.Slice(names, func(i, j int) bool {
		li := strings.ToLower(names[i])
		lj := strings.ToLower(names[j])
		if li != lj {
			return li < lj
		}
		return names[i] < names[j]
	})
}

func (s *Server) saveQuota(w http.ResponseWriter, r *http.Request) {
	if !s.requirePost(w, r) {
		return
	}

	s.mu.RLock()
	quotas := s.quotas
	s.mu.RUnlock()

	if quotas == nil {
		http.Redirect(w, r, "/users?ok=failed", http.StatusSeeOther)
		return
	}

	rawPages := strings.TrimSpace(r.FormValue("pages"))
	parsedPages, err := strconv.ParseUint(rawPages, 10, 32)
	if err != nil {
		http.Redirect(w, r, "/users?ok=failed", http.StatusSeeOther)
		return
	}

	rule := record.Rule{
		Pages:  uint32(parsedPages),
		Period: record.NormalizePeriod(r.FormValue("period")),
	}
	scope := strings.TrimSpace(r.FormValue("scope"))
	target := strings.TrimSpace(r.FormValue("target"))

	var saveErr error
	switch scope {
	case "all":
		saveErr = quotas.SaveAll(rule)
	case "group":
		if target == "" {
			http.Redirect(w, r, "/users?ok=failed", http.StatusSeeOther)
			return
		}
		saveErr = quotas.SaveGroup(target, rule)
	case "account":
		if account.Name(target) == "" {
			http.Redirect(w, r, "/users?ok=failed", http.StatusSeeOther)
			return
		}
		saveErr = quotas.SaveAccount(target, rule)
	default:
		http.Redirect(w, r, "/users?ok=failed", http.StatusSeeOther)
		return
	}

	if saveErr != nil {
		log.Printf("save quota (%s %q): %v", scope, target, saveErr)
		http.Redirect(w, r, "/users?ok=failed", http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, "/users?ok=quota", http.StatusSeeOther)
}

func parseDateBounds(fromRaw, toRaw string) (time.Time, time.Time) {
	var from, to time.Time
	if parsed, err := time.ParseInLocation("2006-01-02", strings.TrimSpace(fromRaw), time.Local); err == nil {
		from = parsed
	}
	if parsed, err := time.ParseInLocation("2006-01-02", strings.TrimSpace(toRaw), time.Local); err == nil {
		to = parsed.Add(24*time.Hour - time.Nanosecond)
	}
	return from, to
}

func (s *Server) filteredPrints(r *http.Request) ([]record.Print, string, string, string) {
	user := strings.TrimSpace(r.URL.Query().Get("user"))
	fromRaw := strings.TrimSpace(r.URL.Query().Get("from"))
	toRaw := strings.TrimSpace(r.URL.Query().Get("to"))
	from, to := parseDateBounds(fromRaw, toRaw)

	s.mu.RLock()
	prints := s.prints
	s.mu.RUnlock()

	if prints == nil {
		return nil, user, fromRaw, toRaw
	}
	return prints.List(user, from, to), user, fromRaw, toRaw
}

func (s *Server) hasArchiveFile(filesDir, name string) bool {
	if filesDir == "" || name == "" {
		return false
	}
	f, err := record.OpenFile(filesDir, name)
	if err != nil {
		return false
	}
	_ = f.Close()
	return true
}

func (s *Server) populateRecord(r *http.Request, data *pageData, cur settings.Settings, lang string) {
	items, user, fromRaw, toRaw := s.filteredPrints(r)

	s.mu.RLock()
	filesDir := s.filesDir
	s.mu.RUnlock()

	q := url.Values{}
	if user != "" {
		q.Set("user", user)
	}
	if fromRaw != "" {
		q.Set("from", fromRaw)
	}
	if toRaw != "" {
		q.Set("to", toRaw)
	}

	dateKey := stamp.Key(cur.DateFormat)
	rows := make([]recordRow, 0, len(items))
	for _, item := range items {
		rows = append(rows, recordRow{
			At:       stamp.Format(dateKey, item.At),
			User:     item.User,
			Machine:  item.Machine,
			Document: item.Document,
			Pages:    item.Pages,
			Printer:  item.Printer,
			File:     item.File,
			HasFile:  s.hasArchiveFile(filesDir, item.File),
		})
	}

	data.FilterUser = user
	data.FilterFrom = fromRaw
	data.FilterTo = toRaw
	data.CSVQuery = q.Encode()
	data.Records = rows
}

func (s *Server) serveRecordCSV(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		writeTextError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if !s.authenticated(r) {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}

	items, _, _, _ := s.filteredPrints(r)
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="denali-prints.csv"`)
	if r.Method == http.MethodHead {
		w.WriteHeader(http.StatusOK)
		return
	}

	cw := csv.NewWriter(w)
	_ = cw.Write([]string{"when", "user", "computer", "document", "pages", "printer"})
	for _, item := range items {
		_ = cw.Write([]string{
			item.At.UTC().Format(time.RFC3339),
			item.User,
			item.Machine,
			item.Document,
			strconv.FormatUint(uint64(item.Pages), 10),
			item.Printer,
		})
	}
	cw.Flush()
}

func (s *Server) serveRecordFile(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		writeTextError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if !s.authenticated(r) {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}

	s.mu.RLock()
	filesDir := s.filesDir
	s.mu.RUnlock()

	name := r.URL.Query().Get("name")
	f, err := record.OpenFile(filesDir, name)
	if err != nil {
		writeTextError(w, http.StatusNotFound, "not found")
		return
	}
	defer f.Close()

	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", filepath.Base(name)))
	if r.Method == http.MethodHead {
		w.WriteHeader(http.StatusOK)
		return
	}
	_, _ = io.Copy(w, f)
}
