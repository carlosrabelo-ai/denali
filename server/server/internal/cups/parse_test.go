package cups

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/carlosrabelo/denali/server/server/internal/job"
)

func TestParseJobs(t *testing.T) {
	sample := `Denali-1042 maria 12288 Mon 16 Dec 2026 10:00:00 AM
	job-name = "oficio.pdf"
	job-originating-user-name = maria
	job-originating-host-name = lab-01
	job-media-sheets = 2
	job-state = 4
Denali-1044 direcao 4096 Mon 16 Dec 2026 10:01:00 AM
	job-name = comunicado.docx
	job-originating-user-name = direcao
	job-originating-host-name = dir-02
	job-impressions = 3
	job-state = processing
`
	got := ParseJobs("Denali", sample)
	if len(got) != 2 {
		t.Fatalf("len(ParseJobs) = %d, want 2", len(got))
	}
	if got[0].ID != 1042 || got[0].Printer != "Denali" || got[0].User != "maria" ||
		got[0].Machine != "lab-01" || got[0].Document != "oficio.pdf" ||
		got[0].TotalPages != 2 || !got[0].Paused() || got[0].Spooling() {
		t.Fatalf("unexpected first job: %+v", got[0])
	}
	if got[1].ID != 1044 || got[1].TotalPages != 3 || !got[1].Spooling() || got[1].Paused() {
		t.Fatalf("unexpected second job: %+v", got[1])
	}

	numericSpooling := ParseJobs("Denali", "Denali-7 x\n\tjob-state=5\n")
	if len(numericSpooling) != 1 || !numericSpooling[0].Spooling() {
		t.Fatalf("job-state=5 should mark Spooling: %+v", numericSpooling)
	}
	if got[0].Status != job.StatusPaused {
		t.Fatalf("first job status = %v, want StatusPaused", got[0].Status)
	}
}

type recordedCall struct {
	name string
	args []string
}

type mockRunner struct {
	calls []recordedCall
	reply func(name string, args ...string) ([]byte, error)
}

func (m *mockRunner) Output(_ context.Context, name string, args ...string) ([]byte, error) {
	m.calls = append(m.calls, recordedCall{name: name, args: append([]string(nil), args...)})
	if m.reply != nil {
		return m.reply(name, args...)
	}
	return nil, nil
}

func TestQueueCommandsAndEmptyJobs(t *testing.T) {
	ctx := context.Background()
	runner := &mockRunner{
		reply: func(name string, args ...string) ([]byte, error) {
			if name == "lpstat" {
				return []byte("lpstat: No entries"), errors.New("exit status 1")
			}
			return nil, nil
		},
	}
	q := Queue{Name: "Denali", Runner: runner}

	jobs, err := q.Jobs(ctx)
	if err != nil {
		t.Fatalf("Jobs empty error: %v", err)
	}
	if len(jobs) != 0 {
		t.Fatalf("expected 0 jobs, got %d", len(jobs))
	}
	if err := q.Hold(ctx, 42); err != nil {
		t.Fatalf("Hold error: %v", err)
	}
	if err := q.Remove(ctx, 42); err != nil {
		t.Fatalf("Remove error: %v", err)
	}
	if err := q.Move(ctx, 42, "HP-Sala1"); err != nil {
		t.Fatalf("Move error: %v", err)
	}

	want := []recordedCall{
		{name: "lpstat", args: []string{"-l", "-W", "not-completed", "-o", "Denali"}},
		{name: "lp", args: []string{"-i", "42", "-H", "hold"}},
		{name: "cancel", args: []string{"42"}},
		{name: "lpmove", args: []string{"42", "HP-Sala1"}},
	}
	if !reflect.DeepEqual(runner.calls, want) {
		t.Fatalf("calls = %+v, want %+v", runner.calls, want)
	}
}

func TestListAndEnsure(t *testing.T) {
	ctx := context.Background()
	runner := &mockRunner{
		reply: func(name string, args ...string) ([]byte, error) {
			if name == "lpstat" {
				return []byte("printer Denali disabled since ...\nprinter HP-Sala1 is idle.\n"), nil
			}
			return nil, nil
		},
	}
	listed, err := List(ctx, runner)
	if err != nil {
		t.Fatalf("List error: %v", err)
	}
	wantList := []Printer{{Name: "Denali", Shared: true}, {Name: "HP-Sala1", Shared: true}}
	if !reflect.DeepEqual(listed, wantList) {
		t.Fatalf("List = %+v, want %+v", listed, wantList)
	}

	runner.calls = nil
	if err := Ensure(ctx, runner, "Denali"); err != nil {
		t.Fatalf("Ensure error: %v", err)
	}
	wantEnsure := []recordedCall{
		{name: "lpadmin", args: []string{"-p", "Denali", "-E", "-v", "file:///dev/null", "-o", "printer-is-shared=true"}},
		{name: "cupsdisable", args: []string{"Denali"}},
	}
	if !reflect.DeepEqual(runner.calls, wantEnsure) {
		t.Fatalf("Ensure calls = %+v, want %+v", runner.calls, wantEnsure)
	}
}
