package admin

import (
	"context"
	"errors"
	"log"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/carlosrabelo/denali/server/server/internal/account"
	"github.com/carlosrabelo/denali/server/server/internal/directory"
	"github.com/carlosrabelo/denali/server/server/internal/i18n"
	"github.com/carlosrabelo/denali/server/server/internal/record"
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
	s.mu.RUnlock()

	if book != nil {
		accounts := book.Accounts()
		data.Synced = make([]syncedRow, 0, len(accounts))
		for _, acc := range accounts {
			stateLabel := i18n.T(lang, "state.enabled")
			if acc.Disabled {
				stateLabel = i18n.T(lang, "state.disabled")
			}
			data.Synced = append(data.Synced, syncedRow{
				User:       acc.User,
				Display:    acc.Display,
				StateLabel: stateLabel,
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
