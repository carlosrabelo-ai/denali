// Package hold tracks which print jobs have already been paused or reported.
package hold

import (
	"sync"

	"github.com/carlosrabelo/denali/server/server/internal/job"
)

// Tracker remembers held job IDs currently present in a queue so each job is
// paused and logged once until it leaves the queue or Reset is called.
type Tracker struct {
	mu    sync.Mutex
	known map[uint32]struct{}
}

// New creates an empty Tracker.
func New() *Tracker {
	return &Tracker{known: make(map[uint32]struct{})}
}

// Classify splits unseen, non-spooling jobs into jobs that still need Pause
// and already-paused jobs that only need reporting, forgetting absent job IDs.
func (t *Tracker) Classify(jobs []job.Job) (pause, report []job.Job) {
	t.mu.Lock()
	defer t.mu.Unlock()

	present := make(map[uint32]struct{}, len(jobs))
	for _, item := range jobs {
		present[item.ID] = struct{}{}
		if item.Spooling() {
			continue
		}
		if _, ok := t.known[item.ID]; ok {
			continue
		}
		if item.Paused() {
			report = append(report, item)
		} else {
			pause = append(pause, item)
		}
	}
	t.retainLocked(present)
	return pause, report
}

// Mark records id as known so future polls do not treat it as new.
func (t *Tracker) Mark(id uint32) {
	t.mu.Lock()
	defer t.mu.Unlock()

	t.known[id] = struct{}{}
}

// Reset forgets all tracked job IDs.
func (t *Tracker) Reset() {
	t.mu.Lock()
	defer t.mu.Unlock()

	t.known = make(map[uint32]struct{})
}

// Known reports whether id has already been marked in the current cycle.
func (t *Tracker) Known(id uint32) bool {
	t.mu.Lock()
	defer t.mu.Unlock()

	_, ok := t.known[id]
	return ok
}

// Retain forgets any tracked job IDs not included in present.
func (t *Tracker) Retain(present map[uint32]struct{}) {
	t.mu.Lock()
	defer t.mu.Unlock()

	t.retainLocked(present)
}

func (t *Tracker) retainLocked(present map[uint32]struct{}) {
	for id := range t.known {
		if _, ok := present[id]; !ok {
			delete(t.known, id)
		}
	}
}
