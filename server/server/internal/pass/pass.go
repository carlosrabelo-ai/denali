// Package pass issues and redeems single-use browser handoff tickets.
package pass

import (
	"crypto/rand"
	"encoding/hex"
	"sync"
	"time"

	"github.com/carlosrabelo/denali/server/server/internal/account"
)

const ticketTTL = 90 * time.Second

// Ticket holds the normalized user identity associated with a handoff ticket.
type Ticket struct {
	User string
}

type entry struct {
	ticket Ticket
	until  time.Time
}

// Store issues and redeems short-lived single-use tickets in memory.
type Store struct {
	mu    sync.Mutex
	items map[string]entry
	now   func() time.Time
}

// New constructs an empty handoff ticket Store.
func New() *Store {
	return &Store{
		items: make(map[string]entry),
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
		if !now.Before(item.until) {
			delete(s.items, id)
		}
	}
}

func randomHex(n int) string {
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		panic(err)
	}
	return hex.EncodeToString(buf)
}

// Issue creates a 32-hex single-use ticket valid for 90 seconds.
func (s *Store) Issue(ticket Ticket) string {
	if s == nil {
		return ""
	}
	user := account.Name(ticket.User)
	if user == "" {
		return ""
	}

	now := s.currentTime()
	id := randomHex(16)

	s.mu.Lock()
	defer s.mu.Unlock()

	s.pruneLocked(now)
	s.items[id] = entry{
		ticket: Ticket{User: user},
		until:  now.Add(ticketTTL),
	}
	return id
}

// Take redeems and deletes id, returning the Ticket only if valid and unexpired.
func (s *Store) Take(id string) (Ticket, bool) {
	if s == nil || id == "" {
		return Ticket{}, false
	}

	now := s.currentTime()
	s.mu.Lock()
	defer s.mu.Unlock()

	s.pruneLocked(now)
	item, ok := s.items[id]
	delete(s.items, id)
	if !ok || !now.Before(item.until) {
		return Ticket{}, false
	}
	return item.ticket, true
}
