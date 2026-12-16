// Package forward moves or copies held print jobs to the configured physical printer.
package forward

import (
	"context"
	"errors"
	"strings"

	"github.com/carlosrabelo/denali/server/server/internal/desk"
	"github.com/carlosrabelo/denali/server/server/internal/job"
	"github.com/carlosrabelo/denali/server/server/internal/printers"
	"github.com/carlosrabelo/denali/server/server/internal/settings"
	"github.com/carlosrabelo/denali/server/server/internal/spool"
)

type mover interface {
	Move(ctx context.Context, id uint32, dest string) error
}

// Forwarder routes released or auto-approved jobs to the configured physical printer.
type Forwarder struct {
	Queue   spool.Queue
	Catalog printers.Catalog
	Live    *settings.Live
	Board   *desk.Board
	Virtual func() string
}

// Send delivers item to the active physical printer, removes it from the virtual
// queue when required, and records the action on Board.
func (f *Forwarder) Send(ctx context.Context, item job.Job) error {
	if f == nil || f.Live == nil || f.Catalog == nil || f.Queue == nil {
		return errors.New("forwarding unavailable")
	}

	cur := f.Live.Get()
	dest := strings.TrimSpace(cur.Real)
	if dest == "" {
		return errors.New("real printer is not configured")
	}

	if strings.TrimSpace(item.Printer) == "" {
		if f.Virtual != nil {
			item.Printer = strings.TrimSpace(f.Virtual())
		}
		if item.Printer == "" {
			item.Printer = strings.TrimSpace(cur.Virtual)
		}
	}

	moved := false
	if m, ok := f.Queue.(mover); ok {
		err := m.Move(ctx, item.ID, dest)
		if err == nil {
			moved = true
		} else if !errors.Is(err, spool.ErrMoveUnsupported) {
			return err
		}
	}

	if !moved {
		if err := f.Catalog.Send(ctx, item, dest); err != nil {
			return err
		}
		if err := f.Queue.Delete(ctx, item.ID); err != nil {
			return err
		}
	}

	if f.Board != nil {
		f.Board.Note(item, "forwarded")
	}
	return nil
}
