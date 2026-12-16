//go:build !windows

package printers

import (
	"context"
	"errors"
	"strings"

	"github.com/carlosrabelo/denali/server/server/internal/cups"
	"github.com/carlosrabelo/denali/server/server/internal/job"
)

// CUPS implements Catalog using the local CUPS command-line tools.
type CUPS struct {
	Runner cups.Runner
}

var (
	_ Catalog  = CUPS{}
	_ Capturer = CUPS{}
)

// System returns the host printer catalog implementation.
func System() Catalog {
	return CUPS{}
}

// List enumerates CUPS queues configured on this host.
func (c CUPS) List(ctx context.Context) ([]Printer, error) {
	items, err := cups.List(ctx, c.Runner)
	if err != nil {
		return nil, err
	}
	out := make([]Printer, len(items))
	for i, item := range items {
		out[i] = Printer{
			Name:   item.Name,
			Shared: item.Shared,
		}
	}
	return out, nil
}

// EnsureShared creates and shares the named CUPS virtual queue.
func (c CUPS) EnsureShared(ctx context.Context, name string) error {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return errors.New("set the virtual queue name")
	}
	return cups.Ensure(ctx, c.Runner, trimmed)
}

// Send moves item to dest using lpmove.
func (c CUPS) Send(ctx context.Context, item job.Job, dest string) error {
	trimmed := strings.TrimSpace(dest)
	if trimmed == "" {
		return errors.New("real printer is not configured")
	}
	return cups.Queue{Name: item.Printer, Runner: c.Runner}.Move(ctx, item.ID, trimmed)
}

// Capture returns nil because CUPS forwarding moves jobs directly with lpmove.
func (CUPS) Capture(context.Context, job.Job) ([]byte, error) {
	return nil, nil
}
