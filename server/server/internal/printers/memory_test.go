package printers

import (
	"bytes"
	"context"
	"testing"

	"github.com/carlosrabelo/denali/server/server/internal/job"
)

func TestEnsureShared(t *testing.T) {
	ctx := context.Background()
	cat := NewMemory([]Printer{
		{Name: "LocalQueue", Shared: false},
	})

	if err := cat.EnsureShared(ctx, "   "); err == nil {
		t.Fatalf("EnsureShared blank name expected error, got nil")
	}

	if err := cat.EnsureShared(ctx, "localqueue"); err != nil {
		t.Fatalf("EnsureShared existing error = %v", err)
	}
	if err := cat.EnsureShared(ctx, "Denali"); err != nil {
		t.Fatalf("EnsureShared new error = %v", err)
	}

	got, err := cat.List(ctx)
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("List() len = %d, want 2 (%+v)", len(got), got)
	}
	if !got[0].Shared || got[0].Name != "LocalQueue" {
		t.Fatalf("existing printer = %+v, want LocalQueue Shared=true", got[0])
	}
	if !got[1].Shared || got[1].Name != "Denali" {
		t.Fatalf("added printer = %+v, want Denali Shared=true", got[1])
	}
}

func TestMemorySendAndCapture(t *testing.T) {
	ctx := context.Background()
	cat := NewMemory(nil)
	item := job.Job{ID: 77, Printer: "Denali", User: "maria", Document: "oficio.pdf"}

	if err := cat.Send(ctx, item, " "); err == nil {
		t.Fatalf("Send empty dest expected error, got nil")
	}
	if err := cat.Send(ctx, item, "HP-Sala1"); err != nil {
		t.Fatalf("Send() error = %v", err)
	}

	sent := cat.Sent()
	if len(sent) != 1 || sent[0].Job.ID != 77 || sent[0].Dest != "HP-Sala1" {
		t.Fatalf("Sent() = %+v, want job 77 to HP-Sala1", sent)
	}

	raw, err := cat.Capture(ctx, item)
	if err != nil {
		t.Fatalf("Capture() error = %v", err)
	}
	if !bytes.Equal(raw, []byte("demo")) {
		t.Fatalf("Capture() = %q, want %q", raw, "demo")
	}
}
