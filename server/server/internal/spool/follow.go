package spool

import (
	"context"
	"log"
	"sync"

	"github.com/carlosrabelo/denali/server/server/internal/job"
)

// Follow wraps a Queue and dynamically switches underlying queues as desired
// queue selection changes, unless pinned to a specific queue name.
type Follow struct {
	mu       sync.Mutex
	name     string
	current  Queue
	demo     bool
	pinned   bool
	want     func() string
	open     func(string) (Queue, error)
	onSwitch func(string)
}

var _ Queue = (*Follow)(nil)

// NewFollow constructs a Follow wrapper over an initial queue.
func NewFollow(name string, current Queue, demo bool, want func() string, open func(string) (Queue, error), onSwitch func(string)) *Follow {
	if current == nil {
		current = Idle{}
	}
	if open == nil {
		open = Open
	}
	return &Follow{
		name:     name,
		current:  current,
		demo:     demo,
		want:     want,
		open:     open,
		onSwitch: onSwitch,
	}
}

// Pin switches to name and prevents automatic switches from want() until Use or
// Pin("") is called.
func (f *Follow) Pin(name string) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	if name == "" {
		f.pinned = false
		return nil
	}
	f.pinned = true
	return f.useLocked(name)
}

// Use unpins automatic selection and switches to name.
func (f *Follow) Use(name string) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.pinned = false
	return f.useLocked(name)
}

// Name returns the current queue name.
func (f *Follow) Name() string {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.name
}

// Jobs refreshes the active queue if needed and returns its current jobs.
func (f *Follow) Jobs(ctx context.Context) ([]job.Job, error) {
	cur, err := f.syncQueue()
	if err != nil {
		return nil, err
	}
	return cur.Jobs(ctx)
}

// Pause pauses job id on the current queue.
func (f *Follow) Pause(ctx context.Context, id uint32) error {
	return f.currentQueue().Pause(ctx, id)
}

// Resume resumes job id on the current queue.
func (f *Follow) Resume(ctx context.Context, id uint32) error {
	return f.currentQueue().Resume(ctx, id)
}

// Delete removes job id from the current queue.
func (f *Follow) Delete(ctx context.Context, id uint32) error {
	return f.currentQueue().Delete(ctx, id)
}

// Close closes the currently attached queue.
func (f *Follow) Close() error {
	f.mu.Lock()
	cur := f.current
	f.current = Idle{}
	f.mu.Unlock()

	if cur != nil {
		return cur.Close()
	}
	return nil
}

func (f *Follow) currentQueue() Queue {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.current == nil {
		return Idle{}
	}
	return f.current
}

func (f *Follow) syncQueue() (Queue, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if !f.pinned && f.want != nil {
		if err := f.useLocked(f.want()); err != nil {
			return nil, err
		}
	}
	if f.current == nil {
		return Idle{}, nil
	}
	return f.current, nil
}

func (f *Follow) useLocked(name string) error {
	if name == "" || name == f.name {
		return nil
	}
	if !f.demo {
		next, err := f.open(name)
		if err != nil {
			return err
		}
		old := f.current
		f.current = next
		if old != nil {
			_ = old.Close()
		}
	}
	f.name = name
	log.Printf("watching queue %s", name)
	if f.onSwitch != nil {
		f.onSwitch(name)
	}
	return nil
}
