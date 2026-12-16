// Package agent polls a backing print queue, holds incoming jobs, and
// forwards approved jobs to downstream printers.
package agent

import (
	"context"
	"errors"
	"log"
	"sync"
	"time"

	"github.com/carlosrabelo/denali/server/server/internal/hold"
	"github.com/carlosrabelo/denali/server/server/internal/job"
	"github.com/carlosrabelo/denali/server/server/internal/notify"
	"github.com/carlosrabelo/denali/server/server/internal/spool"
)

// Syncer receives the current snapshot of held and spooling jobs after a poll.
type Syncer interface {
	Sync(held []job.Job)
}

// Decider decides whether a non-spooling job may be forwarded automatically.
type Decider interface {
	Allow(item job.Job) (bool, string)
}

// Sender forwards an approved job to a physical printer.
type Sender interface {
	Send(ctx context.Context, item job.Job) error
}

type pinner interface {
	Pin() func()
}

type noter interface {
	SetNotes(notes map[uint32]string)
}

// Agent polls a spool.Queue at a fixed interval and applies the hold policy.
type Agent struct {
	queue    spool.Queue
	notifier notify.Notifier
	interval time.Duration
	tracker  *hold.Tracker

	mu      sync.RWMutex
	syncer  Syncer
	decider Decider
	sender  Sender
}

// New constructs an Agent polling queue with notifier at the given interval.
func New(queue spool.Queue, notifier notify.Notifier, interval time.Duration) *Agent {
	if queue == nil {
		queue = spool.Idle{}
	}
	return &Agent{
		queue:    queue,
		notifier: notifier,
		interval: interval,
		tracker:  hold.New(),
	}
}

// Watch registers a Syncer to receive held-job snapshots after each poll.
func (a *Agent) Watch(s Syncer) {
	a.mu.Lock()
	defer a.mu.Unlock()

	a.syncer = s
}

// Route configures optional automatic forwarding policy and sender hooks.
func (a *Agent) Route(decider Decider, sender Sender) {
	a.mu.Lock()
	defer a.mu.Unlock()

	a.decider = decider
	a.sender = sender
}

// Reset forgets all previously tracked jobs so they are evaluated fresh.
func (a *Agent) Reset() {
	a.tracker.Reset()
}

// Run polls the queue immediately and then on each tick until ctx is cancelled.
func (a *Agent) Run(ctx context.Context) error {
	if a.interval <= 0 {
		return errors.New("poll interval must be greater than zero")
	}
	if ctx.Err() != nil {
		return nil
	}

	a.poll(ctx)

	ticker := time.NewTicker(a.interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			a.poll(ctx)
		}
	}
}

func (a *Agent) poll(ctx context.Context) {
	if p, ok := a.queue.(pinner); ok {
		defer p.Pin()()
	}

	jobs, err := a.queue.Jobs(ctx)
	if err != nil {
		log.Printf("list jobs: %v", err)
		return
	}

	a.mu.RLock()
	syncer := a.syncer
	decider := a.decider
	sender := a.sender
	a.mu.RUnlock()

	present := make(map[uint32]struct{}, len(jobs))
	held := make([]job.Job, 0, len(jobs))
	notes := make(map[uint32]string)

	for _, item := range jobs {
		present[item.ID] = struct{}{}
		if item.Spooling() {
			held = append(held, item)
			continue
		}

		reason := ""
		if decider != nil && sender != nil {
			allow, why := decider.Allow(item)
			if allow {
				if err := sender.Send(ctx, item); err == nil {
					log.Printf(
						"[FORWARDED] JobID: %d | User: %s | Host: %s | Doc: %s",
						item.ID,
						item.User,
						item.Machine,
						item.Document,
					)
					delete(present, item.ID)
					continue
				} else {
					log.Printf("forward job %d: %v", item.ID, err)
				}
			} else {
				reason = why
			}
		}

		if !item.Paused() {
			if err := a.queue.Pause(ctx, item.ID); err != nil {
				log.Printf("pause job %d: %v", item.ID, err)
				continue
			}
			item.Status |= job.StatusPaused
		}

		if reason != "" {
			notes[item.ID] = reason
		}

		if !a.tracker.Known(item.ID) {
			if a.notifier != nil {
				if err := a.notifier.Held(ctx, item); err != nil {
					log.Printf("notify job %d: %v", item.ID, err)
				} else {
					a.tracker.Mark(item.ID)
				}
			} else {
				a.tracker.Mark(item.ID)
			}
		}

		if item.Paused() || item.Spooling() {
			held = append(held, item)
		}
	}

	a.tracker.Retain(present)

	if syncer != nil {
		syncer.Sync(held)
		if n, ok := syncer.(noter); ok {
			n.SetNotes(notes)
		}
	}
}
