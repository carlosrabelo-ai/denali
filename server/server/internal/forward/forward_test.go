package forward

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/carlosrabelo/denali/server/server/internal/desk"
	"github.com/carlosrabelo/denali/server/server/internal/job"
	"github.com/carlosrabelo/denali/server/server/internal/printers"
	"github.com/carlosrabelo/denali/server/server/internal/settings"
	"github.com/carlosrabelo/denali/server/server/internal/spool"
)

type failingCatalog struct {
	err error
}

func (f failingCatalog) List(context.Context) ([]printers.Printer, error) {
	return nil, nil
}

func (f failingCatalog) EnsureShared(context.Context, string) error {
	return nil
}

func (f failingCatalog) Send(context.Context, job.Job, string) error {
	return f.err
}

type moveQueue struct {
	*spool.Memory
	moved []struct {
		id   uint32
		dest string
	}
	moveErr error
}

func (q *moveQueue) Move(ctx context.Context, id uint32, dest string) error {
	if q.moveErr != nil {
		return q.moveErr
	}
	q.moved = append(q.moved, struct {
		id   uint32
		dest string
	}{id: id, dest: dest})
	return q.Memory.Delete(ctx, id)
}

func openTestLive(t *testing.T, s settings.Settings) *settings.Live {
	t.Helper()
	live, err := settings.Open(filepath.Join(t.TempDir(), "denali-settings.json"))
	if err != nil {
		t.Fatalf("settings.Open() error = %v", err)
	}
	if err := live.Save(s); err != nil {
		t.Fatalf("live.Save() error = %v", err)
	}
	return live
}

func TestSendDeletesVirtualJob(t *testing.T) {
	ctx := context.Background()
	item := job.Job{ID: 101, User: "maria", Document: "oficio.pdf", TotalPages: 2, Status: job.StatusPaused}
	mem := spool.NewMemory(item)
	follow := spool.NewFollow("Denali", mem, true, nil, nil, nil)
	cat := printers.NewMemory(nil)
	live := openTestLive(t, settings.Settings{Virtual: "Denali", Real: "HP-Sala1"})
	board := desk.New("Denali")
	board.Sync([]job.Job{item})

	fwd := &Forwarder{
		Queue:   follow,
		Catalog: cat,
		Live:    live,
		Board:   board,
		Virtual: func() string { return "Denali" },
	}

	if err := fwd.Send(ctx, item); err != nil {
		t.Fatalf("Send() error = %v", err)
	}

	sent := cat.Sent()
	if len(sent) != 1 || sent[0].Dest != "HP-Sala1" || sent[0].Job.Printer != "Denali" {
		t.Fatalf("Catalog.Sent() = %+v, want job 101 printer Denali to HP-Sala1", sent)
	}

	remaining, err := mem.Jobs(ctx)
	if err != nil {
		t.Fatalf("mem.Jobs() error = %v", err)
	}
	if len(remaining) != 0 {
		t.Fatalf("remaining jobs = %+v, want empty", remaining)
	}

	entries, events := board.Snapshot()
	if len(entries) != 0 {
		t.Fatalf("board held entries = %+v, want empty", entries)
	}
	if len(events) != 1 || events[0].ID != 101 || events[0].Action != "forwarded" {
		t.Fatalf("board events = %+v, want forwarded event for 101", events)
	}
}

func TestSendKeepsJobWhenCatalogFails(t *testing.T) {
	ctx := context.Background()
	item := job.Job{ID: 202, Printer: "Denali", User: "joao", Document: "chamada.xlsx", Status: job.StatusPaused}
	mem := spool.NewMemory(item)
	live := openTestLive(t, settings.Settings{Virtual: "Denali", Real: "HP-Sala1"})
	board := desk.New("Denali")
	board.Sync([]job.Job{item})

	fwd := &Forwarder{
		Queue:   mem,
		Catalog: failingCatalog{err: errors.New("printer offline")},
		Live:    live,
		Board:   board,
	}

	if err := fwd.Send(ctx, item); err == nil {
		t.Fatalf("Send() expected error, got nil")
	}

	remaining, err := mem.Jobs(ctx)
	if err != nil {
		t.Fatalf("mem.Jobs() error = %v", err)
	}
	if len(remaining) != 1 || remaining[0].ID != 202 {
		t.Fatalf("remaining jobs = %+v, want job 202 kept", remaining)
	}

	entries, events := board.Snapshot()
	if len(entries) != 1 || len(events) != 0 {
		t.Fatalf("board state = (entries:%d events:%d), want (1, 0)", len(entries), len(events))
	}
}

func TestSendUsesQueueMoveFastPath(t *testing.T) {
	ctx := context.Background()
	item := job.Job{ID: 303, Printer: "Denali", User: "ana", Document: "prova.pdf", Status: job.StatusPaused}
	mq := &moveQueue{Memory: spool.NewMemory(item)}
	follow := spool.NewFollow("Denali", mq, false, nil, nil, nil)
	cat := printers.NewMemory(nil)
	live := openTestLive(t, settings.Settings{Virtual: "Denali", Real: "HP-Sala1"})
	board := desk.New("Denali")
	board.Sync([]job.Job{item})

	fwd := &Forwarder{
		Queue:   follow,
		Catalog: cat,
		Live:    live,
		Board:   board,
	}

	if err := fwd.Send(ctx, item); err != nil {
		t.Fatalf("Send() fast-path error = %v", err)
	}
	if len(mq.moved) != 1 || mq.moved[0].id != 303 || mq.moved[0].dest != "HP-Sala1" {
		t.Fatalf("mq.moved = %+v, want job 303 -> HP-Sala1", mq.moved)
	}
	if got := cat.Sent(); len(got) != 0 {
		t.Fatalf("Catalog.Send called unexpectedly on fast-path: %+v", got)
	}
	_, events := board.Snapshot()
	if len(events) != 1 || events[0].Action != "forwarded" {
		t.Fatalf("board events = %+v, want forwarded", events)
	}
}

func TestSendValidationErrors(t *testing.T) {
	ctx := context.Background()
	item := job.Job{ID: 404}

	var nilFwd *Forwarder
	if err := nilFwd.Send(ctx, item); err == nil || err.Error() != "forwarding unavailable" {
		t.Fatalf("nil Forwarder err = %v, want forwarding unavailable", err)
	}

	incomplete := &Forwarder{}
	if err := incomplete.Send(ctx, item); err == nil || err.Error() != "forwarding unavailable" {
		t.Fatalf("incomplete Forwarder err = %v, want forwarding unavailable", err)
	}

	noReal := &Forwarder{
		Queue:   spool.NewMemory(item),
		Catalog: printers.NewMemory(nil),
		Live:    openTestLive(t, settings.Settings{Virtual: "Denali", Real: ""}),
	}
	if err := noReal.Send(ctx, item); err == nil || err.Error() != "real printer is not configured" {
		t.Fatalf("empty Real err = %v, want real printer is not configured", err)
	}
}
