package spool

import (
	"context"
	"errors"

	"github.com/carlosrabelo/denali/server/server/internal/job"
)

// ErrMoveUnsupported indicates the underlying queue cannot move jobs directly.
var ErrMoveUnsupported = errors.New("queue does not support move")

// Queue abstracts operations on a backing print queue.
type Queue interface {
	Jobs(ctx context.Context) ([]job.Job, error)
	Pause(ctx context.Context, id uint32) error
	Resume(ctx context.Context, id uint32) error
	Delete(ctx context.Context, id uint32) error
	Close() error
}
