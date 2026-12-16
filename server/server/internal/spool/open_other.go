//go:build !windows

package spool

import (
	"context"
	"errors"

	"github.com/carlosrabelo/denali/server/server/internal/cups"
	"github.com/carlosrabelo/denali/server/server/internal/job"
)

type cupsQueue struct {
	inner cups.Queue
}

var _ Queue = cupsQueue{}

// Open validates local CUPS availability and opens the named CUPS queue.
func Open(name string) (Queue, error) {
	if err := cups.Look(); err != nil {
		return nil, err
	}
	if name == "" {
		return nil, errors.New("queue name is required")
	}
	return cupsQueue{inner: cups.Queue{Name: name}}, nil
}

func (q cupsQueue) Jobs(ctx context.Context) ([]job.Job, error) {
	return q.inner.Jobs(ctx)
}

func (q cupsQueue) Pause(ctx context.Context, id uint32) error {
	return q.inner.Hold(ctx, id)
}

func (q cupsQueue) Resume(context.Context, uint32) error {
	return nil
}

func (q cupsQueue) Delete(ctx context.Context, id uint32) error {
	return q.inner.Remove(ctx, id)
}

// Move transfers job id to another CUPS destination queue.
func (q cupsQueue) Move(ctx context.Context, id uint32, dest string) error {
	return q.inner.Move(ctx, id, dest)
}

func (q cupsQueue) Close() error {
	return nil
}
