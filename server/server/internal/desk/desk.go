// Package desk tracks held print jobs and recent station actions in memory.
package desk

import (
	"sort"
	"sync"
	"time"

	"github.com/carlosrabelo/denali/server/server/internal/job"
)

const maxEvents = 20

// Entry represents a job currently held on the release station board.
type Entry struct {
	Job    job.Job
	HeldAt time.Time
	Note   string
}

// Event records a completed station action (such as forwarded, released, or cancelled).
type Event struct {
	At       time.Time
	ID       uint32
	User     string
	Document string
	Action   string
}

// Board maintains a synchronized snapshot of held jobs and recent actions.
type Board struct {
	mu       sync.RWMutex
	printer  string
	held     map[uint32]Entry
	released map[uint32]struct{}
	events   []Event
	now      func() time.Time
}

// New constructs a Board for the named printer queue.
func New(printer string) *Board {
	return &Board{
		printer:  printer,
		held:     make(map[uint32]Entry),
		released: make(map[uint32]struct{}),
		now:      time.Now,
	}
}

// Printer returns the current virtual queue name displayed by the board.
func (b *Board) Printer() string {
	b.mu.RLock()
	defer b.mu.RUnlock()

	return b.printer
}

// Rename switches the displayed printer name and clears current held jobs.
func (b *Board) Rename(printer string) {
	b.mu.Lock()
	defer b.mu.Unlock()

	b.printer = printer
	b.held = make(map[uint32]Entry)
	b.released = make(map[uint32]struct{})
}

// Sync reconciles held jobs with the latest queue snapshot, preserving HeldAt
// timestamps and hiding released jobs until they leave the spooler.
func (b *Board) Sync(jobs []job.Job) {
	b.mu.Lock()
	defer b.mu.Unlock()

	now := b.now()
	present := make(map[uint32]struct{}, len(jobs))
	next := make(map[uint32]Entry, len(jobs))

	for _, item := range jobs {
		present[item.ID] = struct{}{}
		if _, hidden := b.released[item.ID]; hidden {
			continue
		}
		if prev, ok := b.held[item.ID]; ok {
			next[item.ID] = Entry{
				Job:    item,
				HeldAt: prev.HeldAt,
				Note:   prev.Note,
			}
			continue
		}
		next[item.ID] = Entry{
			Job:    item,
			HeldAt: now,
		}
	}

	for id := range b.released {
		if _, ok := present[id]; !ok {
			delete(b.released, id)
		}
	}
	b.held = next
}

// Note removes item from held entries, hides its ID until it leaves the
// queue, and prepends an action event.
func (b *Board) Note(item job.Job, action string) {
	b.mu.Lock()
	defer b.mu.Unlock()

	delete(b.held, item.ID)
	b.released[item.ID] = struct{}{}
	b.prependEventLocked(item, action)
}

// Finish removes job id from held entries, populates user/document from the
// held snapshot when present, hides its ID, and records an action event.
func (b *Board) Finish(id uint32, action string) {
	b.mu.Lock()
	defer b.mu.Unlock()

	item := job.Job{ID: id}
	if prev, ok := b.held[id]; ok {
		item = prev.Job
	}
	delete(b.held, id)
	b.released[id] = struct{}{}
	b.prependEventLocked(item, action)
}

// SetNotes updates per-job status notes for currently held entries.
func (b *Board) SetNotes(notes map[uint32]string) {
	b.mu.Lock()
	defer b.mu.Unlock()

	for id, entry := range b.held {
		entry.Note = notes[id]
		b.held[id] = entry
	}
}

// Find returns the currently held entry for id if present.
func (b *Board) Find(id uint32) (Entry, bool) {
	b.mu.RLock()
	defer b.mu.RUnlock()

	entry, ok := b.held[id]
	return entry, ok
}

// Snapshot returns held entries (oldest HeldAt first, ascending ID tie-break)
// and a copy of recent events (newest first).
func (b *Board) Snapshot() ([]Entry, []Event) {
	b.mu.RLock()
	defer b.mu.RUnlock()

	entries := make([]Entry, 0, len(b.held))
	for _, entry := range b.held {
		entries = append(entries, entry)
	}
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].HeldAt.Equal(entries[j].HeldAt) {
			return entries[i].Job.ID < entries[j].Job.ID
		}
		return entries[i].HeldAt.Before(entries[j].HeldAt)
	})

	events := make([]Event, len(b.events))
	copy(events, b.events)
	return entries, events
}

func (b *Board) prependEventLocked(item job.Job, action string) {
	ev := Event{
		At:       b.now(),
		ID:       item.ID,
		User:     item.User,
		Document: item.Document,
		Action:   action,
	}
	b.events = append([]Event{ev}, b.events...)
	if len(b.events) > maxEvents {
		b.events = b.events[:maxEvents]
	}
}
