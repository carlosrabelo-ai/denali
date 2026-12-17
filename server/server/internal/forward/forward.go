// Package forward moves or copies held print jobs to the configured physical printer.
package forward

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/carlosrabelo/denali/server/server/internal/desk"
	"github.com/carlosrabelo/denali/server/server/internal/job"
	"github.com/carlosrabelo/denali/server/server/internal/printers"
	"github.com/carlosrabelo/denali/server/server/internal/record"
	"github.com/carlosrabelo/denali/server/server/internal/settings"
	"github.com/carlosrabelo/denali/server/server/internal/spool"
)

type mover interface {
	Move(ctx context.Context, id uint32, dest string) error
}

// Forwarder routes released or auto-approved jobs to the configured physical printer.
type Forwarder struct {
	Queue    spool.Queue
	Catalog  printers.Catalog
	Live     *settings.Live
	Board    *desk.Board
	Virtual  func() string
	Prints   *record.Prints
	FilesDir string
	Record   func() bool
	Keep     func() bool
	KeepDays func() int
	Now      func() time.Time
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

	var captured []byte
	if f.shouldKeep(cur) && strings.TrimSpace(f.FilesDir) != "" {
		if capturer, ok := f.Catalog.(printers.Capturer); ok {
			data, capErr := capturer.Capture(ctx, item)
			if capErr != nil {
				log.Printf("capture spool job %d: %v", item.ID, capErr)
			} else {
				captured = data
			}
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

	at := f.now()
	fileName := f.keepFile(item, captured, at, cur)
	f.record(item, dest, fileName, at, cur)

	if f.Board != nil {
		f.Board.Note(item, "forwarded")
	}
	return nil
}

func (f *Forwarder) now() time.Time {
	if f.Now != nil {
		return f.Now().UTC()
	}
	return time.Now().UTC()
}

func (f *Forwarder) shouldRecord(cur settings.Settings) bool {
	if f.Record != nil {
		return f.Record()
	}
	return cur.RecordPrints
}

func (f *Forwarder) shouldKeep(cur settings.Settings) bool {
	if f.Keep != nil {
		return f.Keep()
	}
	return cur.KeepFiles
}

func (f *Forwarder) keepDays(cur settings.Settings) int {
	if f.KeepDays != nil {
		return f.KeepDays()
	}
	return cur.KeepDays
}

func (f *Forwarder) keepFile(item job.Job, data []byte, at time.Time, cur settings.Settings) string {
	if !f.shouldKeep(cur) || strings.TrimSpace(f.FilesDir) == "" {
		return ""
	}
	if err := record.Sweep(f.FilesDir, f.keepDays(cur), at); err != nil {
		log.Printf("sweep archive: %v", err)
	}
	if len(data) == 0 {
		return ""
	}
	name := fmt.Sprintf("%d-%d.bin", item.ID, at.Unix())
	if err := record.SaveFile(f.FilesDir, name, data); err != nil {
		log.Printf("save archive %s: %v", name, err)
		return ""
	}
	return name
}

func (f *Forwarder) record(item job.Job, dest, fileName string, at time.Time, cur settings.Settings) {
	if f.Prints == nil || !f.shouldRecord(cur) {
		return
	}
	entry := record.Print{
		At:       at,
		User:     item.User,
		Machine:  item.Machine,
		Document: item.Document,
		Pages:    item.TotalPages,
		Printer:  dest,
		File:     fileName,
	}
	if err := f.Prints.Add(entry); err != nil {
		log.Printf("record print job %d: %v", item.ID, err)
	}
}
