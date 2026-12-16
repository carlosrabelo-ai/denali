package spool

import (
	"context"
	"log"
	"sync"

	"github.com/carlosrabelo/denali/server/server/internal/job"
)

// Follow wraps a Queue and switches underlying queues safely between poll passes.
type Follow struct {
	passMu   sync.RWMutex
	mu       sync.Mutex
	name     string
	current  Queue
	demo     bool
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

// Pin holds a shared lock during a poll pass so concurrent Use calls wait until
// the returned function is invoked.
func (f *Follow) Pin() func() {
	f.passMu.RLock()
	return f.passMu.RUnlock
}

// Use waits for any active poll pass and switches to name.
func (f *Follow) Use(name string) error {
	f.passMu.Lock()
	defer f.passMu.Unlock()

	return f.use(name)
}

// Name returns the current queue name.
func (f *Follow) Name() string {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.name
}

// Jobs refreshes the active queue if needed and returns its current jobs.
func (f *Follow) Jobs(ctx context.Context) ([]job.Job, error) {
	if f.want != nil {
		if err := f.use(f.want()); err != nil {
			return nil, err
		}
	}
	return f.currentQueue().Jobs(ctx)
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

// Move moves job id to dest when supported by the current queue.
func (f *Follow) Move(ctx context.Context, id uint32, dest string) error {
	type mover interface {
		Move(context.Context, uint32, string) error
	}
	if m, ok := f.currentQueue().(mover); ok {
		return m.Move(ctx, id, dest)
	}
	return ErrMoveUnsupported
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

func (f *Follow) use(name string) error {
	f.mu.Lock()
	if name == "" || name == f.name {
		f.mu.Unlock()
		return nil
	}
	if !f.demo {
		next, err := f.open(name)
		if err != nil {
			f.mu.Unlock()
			return err
		}
		old := f.current
		f.current = next
		if old != nil {
			_ = old.Close()
		}
	}
	f.name = name
	onSwitch := f.onSwitch
	f.mu.Unlock()

	log.Printf("watching queue %s", name)
	if onSwitch != nil {
		onSwitch(name)
	}
	return nil
}
