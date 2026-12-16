package printers

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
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

func TestMemorySendWritesPDF(t *testing.T) {
	ctx := context.Background()
	outDir := t.TempDir()
	cat := NewMemory(nil)
	cat.SetOutputDir(outDir)

	jobs := []job.Job{
		{ID: 1042, Printer: "Denali", User: "maria", Machine: `\\LAB-01`, Document: "oficio.pdf", TotalPages: 2},
		{ID: 1043, Printer: "Denali", User: "joao", Machine: `\\SEC-14`, Document: "../dir/nota (1).docx", TotalPages: 6},
	}
	for _, item := range jobs {
		if err := cat.Send(ctx, item, "PDF-Virtual"); err != nil {
			t.Fatalf("Send(%d) error = %v", item.ID, err)
		}
	}

	entries, err := os.ReadDir(outDir)
	if err != nil {
		t.Fatalf("ReadDir() error = %v", err)
	}
	if len(entries) != 2 {
		t.Fatalf("PDF count = %d, want 2", len(entries))
	}

	p1 := filepath.Join(outDir, "1042-oficio.pdf")
	raw1, err := os.ReadFile(p1)
	if err != nil {
		t.Fatalf("ReadFile(%s) error = %v", p1, err)
	}
	text1 := string(raw1)
	for _, want := range []string{"%PDF-1.4", "xref", "%%EOF", "Job ID: 1042", "Destination: PDF-Virtual", "Document: oficio.pdf"} {
		if !strings.Contains(text1, want) {
			t.Fatalf("%s missing %q", p1, want)
		}
	}

	p2 := filepath.Join(outDir, "1043-nota__1_.docx.pdf")
	raw2, err := os.ReadFile(p2)
	if err != nil {
		t.Fatalf("ReadFile(%s) error = %v", p2, err)
	}
	if !strings.HasPrefix(string(raw2), "%PDF-1.4") {
		t.Fatalf("%s missing PDF header", p2)
	}
}
