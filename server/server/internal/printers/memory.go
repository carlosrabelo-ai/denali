package printers

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/carlosrabelo/denali/server/server/internal/job"
)

// SentJob records a job forwarded through Memory.
type SentJob struct {
	Job  job.Job
	Dest string
}

// Memory is a thread-safe in-memory Catalog implementation for tests and demo mode.
type Memory struct {
	mu       sync.RWMutex
	printers []Printer
	sent     []SentJob
	outDir   string
}

var (
	_ Catalog  = (*Memory)(nil)
	_ Capturer = (*Memory)(nil)
)

// NewMemory creates a Memory catalog initialized with a copy of items.
func NewMemory(items []Printer) *Memory {
	copied := make([]Printer, len(items))
	copy(copied, items)
	return &Memory{printers: copied}
}

// SetOutputDir configures a directory where Send writes one PDF file per released job.
func (m *Memory) SetOutputDir(dir string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.outDir = strings.TrimSpace(dir)
}

// List returns a snapshot of the configured printers.
func (m *Memory) List(ctx context.Context) ([]Printer, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	m.mu.RLock()
	defer m.mu.RUnlock()

	out := make([]Printer, len(m.printers))
	copy(out, m.printers)
	return out, nil
}

// EnsureShared marks name as shared or appends it if missing.
func (m *Memory) EnsureShared(ctx context.Context, name string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return errors.New("set the virtual queue name")
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	for i := range m.printers {
		if strings.EqualFold(m.printers[i].Name, trimmed) {
			m.printers[i].Shared = true
			return nil
		}
	}
	m.printers = append(m.printers, Printer{Name: trimmed, Shared: true})
	return nil
}

// Send records item as sent to dest.
func (m *Memory) Send(ctx context.Context, item job.Job, dest string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	trimmed := strings.TrimSpace(dest)
	if trimmed == "" {
		return errors.New("real printer is not configured")
	}

	m.mu.RLock()
	outDir := m.outDir
	m.mu.RUnlock()

	if outDir != "" {
		if _, err := writeDemoPDF(outDir, item, trimmed, time.Now()); err != nil {
			return err
		}
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	m.sent = append(m.sent, SentJob{Job: item, Dest: trimmed})
	return nil
}

// Capture returns synthetic spool bytes in memory/demo mode.
func (m *Memory) Capture(ctx context.Context, _ job.Job) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return []byte("demo"), nil
}

// Sent returns a copy of all forwarded job records.
func (m *Memory) Sent() []SentJob {
	m.mu.RLock()
	defer m.mu.RUnlock()

	out := make([]SentJob, len(m.sent))
	copy(out, m.sent)
	return out
}
