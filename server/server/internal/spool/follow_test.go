package spool

import (
	"context"
	"testing"
	"time"

	"github.com/carlosrabelo/denali/server/server/internal/job"
)

type trackedQueue struct {
	*Memory
	closed bool
}

func (q *trackedQueue) Close() error {
	q.closed = true
	return q.Memory.Close()
}

func TestFollowSwitchesQueue(t *testing.T) {
	q1 := &trackedQueue{Memory: NewMemory(job.Job{ID: 1, Printer: "q1", Document: "doc1"})}
	q2 := &trackedQueue{Memory: NewMemory(job.Job{ID: 2, Printer: "q2", Document: "doc2"})}

	desired := "q1"
	var opened []string
	var switched []string

	f := NewFollow(
		"q1",
		q1,
		false,
		func() string { return desired },
		func(name string) (Queue, error) {
			opened = append(opened, name)
			return q2, nil
		},
		func(name string) {
			switched = append(switched, name)
		},
	)

	ctx := context.Background()

	jobs, err := f.Jobs(ctx)
	if err != nil {
		t.Fatalf("Jobs() initial error = %v", err)
	}
	if len(jobs) != 1 || jobs[0].ID != 1 {
		t.Fatalf("initial Jobs() = %+v, want job ID 1", jobs)
	}
	if len(opened) != 0 {
		t.Fatalf("unexpected open calls before switch: %v", opened)
	}

	desired = "q2"
	jobs, err = f.Jobs(ctx)
	if err != nil {
		t.Fatalf("Jobs() after switch error = %v", err)
	}
	if !q1.closed {
		t.Fatalf("expected initial queue q1 to be closed on switch")
	}
	if len(opened) != 1 || opened[0] != "q2" {
		t.Fatalf("opened = %v, want [q2]", opened)
	}
	if len(switched) != 1 || switched[0] != "q2" {
		t.Fatalf("switched = %v, want [q2]", switched)
	}
	if f.Name() != "q2" {
		t.Fatalf("Name() = %q, want %q", f.Name(), "q2")
	}
	if len(jobs) != 1 || jobs[0].ID != 2 {
		t.Fatalf("switched Jobs() = %+v, want job ID 2", jobs)
	}
}

func TestFollowDemoKeepsQueue(t *testing.T) {
	q1 := &trackedQueue{Memory: Demo("demo-printer")}

	desired := "q1"
	openCalls := 0
	var switched []string

	f := NewFollow(
		"q1",
		q1,
		true,
		func() string { return desired },
		func(name string) (Queue, error) {
			openCalls++
			return nil, nil
		},
		func(name string) {
			switched = append(switched, name)
		},
	)

	ctx := context.Background()
	desired = "q2"

	jobs, err := f.Jobs(ctx)
	if err != nil {
		t.Fatalf("Jobs() in demo mode error = %v", err)
	}
	if openCalls != 0 {
		t.Fatalf("open called %d times in demo mode, want 0", openCalls)
	}
	if q1.closed {
		t.Fatalf("demo queue should not be closed on switch")
	}
	if len(switched) != 1 || switched[0] != "q2" {
		t.Fatalf("switched = %v, want [q2]", switched)
	}
	if len(jobs) == 0 {
		t.Fatalf("expected demo jobs to remain available")
	}
}

func TestFollowPinDelaysUse(t *testing.T) {
	q1 := &trackedQueue{Memory: NewMemory(job.Job{ID: 1, Printer: "q1", Document: "doc1"})}
	q2 := &trackedQueue{Memory: NewMemory(job.Job{ID: 2, Printer: "q2", Document: "doc2"})}

	f := NewFollow(
		"q1",
		q1,
		false,
		nil,
		func(name string) (Queue, error) {
			return q2, nil
		},
		nil,
	)

	unpin := f.Pin()
	done := make(chan error, 1)
	go func() {
		done <- f.Use("q2")
	}()

	select {
	case err := <-done:
		t.Fatalf("Use returned early while queue was pinned: %v", err)
	case <-time.After(30 * time.Millisecond):
	}

	unpin()

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Use() error = %v", err)
		}
	case <-time.After(time.Second):
		t.Fatalf("Use did not complete after unpin")
	}

	if f.Name() != "q2" {
		t.Fatalf("Name() = %q, want %q", f.Name(), "q2")
	}
}
