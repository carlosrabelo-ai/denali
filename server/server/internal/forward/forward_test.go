package forward

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/carlosrabelo/denali/server/server/internal/desk"
	"github.com/carlosrabelo/denali/server/server/internal/job"
	"github.com/carlosrabelo/denali/server/server/internal/printers"
	"github.com/carlosrabelo/denali/server/server/internal/record"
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

func TestSendRecordsPrintAndArchivesSpool(t *testing.T) {
	ctx := context.Background()
	tmpDir := t.TempDir()
	printsPath := filepath.Join(tmpDir, "denali-prints.jsonl")
	filesDir := filepath.Join(tmpDir, "denali-archives")

	now := time.Date(2026, 4, 20, 15, 0, 0, 0, time.UTC)
	if err := record.SaveFile(filesDir, "old.bin", []byte("expired")); err != nil {
		t.Fatalf("SaveFile old.bin: %v", err)
	}
	oldTime := now.AddDate(0, 0, -10)
	if err := os.Chtimes(filepath.Join(filesDir, "old.bin"), oldTime, oldTime); err != nil {
		t.Fatalf("Chtimes old.bin: %v", err)
	}

	prints, err := record.OpenPrints(printsPath)
	if err != nil {
		t.Fatalf("OpenPrints: %v", err)
	}

	item := job.Job{
		ID:         1042,
		Printer:    "Denali",
		User:       "maria",
		Machine:    "LAB-01",
		Document:   "oficio.pdf",
		TotalPages: 3,
		Status:     job.StatusPaused,
	}
	mem := spool.NewMemory(item)
	cat := printers.NewMemory(nil)
	live := openTestLive(t, settings.Settings{Virtual: "Denali", Real: "HP-Sala1"})
	board := desk.New("Denali")
	board.Sync([]job.Job{item})

	fwd := &Forwarder{
		Queue:    mem,
		Catalog:  cat,
		Live:     live,
		Board:    board,
		Prints:   prints,
		FilesDir: filesDir,
		Record:   func() bool { return true },
		Keep:     func() bool { return true },
		KeepDays: func() int { return 7 },
		Now:      func() time.Time { return now },
	}

	if err := fwd.Send(ctx, item); err != nil {
		t.Fatalf("Send() error = %v", err)
	}

	if _, err := os.Stat(filepath.Join(filesDir, "old.bin")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected old.bin swept, stat err = %v", err)
	}

	wantFile := fmt.Sprintf("%d-%d.bin", item.ID, now.Unix())
	f, err := record.OpenFile(filesDir, wantFile)
	if err != nil {
		t.Fatalf("record.OpenFile(%s): %v", wantFile, err)
	}
	raw, readErr := io.ReadAll(f)
	_ = f.Close()
	if readErr != nil || string(raw) != "demo" {
		t.Fatalf("archived content = (%q, %v), want %q", string(raw), readErr, "demo")
	}

	entries := prints.List("", time.Time{}, time.Time{})
	if len(entries) != 1 {
		t.Fatalf("recorded entries = %d, want 1", len(entries))
	}
	got := entries[0]
	if !got.At.Equal(now) || got.User != "maria" || got.Machine != "LAB-01" ||
		got.Document != "oficio.pdf" || got.Pages != 3 || got.Printer != "HP-Sala1" || got.File != wantFile {
		t.Fatalf("recorded Print = %+v, unexpected fields", got)
	}
}

func TestSendSkipsRecordAndArchiveWhenDisabledOrFailed(t *testing.T) {
	ctx := context.Background()
	tmpDir := t.TempDir()
	printsPath := filepath.Join(tmpDir, "denali-prints.jsonl")
	filesDir := filepath.Join(tmpDir, "denali-archives")

	prints, err := record.OpenPrints(printsPath)
	if err != nil {
		t.Fatalf("OpenPrints: %v", err)
	}

	item1 := job.Job{ID: 501, Printer: "Denali", User: "maria", Document: "skip.pdf", TotalPages: 1, Status: job.StatusPaused}
	live := openTestLive(t, settings.Settings{Virtual: "Denali", Real: "HP-Sala1"})

	disabledFwd := &Forwarder{
		Queue:    spool.NewMemory(item1),
		Catalog:  printers.NewMemory(nil),
		Live:     live,
		Prints:   prints,
		FilesDir: filesDir,
		Record:   func() bool { return false },
		Keep:     func() bool { return false },
	}
	if err := disabledFwd.Send(ctx, item1); err != nil {
		t.Fatalf("disabled Send() error = %v", err)
	}
	if entries := prints.List("", time.Time{}, time.Time{}); len(entries) != 0 {
		t.Fatalf("expected 0 recorded entries when disabled, got %d", len(entries))
	}
	if _, err := os.Stat(filesDir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected no archive dir created when Keep=false, stat err = %v", err)
	}

	item2 := job.Job{ID: 502, Printer: "Denali", User: "maria", Document: "fail.pdf", TotalPages: 2, Status: job.StatusPaused}
	failingFwd := &Forwarder{
		Queue:    spool.NewMemory(item2),
		Catalog:  failingCatalog{err: errors.New("printer offline")},
		Live:     live,
		Prints:   prints,
		FilesDir: filesDir,
		Record:   func() bool { return true },
		Keep:     func() bool { return true },
	}
	if err := failingFwd.Send(ctx, item2); err == nil {
		t.Fatal("expected Send() error when Catalog.Send fails")
	}
	if entries := prints.List("", time.Time{}, time.Time{}); len(entries) != 0 {
		t.Fatalf("expected 0 recorded entries when Send fails, got %d", len(entries))
	}
	if _, err := os.Stat(filesDir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected no archive files created when Send fails, stat err = %v", err)
	}
}
