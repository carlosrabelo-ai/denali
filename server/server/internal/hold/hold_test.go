package hold

import (
	"testing"

	"github.com/carlosrabelo/denali/server/server/internal/job"
)

func TestClassify(t *testing.T) {
	tr := New()

	jobs := []job.Job{
		{ID: 1, Document: "new-active", Status: 0},
		{ID: 2, Document: "already-paused", Status: job.StatusPaused},
		{ID: 3, Document: "still-spooling", Status: job.StatusSpooling},
	}

	pause, report := tr.Classify(jobs)
	if len(pause) != 1 || pause[0].ID != 1 {
		t.Fatalf("pause = %+v, want [ID 1]", pause)
	}
	if len(report) != 1 || report[0].ID != 2 {
		t.Fatalf("report = %+v, want [ID 2]", report)
	}

	tr.Mark(1)
	tr.Mark(2)

	pause, report = tr.Classify(jobs)
	if len(pause) != 0 {
		t.Fatalf("second Classify pause = %+v, want empty", pause)
	}
	if len(report) != 0 {
		t.Fatalf("second Classify report = %+v, want empty", report)
	}
	if !tr.Known(1) || !tr.Known(2) || tr.Known(3) {
		t.Fatalf("unexpected Known state: 1=%v 2=%v 3=%v", tr.Known(1), tr.Known(2), tr.Known(3))
	}
}

func TestClassifyForgetsJobsThatLeaveTheQueue(t *testing.T) {
	tr := New()

	tr.Mark(42)
	if !tr.Known(42) {
		t.Fatalf("expected job 42 to be known after Mark")
	}

	pause, report := tr.Classify(nil)
	if len(pause) != 0 || len(report) != 0 {
		t.Fatalf("Classify(nil) = (%+v, %+v), want empty", pause, report)
	}
	if tr.Known(42) {
		t.Fatalf("expected absent job 42 to be forgotten")
	}

	pause, report = tr.Classify([]job.Job{{ID: 42, Document: "reused-id"}})
	if len(pause) != 1 || pause[0].ID != 42 || len(report) != 0 {
		t.Fatalf("Classify after reappearance = (%+v, %+v), want pause=[42]", pause, report)
	}
}
