// Package printers defines printer catalog interfaces and OS backends.
package printers

import (
	"context"

	"github.com/carlosrabelo/denali/server/server/internal/job"
)

// Printer describes one printer queue installed on the host.
type Printer struct {
	Name   string
	Shared bool
	Driver string
}

// Catalog lists system printers, ensures virtual shared queues, and forwards
// jobs to physical destination printers.
type Catalog interface {
	List(ctx context.Context) ([]Printer, error)
	EnsureShared(ctx context.Context, name string) error
	Send(ctx context.Context, item job.Job, dest string) error
}

// Capturer optionally reads raw spool bytes for archiving.
type Capturer interface {
	Capture(ctx context.Context, item job.Job) ([]byte, error)
}
