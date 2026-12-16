package web

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"net/http"
	"time"
)

const (
	sessionCookie = "denali_session"
	csrfCookie    = "denali_csrf"
	sessionLength = 12 * time.Hour
	maxBodyBytes  = 1 << 16
)

type seat struct {
	until time.Time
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

func (s *Server) open() bool {
	return s.secret() != ""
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
	if !s.open() {
		return false
	}
	c, err := r.Cookie(sessionCookie)
	if err != nil || c.Value == "" {
		return false
	}

	now := time.Now()
	s.mu.Lock()
	defer s.mu.Unlock()

	for k, item := range s.sessions {
		if !now.Before(item.until) {
			delete(s.sessions, k)
		}
	}
	item, ok := s.sessions[c.Value]
	return ok && now.Before(item.until)
}

func (s *Server) newSession(w http.ResponseWriter) {
	token := randomHex(16)

	s.mu.Lock()
	s.sessions[token] = seat{until: time.Now().Add(sessionLength)}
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
		if !s.open() || !sameSecret(r.FormValue("password"), s.secret()) {
			http.Redirect(w, r, "/login?err=1", http.StatusSeeOther)
			return
		}
		s.newSession(w)
		http.Redirect(w, r, "/", http.StatusSeeOther)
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
