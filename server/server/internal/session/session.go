// Package session tracks authenticated teacher workstation sessions in memory.
package session

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/carlosrabelo/denali/server/server/internal/account"
)

// Origin identifies how a workstation session authenticated.
type Origin string

const (
	// OriginDomain marks a workstation session authenticated via domain trust.
	OriginDomain Origin = "domain"
	// OriginWiFi marks a workstation session authenticated with explicit credentials.
	OriginWiFi Origin = "wifi"
)

// Session represents one active teacher workstation authorization.
type Session struct {
	ID      string
	User    string
	Machine string
	Origin  Origin
	Until   time.Time
}

// Machine normalizes computer and UNC names to a canonical lowercase identifier.
func Machine(name string) string {
	trimmed := strings.TrimLeft(strings.TrimSpace(name), `\`)
	return strings.ToLower(strings.TrimSpace(trimmed))
}

// Store maintains active workstation sessions in memory keyed by token.
type Store struct {
	mu    sync.RWMutex
	items map[string]Session
	now   func() time.Time
}

// New constructs an empty workstation session Store.
func New() *Store {
	return &Store{
		items: make(map[string]Session),
		now:   time.Now,
	}
}

func (s *Store) currentTime() time.Time {
	if s != nil && s.now != nil {
		return s.now()
	}
	return time.Now()
}

func (s *Store) pruneLocked(now time.Time) {
	for id, item := range s.items {
		if !now.Before(item.Until) {
			delete(s.items, id)
		}
	}
}

func randomToken(n int) string {
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		panic(err)
	}
	return hex.EncodeToString(buf)
}

// Put registers a new workstation session, replacing any prior session for machine.
func (s *Store) Put(user, machine string, origin Origin, until time.Time) (Session, error) {
	if s == nil {
		return Session{}, errors.New("session store unavailable")
	}
	normUser := account.Name(user)
	normMachine := Machine(machine)
	if normUser == "" || normMachine == "" {
		return Session{}, errors.New("user and machine are required")
	}

	now := s.currentTime()
	item := Session{
		ID:      randomToken(16),
		User:    normUser,
		Machine: normMachine,
		Origin:  origin,
		Until:   until,
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	s.pruneLocked(now)
	for id, existing := range s.items {
		if existing.Machine == normMachine {
			delete(s.items, id)
		}
	}
	s.items[item.ID] = item
	return item, nil
}

// Get returns the active session for id if present and unexpired.
func (s *Store) Get(id string) (Session, bool) {
	if s == nil || id == "" {
		return Session{}, false
	}

	now := s.currentTime()
	s.mu.Lock()
	defer s.mu.Unlock()

	item, ok := s.items[id]
	if !ok {
		return Session{}, false
	}
	if !now.Before(item.Until) {
		delete(s.items, id)
		return Session{}, false
	}
	return item, true
}

// Touch extends the expiration timestamp of an active session.
func (s *Store) Touch(id string, until time.Time) (Session, bool) {
	if s == nil || id == "" {
		return Session{}, false
	}

	now := s.currentTime()
	s.mu.Lock()
	defer s.mu.Unlock()

	item, ok := s.items[id]
	if !ok {
		return Session{}, false
	}
	if !now.Before(item.Until) {
		delete(s.items, id)
		return Session{}, false
	}
	item.Until = until
	s.items[id] = item
	return item, true
}

// End revokes id and every session associated with the same computer.
func (s *Store) End(id string) {
	if s == nil || id == "" {
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	item, ok := s.items[id]
	delete(s.items, id)
	if !ok {
		return
	}
	for k, existing := range s.items {
		if existing.Machine == item.Machine {
			delete(s.items, k)
		}
	}
}

// EndMachine revokes every active session belonging to machine.
func (s *Store) EndMachine(machine string) {
	if s == nil {
		return
	}
	normMachine := Machine(machine)
	if normMachine == "" {
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	for k, existing := range s.items {
		if existing.Machine == normMachine {
			delete(s.items, k)
		}
	}
}

// List prunes expired entries and returns active sessions ordered by machine and user.
func (s *Store) List() []Session {
	if s == nil {
		return nil
	}

	now := s.currentTime()
	s.mu.Lock()
	s.pruneLocked(now)
	out := make([]Session, 0, len(s.items))
	for _, item := range s.items {
		out = append(out, item)
	}
	s.mu.Unlock()

	sort.Slice(out, func(i, j int) bool {
		if out[i].Machine != out[j].Machine {
			return out[i].Machine < out[j].Machine
		}
		if !strings.EqualFold(out[i].User, out[j].User) {
			return strings.ToLower(out[i].User) < strings.ToLower(out[j].User)
		}
		return out[i].ID < out[j].ID
	})
	return out
}

// Allows reports whether user currently holds an active session on machine.
func (s *Store) Allows(user, machine string) bool {
	if s == nil {
		return false
	}
	normUser := account.Name(user)
	normMachine := Machine(machine)
	if normUser == "" || normMachine == "" {
		return false
	}

	now := s.currentTime()
	s.mu.RLock()
	defer s.mu.RUnlock()

	for _, item := range s.items {
		if !now.Before(item.Until) {
			continue
		}
		if item.Machine == normMachine && strings.EqualFold(item.User, normUser) {
			return true
		}
	}
	return false
}
