package web

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"net/http"
	"strings"
	"time"

	"github.com/carlosrabelo/denali/server/server/internal/account"
	"github.com/carlosrabelo/denali/server/server/internal/desk"
	"github.com/carlosrabelo/denali/server/server/internal/directory"
	"github.com/carlosrabelo/denali/server/server/internal/job"
)

const (
	sessionCookie = "denali_session"
	csrfCookie    = "denali_csrf"
	sessionLength = 12 * time.Hour
	authTimeout   = 5 * time.Second
	maxBodyBytes  = 1 << 16
)

type seat struct {
	until time.Time
	user  string
}

func (s *Server) secret() string {
	s.mu.RLock()
	fn := s.password
	s.mu.RUnlock()

	if fn == nil {
		return ""
	}
	return fn()
}

func (s *Server) ldap() directory.Directory {
	s.mu.RLock()
	fn := s.dir
	s.mu.RUnlock()

	if fn == nil {
		return nil
	}
	return fn()
}

func (s *Server) staff(user string) bool {
	if user == "" {
		return false
	}
	s.mu.RLock()
	fn := s.staffFn
	s.mu.RUnlock()

	if fn == nil {
		return false
	}
	return fn(user)
}

func (s *Server) operator(user string) bool {
	return user == "" || s.staff(user)
}

func (s *Server) open() bool {
	return s.ldap() != nil || s.secret() != ""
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

func (s *Server) sessionUser(r *http.Request) (string, bool) {
	c, err := r.Cookie(sessionCookie)
	if err != nil || c.Value == "" {
		return "", false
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
		return "", false
	}
	if item.user != "" {
		return item.user, true
	}
	if s.ldap() != nil || s.secret() == "" {
		return "", false
	}
	return "", true
}

func (s *Server) authenticated(r *http.Request) bool {
	_, ok := s.sessionUser(r)
	return ok
}

func (s *Server) owns(r *http.Request, item job.Job) bool {
	user, ok := s.sessionUser(r)
	if !ok {
		return false
	}
	if s.operator(user) {
		return true
	}
	return sameAccount(item.User, user)
}

func sameAccount(a, b string) bool {
	na := account.Name(a)
	nb := account.Name(b)
	return na != "" && nb != "" && strings.EqualFold(na, nb)
}

func ownJobs(entries []desk.Entry, user string) []desk.Entry {
	out := make([]desk.Entry, 0, len(entries))
	for _, entry := range entries {
		if sameAccount(entry.Job.User, user) {
			out = append(out, entry)
		}
	}
	return out
}

func ownEvents(events []desk.Event, user string) []desk.Event {
	out := make([]desk.Event, 0, len(events))
	for _, ev := range events {
		if sameAccount(ev.User, user) {
			out = append(out, ev)
		}
	}
	return out
}

func (s *Server) newSession(w http.ResponseWriter, user string) {
	token := randomHex(16)

	s.mu.Lock()
	s.sessions[token] = seat{
		until: time.Now().Add(sessionLength),
		user:  user,
	}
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
		if dir := s.ldap(); dir != nil {
			user := strings.TrimSpace(r.FormValue("user"))
			pass := r.FormValue("password")
			if user == "" || pass == "" {
				http.Redirect(w, r, "/login?err=1", http.StatusSeeOther)
				return
			}
			authCtx, cancel := context.WithTimeout(r.Context(), authTimeout)
			err := dir.Authenticate(authCtx, user, pass)
			cancel()
			if err != nil {
				http.Redirect(w, r, "/login?err=1", http.StatusSeeOther)
				return
			}
			s.newSession(w, account.Name(user))
			http.Redirect(w, r, "/", http.StatusSeeOther)
			return
		}
		if !s.open() || !sameSecret(r.FormValue("password"), s.secret()) {
			http.Redirect(w, r, "/login?err=1", http.StatusSeeOther)
			return
		}
		s.newSession(w, "")
		http.Redirect(w, r, "/", http.StatusSeeOther)
	default:
		writeTextError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (s *Server) handleEnter(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		writeTextError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	s.mu.RLock()
	passes := s.passes
	s.mu.RUnlock()

	if passes == nil {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}
	got, ok := passes.Take(strings.TrimSpace(r.URL.Query().Get("ticket")))
	if !ok {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}
	user := account.Name(got.User)
	if user == "" {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}
	s.newSession(w, user)
	http.Redirect(w, r, "/", http.StatusSeeOther)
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
