package spool

import (
	"context"
	"fmt"
	"sync"

	"github.com/carlosrabelo/denali/server/server/internal/job"
)

// Memory is an in-memory Queue implementation useful for tests and demo mode.
type Memory struct {
	mu   sync.RWMutex
	jobs []job.Job
}

var _ Queue = (*Memory)(nil)

// NewMemory creates a Memory queue seeded with the provided jobs.
func NewMemory(jobs ...job.Job) *Memory {
	copied := make([]job.Job, len(jobs))
	copy(copied, jobs)
	return &Memory{jobs: copied}
}

// Demo returns an in-memory queue populated with sample jobs for demo mode.
func Demo(printer string) *Memory {
	if printer == "" {
		printer = "Demo Printer"
	}
	return NewMemory(
		job.Job{
			ID:           101,
			Printer:      printer,
			User:         "alice",
			Machine:      "workstation-01",
			Document:     "quarterly-report.pdf",
			TotalPages:   12,
			PagesPrinted: 0,
			Status:       job.StatusPaused,
		},
		job.Job{
			ID:           102,
			Printer:      printer,
			User:         "bob",
			Machine:      "laptop-04",
			Document:     "invoice-2026.pdf",
			TotalPages:   3,
			PagesPrinted: 1,
			Status:       job.StatusSpooling,
		},
	)
}

// Jobs returns a snapshot of all jobs currently in memory.
func (m *Memory) Jobs(ctx context.Context) ([]job.Job, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	m.mu.RLock()
	defer m.mu.RUnlock()

	out := make([]job.Job, len(m.jobs))
	copy(out, m.jobs)
	return out, nil
}

// Pause marks the matching job as paused.
func (m *Memory) Pause(ctx context.Context, id uint32) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	idx := m.indexByIDLocked(id)
	if idx < 0 {
		return fmt.Errorf("job %d was not found", id)
	}
	m.jobs[idx].Status |= job.StatusPaused
	return nil
}

// Resume clears the paused flag on the matching job.
func (m *Memory) Resume(ctx context.Context, id uint32) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	idx := m.indexByIDLocked(id)
	if idx < 0 {
		return fmt.Errorf("job %d was not found", id)
	}
	m.jobs[idx].Status &^= job.StatusPaused
	return nil
}

// Delete removes the matching job from memory.
func (m *Memory) Delete(ctx context.Context, id uint32) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	idx := m.indexByIDLocked(id)
	if idx < 0 {
		return fmt.Errorf("job %d was not found", id)
	}
	m.jobs = append(m.jobs[:idx], m.jobs[idx+1:]...)
	return nil
}

// Close releases queue resources.
func (m *Memory) Close() error {
	return nil
}

func (m *Memory) indexByIDLocked(id uint32) int {
	for i := range m.jobs {
		if m.jobs[i].ID == id {
			return i
		}
	}
	return -1
}
