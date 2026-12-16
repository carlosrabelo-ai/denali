package spool

import (
	"context"

	"github.com/carlosrabelo/denali/server/server/internal/job"
)

// Idle is a no-op Queue used when no active printer queue is attached.
type Idle struct{}

var _ Queue = Idle{}

// Jobs returns an empty job list.
func (Idle) Jobs(context.Context) ([]job.Job, error) {
	return nil, nil
}

// Pause is a no-op.
func (Idle) Pause(context.Context, uint32) error {
	return nil
}

// Resume is a no-op.
func (Idle) Resume(context.Context, uint32) error {
	return nil
}

// Delete is a no-op.
func (Idle) Delete(context.Context, uint32) error {
	return nil
}

// Close is a no-op.
func (Idle) Close() error {
	return nil
}
