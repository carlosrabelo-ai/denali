package desk

import (
	"testing"
	"time"

	"github.com/carlosrabelo/denali/server/server/internal/job"
)

func TestRenameDropsHeldJobs(t *testing.T) {
	b := New("OldQueue")
	b.Sync([]job.Job{
		{ID: 1, User: "maria", Document: "doc1.pdf"},
		{ID: 2, User: "joao", Document: "doc2.pdf"},
	})

	entries, _ := b.Snapshot()
	if len(entries) != 2 {
		t.Fatalf("held len before Rename = %d, want 2", len(entries))
	}

	b.Rename("NewQueue")
	if got := b.Printer(); got != "NewQueue" {
		t.Fatalf("Printer() = %q, want %q", got, "NewQueue")
	}

	entries, _ = b.Snapshot()
	if len(entries) != 0 {
		t.Fatalf("held len after Rename = %d, want 0", len(entries))
	}
}

func TestSyncAndFinish(t *testing.T) {
	b := New("Denali")
	j1 := job.Job{ID: 10, User: "maria", Document: "oficio.pdf"}
	j2 := job.Job{ID: 20, User: "joao", Document: "chamada.xlsx"}
	j3 := job.Job{ID: 30, User: "ana", Document: "prova.docx"}

	b.Sync([]job.Job{j1, j2, j3})
	b.SetNotes(map[uint32]string{20: "quota"})

	entry, ok := b.Find(20)
	if !ok || entry.Note != "quota" {
		t.Fatalf("Find(20) = (%+v, %v), want Note=%q", entry, ok, "quota")
	}

	b.Finish(10, "cancelled")
	b.Note(j3, "forwarded")

	// Jobs 10 and 30 remain absent while still present in the spooler snapshot.
	b.Sync([]job.Job{j1, j2, j3})
	entries, events := b.Snapshot()
	if len(entries) != 1 || entries[0].Job.ID != 20 || entries[0].Note != "quota" {
		t.Fatalf("entries while hidden = %+v, want [ID 20 Note quota]", entries)
	}
	if len(events) != 2 {
		t.Fatalf("events len = %d, want 2", len(events))
	}
	if events[0].ID != 30 || events[0].Action != "forwarded" || events[0].User != "ana" {
		t.Fatalf("newest event = %+v, want ID 30 forwarded ana", events[0])
	}
	if events[1].ID != 10 || events[1].Action != "cancelled" || events[1].Document != "oficio.pdf" {
		t.Fatalf("second event = %+v, want ID 10 cancelled oficio.pdf", events[1])
	}

	// Once job 10 leaves the spooler, a future job reusing ID 10 appears fresh.
	b.Sync([]job.Job{j2})
	b.Sync([]job.Job{j1, j2})
	entries, _ = b.Snapshot()
	if len(entries) != 2 {
		t.Fatalf("entries after ID 10 left and returned = %+v, want 2 entries", entries)
	}
}

func TestSyncKeepsHeldAt(t *testing.T) {
	base := time.Date(2026, time.April, 1, 9, 0, 0, 0, time.UTC)
	now := base

	b := New("Denali")
	b.now = func() time.Time { return now }

	b.Sync([]job.Job{
		{ID: 5, Document: "first"},
		{ID: 2, Document: "tie"},
	})

	now = base.Add(10 * time.Second)
	b.Sync([]job.Job{
		{ID: 5, Document: "first"},
		{ID: 2, Document: "tie"},
		{ID: 1, Document: "newer"},
	})

	entries, _ := b.Snapshot()
	if len(entries) != 3 {
		t.Fatalf("entries len = %d, want 3", len(entries))
	}
	// Jobs 2 and 5 share HeldAt=base (sorted ascending by ID), followed by job 1 at +10s.
	if entries[0].Job.ID != 2 || !entries[0].HeldAt.Equal(base) {
		t.Fatalf("entries[0] = %+v, want ID 2 HeldAt %v", entries[0], base)
	}
	if entries[1].Job.ID != 5 || !entries[1].HeldAt.Equal(base) {
		t.Fatalf("entries[1] = %+v, want ID 5 HeldAt %v", entries[1], base)
	}
	if entries[2].Job.ID != 1 || !entries[2].HeldAt.Equal(base.Add(10*time.Second)) {
		t.Fatalf("entries[2] = %+v, want ID 1 HeldAt +10s", entries[2])
	}
}

func TestFinishCapsHistory(t *testing.T) {
	b := New("Denali")
	for id := uint32(1); id <= 25; id++ {
		b.Finish(id, "released")
	}

	_, events := b.Snapshot()
	if len(events) != maxEvents {
		t.Fatalf("events len = %d, want %d", len(events), maxEvents)
	}
	if events[0].ID != 25 || events[len(events)-1].ID != 6 {
		t.Fatalf("event IDs = first %d / last %d, want 25 / 6", events[0].ID, events[len(events)-1].ID)
	}
}
