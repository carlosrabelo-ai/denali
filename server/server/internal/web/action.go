package web

import (
	"fmt"
	"log"
	"net/http"
	"strconv"
)

func (s *Server) parsePostJobID(w http.ResponseWriter, r *http.Request) (uint32, bool) {
	if r.Method != http.MethodPost {
		writeTextError(w, http.StatusMethodNotAllowed, "method not allowed")
		return 0, false
	}
	if !s.authenticated(r) {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return 0, false
	}
	if err := parseForm(w, r); err != nil {
		writeTextError(w, http.StatusBadRequest, "bad request")
		return 0, false
	}
	if !validCSRF(r) {
		writeTextError(w, http.StatusBadRequest, "expired session")
		return 0, false
	}
	parsed, err := strconv.ParseUint(r.FormValue("id"), 10, 32)
	if err != nil {
		http.Redirect(w, r, "/?ok=failed", http.StatusSeeOther)
		return 0, false
	}
	return uint32(parsed), true
}

func (s *Server) handleRelease(w http.ResponseWriter, r *http.Request) {
	id, ok := s.parsePostJobID(w, r)
	if !ok {
		return
	}
	entry, found := s.board.Find(id)
	if !found || entry.Job.Spooling() || !s.owns(r, entry.Job) {
		http.Redirect(w, r, "/?ok=failed", http.StatusSeeOther)
		return
	}

	if allowed, reason := s.permit(entry.Job); !allowed {
		if reason == "quota" {
			if left, hasLimit := s.remain(entry.Job.User); hasLimit && left > 0 {
				http.Redirect(w, r, fmt.Sprintf("/?ok=quota&left=%d", left), http.StatusSeeOther)
				return
			}
			http.Redirect(w, r, "/?ok=quota", http.StatusSeeOther)
			return
		}
		http.Redirect(w, r, "/?ok=failed", http.StatusSeeOther)
		return
	}

	s.mu.RLock()
	releaseFn := s.release
	s.mu.RUnlock()

	var err error
	if releaseFn != nil {
		err = releaseFn(r.Context(), entry.Job)
	} else {
		err = s.queue.Resume(r.Context(), entry.Job.ID)
		if err == nil {
			s.board.Finish(entry.Job.ID, "released")
		}
	}
	if err != nil {
		log.Printf("release job %d: %v", entry.Job.ID, err)
		http.Redirect(w, r, "/?ok=failed", http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, "/?ok=released", http.StatusSeeOther)
}

func (s *Server) handleCancel(w http.ResponseWriter, r *http.Request) {
	id, ok := s.parsePostJobID(w, r)
	if !ok {
		return
	}
	entry, found := s.board.Find(id)
	if !found || !s.owns(r, entry.Job) {
		http.Redirect(w, r, "/?ok=failed", http.StatusSeeOther)
		return
	}
	if err := s.queue.Delete(r.Context(), id); err != nil {
		log.Printf("cancel job %d: %v", id, err)
		http.Redirect(w, r, "/?ok=failed", http.StatusSeeOther)
		return
	}
	s.board.Finish(id, "cancelled")
	http.Redirect(w, r, "/?ok=cancelled", http.StatusSeeOther)
}
