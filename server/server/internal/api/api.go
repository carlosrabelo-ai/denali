// Package api serves the teacher workstation JSON HTTP API.
package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/carlosrabelo/denali/server/server/internal/account"
	"github.com/carlosrabelo/denali/server/server/internal/directory"
	"github.com/carlosrabelo/denali/server/server/internal/pass"
	"github.com/carlosrabelo/denali/server/server/internal/session"
)

const (
	sessionLength = 12 * time.Hour
	maxBodyBytes  = 4096
	dirTimeout    = 5 * time.Second
	tokenHeader   = "X-Denali-Token"
)

// Line describes one printed document entry in Report.
type Line struct {
	When     string `json:"when"`
	Document string `json:"document"`
	Pages    uint32 `json:"pages"`
	Printer  string `json:"printer"`
}

// Report returns usage totals, active quota limit, and print history for a user.
type Report struct {
	Ok     bool   `json:"ok"`
	User   string `json:"user"`
	Pages  uint32 `json:"pages"`
	Limit  uint32 `json:"limit"`
	Period string `json:"period"`
	Prints []Line `json:"prints"`
}

// HeldJob describes one held document matching a workstation session.
type HeldJob struct {
	ID       uint32 `json:"id"`
	User     string `json:"-"`
	Machine  string `json:"-"`
	Document string `json:"document"`
	Pages    uint32 `json:"pages"`
	Reason   string `json:"reason"`
}

// Server serves /api/* JSON endpoints for the teacher workstation client.
type Server struct {
	Dir      directory.Directory
	Sessions *session.Store
	Usage    func(user string) Report
	Held     func() []HeldJob
	Passes   *pass.Store
	Page     func() string
}

type authRequest struct {
	User     string `json:"user"`
	Password string `json:"password"`
	Machine  string `json:"machine"`
}

type statusResponse struct {
	Ok    bool   `json:"ok"`
	Error string `json:"error,omitempty"`
}

type tokenResponse struct {
	Ok    bool   `json:"ok"`
	Token string `json:"token"`
}

type heldResponse struct {
	Ok   bool      `json:"ok"`
	Jobs []HeldJob `json:"jobs"`
}

type openResponse struct {
	Ok  bool   `json:"ok"`
	URL string `json:"url"`
}

// ServeHTTP enforces JSON headers, POST-only access, and dispatches /api/* routes.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")

	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	switch r.URL.Path {
	case "/api/domain":
		s.handleDomain(w, r)
	case "/api/login":
		s.handleLogin(w, r)
	case "/api/online":
		s.handleOnline(w, r)
	case "/api/logout":
		s.handleLogout(w, r)
	case "/api/usage":
		s.handleUsage(w, r)
	case "/api/held":
		s.handleHeld(w, r)
	case "/api/open":
		s.handleOpen(w, r)
	default:
		writeError(w, http.StatusNotFound, "not found")
	}
}

func (s *Server) handleDomain(w http.ResponseWriter, r *http.Request) {
	var req authRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request")
		return
	}
	user := account.Name(req.User)
	machine := session.Machine(req.Machine)
	if user == "" || machine == "" {
		writeError(w, http.StatusBadRequest, "user and machine are required")
		return
	}
	if s.Dir == nil || s.Sessions == nil {
		writeError(w, http.StatusServiceUnavailable, "directory unavailable")
		return
	}

	dirCtx, cancel := context.WithTimeout(r.Context(), dirTimeout)
	allowed, err := s.Dir.Enabled(dirCtx, user)
	cancel()
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "directory unavailable")
		return
	}
	if !allowed {
		writeError(w, http.StatusUnauthorized, "account not allowed")
		return
	}

	sess, err := s.Sessions.Put(user, machine, session.OriginDomain, time.Now().Add(sessionLength))
	if err != nil {
		writeError(w, http.StatusBadRequest, "user and machine are required")
		return
	}
	writeJSON(w, http.StatusOK, tokenResponse{Ok: true, Token: sess.ID})
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var req authRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request")
		return
	}
	user := account.Name(req.User)
	machine := session.Machine(req.Machine)
	if user == "" || machine == "" {
		writeError(w, http.StatusBadRequest, "user and machine are required")
		return
	}
	if strings.TrimSpace(req.Password) == "" {
		writeError(w, http.StatusUnauthorized, "credentials refused")
		return
	}
	if s.Dir == nil || s.Sessions == nil {
		writeError(w, http.StatusServiceUnavailable, "directory unavailable")
		return
	}

	dirCtx, cancel := context.WithTimeout(r.Context(), dirTimeout)
	err := s.Dir.Authenticate(dirCtx, user, req.Password)
	cancel()
	if err != nil {
		if errors.Is(err, directory.ErrCredentialsRefused) {
			writeError(w, http.StatusUnauthorized, "credentials refused")
			return
		}
		writeError(w, http.StatusServiceUnavailable, "directory unavailable")
		return
	}

	sess, err := s.Sessions.Put(user, machine, session.OriginWiFi, time.Now().Add(sessionLength))
	if err != nil {
		writeError(w, http.StatusBadRequest, "user and machine are required")
		return
	}
	writeJSON(w, http.StatusOK, tokenResponse{Ok: true, Token: sess.ID})
}

func (s *Server) requireToken(w http.ResponseWriter, r *http.Request) (session.Session, bool) {
	if s.Sessions == nil {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return session.Session{}, false
	}
	token := strings.TrimSpace(r.Header.Get(tokenHeader))
	if token == "" {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return session.Session{}, false
	}
	item, ok := s.Sessions.Get(token)
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return session.Session{}, false
	}
	return item, true
}

func (s *Server) handleOnline(w http.ResponseWriter, r *http.Request) {
	item, ok := s.requireToken(w, r)
	if !ok {
		return
	}
	if _, updated := s.Sessions.Touch(item.ID, time.Now().Add(sessionLength)); !updated {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	writeJSON(w, http.StatusOK, statusResponse{Ok: true})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	item, ok := s.requireToken(w, r)
	if !ok {
		return
	}
	s.Sessions.EndMachine(item.Machine)
	writeJSON(w, http.StatusOK, statusResponse{Ok: true})
}

func (s *Server) handleUsage(w http.ResponseWriter, r *http.Request) {
	item, ok := s.requireToken(w, r)
	if !ok {
		return
	}

	rep := Report{
		Ok:     true,
		User:   item.User,
		Prints: []Line{},
	}
	if s.Usage != nil {
		rep = s.Usage(item.User)
		rep.Ok = true
		if rep.User == "" {
			rep.User = item.User
		}
		if rep.Prints == nil {
			rep.Prints = []Line{}
		}
	}
	writeJSON(w, http.StatusOK, rep)
}

func (s *Server) handleHeld(w http.ResponseWriter, r *http.Request) {
	item, ok := s.requireToken(w, r)
	if !ok {
		return
	}

	jobs := make([]HeldJob, 0)
	if s.Held != nil {
		for _, candidate := range s.Held() {
			if strings.EqualFold(account.Name(candidate.User), item.User) &&
				session.Machine(candidate.Machine) == item.Machine {
				jobs = append(jobs, candidate)
			}
		}
	}
	writeJSON(w, http.StatusOK, heldResponse{Ok: true, Jobs: jobs})
}

func (s *Server) handleOpen(w http.ResponseWriter, r *http.Request) {
	item, ok := s.requireToken(w, r)
	if !ok {
		return
	}
	if s.Passes == nil {
		writeError(w, http.StatusServiceUnavailable, "handoff unavailable")
		return
	}

	ticket := s.Passes.Issue(pass.Ticket{User: item.User})
	if ticket == "" {
		writeError(w, http.StatusServiceUnavailable, "handoff unavailable")
		return
	}

	base := ""
	if s.Page != nil {
		base = strings.TrimRight(strings.TrimSpace(s.Page()), "/")
	}
	if base == "" && r.Host != "" {
		base = "http://" + r.Host
	}
	writeJSON(w, http.StatusOK, openResponse{
		Ok:  true,
		URL: base + "/enter?ticket=" + ticket,
	})
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dest any) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(dest); err != nil {
		return err
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		return errors.New("trailing data")
	}
	return nil
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, statusResponse{Ok: false, Error: msg})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
