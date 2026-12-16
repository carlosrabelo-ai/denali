// Package notify reports print jobs held in the virtual queue.
package notify

import (
	"context"
	"log"

	"github.com/carlosrabelo/denali/server/server/internal/job"
)

// Notifier receives an event when a held job is observed for the first time.
type Notifier interface {
	Held(ctx context.Context, item job.Job) error
}

// Log writes held job summaries via standard logging.
type Log struct {
	Logger *log.Logger
}

var _ Notifier = Log{}

// Held logs a formatted held-job entry.
func (l Log) Held(_ context.Context, item job.Job) error {
	printf := log.Printf
	if l.Logger != nil {
		printf = l.Logger.Printf
	}
	printf(
		"[HELD] JobID: %d | User: %s | Host: %s | Doc: %s | Pages: %d | Spooling: %t",
		item.ID,
		item.User,
		item.Machine,
		item.Document,
		item.TotalPages,
		item.Spooling(),
	)
	return nil
}
