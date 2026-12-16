package agent

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/carlosrabelo/denali/server/server/internal/job"
	"github.com/carlosrabelo/denali/server/server/internal/spool"
)

type spyQueue struct {
	mu       sync.Mutex
	inner    *spool.Memory
	pauses   []uint32
	pauseErr error
}

func newSpyQueue(jobs ...job.Job) *spyQueue {
	return &spyQueue{inner: spool.NewMemory(jobs...)}
}

func (q *spyQueue) Jobs(ctx context.Context) ([]job.Job, error) {
	return q.inner.Jobs(ctx)
}

func (q *spyQueue) Pause(ctx context.Context, id uint32) error {
	q.mu.Lock()
	q.pauses = append(q.pauses, id)
	err := q.pauseErr
	q.mu.Unlock()
	if err != nil {
		return err
	}
	return q.inner.Pause(ctx, id)
}

func (q *spyQueue) Resume(ctx context.Context, id uint32) error {
	return q.inner.Resume(ctx, id)
}

func (q *spyQueue) Delete(ctx context.Context, id uint32) error {
	return q.inner.Delete(ctx, id)
}

func (q *spyQueue) Close() error {
	return q.inner.Close()
}

func (q *spyQueue) pauseCount() int {
	q.mu.Lock()
	defer q.mu.Unlock()
	return len(q.pauses)
}

func (q *spyQueue) setPauseErr(err error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.pauseErr = err
}

type spyNotifier struct {
	mu   sync.Mutex
	held []job.Job
}

func (n *spyNotifier) Held(_ context.Context, item job.Job) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.held = append(n.held, item)
	return nil
}

func (n *spyNotifier) count() int {
	n.mu.Lock()
	defer n.mu.Unlock()
	return len(n.held)
}

type spySyncer struct {
	mu    sync.Mutex
	held  []job.Job
	notes map[uint32]string
}

func (s *spySyncer) Sync(held []job.Job) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.held = append([]job.Job(nil), held...)
}

func (s *spySyncer) SetNotes(notes map[uint32]string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.notes = make(map[uint32]string, len(notes))
	for k, v := range notes {
		s.notes[k] = v
	}
}

type stubDecider struct {
	allow  bool
	reason string
}

func (d stubDecider) Allow(job.Job) (bool, string) {
	return d.allow, d.reason
}

type spySender struct {
	mu   sync.Mutex
	sent []job.Job
	err  error
}

func (s *spySender) Send(_ context.Context, item job.Job) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.err != nil {
		return s.err
	}
	s.sent = append(s.sent, item)
	return nil
}

func TestPollPausesAndNotifiesOnce(t *testing.T) {
	q := newSpyQueue(job.Job{ID: 10, User: "alice", Document: "test.pdf"})
	n := &spyNotifier{}
	ag := New(q, n, time.Second)

	ctx := context.Background()
	ag.poll(ctx)
	ag.poll(ctx)

	if got := q.pauseCount(); got != 1 {
		t.Fatalf("Pause calls = %d, want 1", got)
	}
	if got := n.count(); got != 1 {
		t.Fatalf("Held notifications = %d, want 1", got)
	}
}

func TestPollReportsJobAlreadyPaused(t *testing.T) {
	q := newSpyQueue(job.Job{ID: 11, User: "bob", Status: job.StatusPaused})
	n := &spyNotifier{}
	ag := New(q, n, time.Second)

	ctx := context.Background()
	ag.poll(ctx)
	ag.poll(ctx)

	if got := q.pauseCount(); got != 0 {
		t.Fatalf("Pause calls = %d, want 0 for already paused job", got)
	}
	if got := n.count(); got != 1 {
		t.Fatalf("Held notifications = %d, want 1", got)
	}
}

func TestPollRetriesWhenPauseFails(t *testing.T) {
	q := newSpyQueue(job.Job{ID: 12, User: "carol"})
	q.setPauseErr(errors.New("cups busy"))
	n := &spyNotifier{}
	ag := New(q, n, time.Second)

	ctx := context.Background()
	ag.poll(ctx)

	if got := n.count(); got != 0 {
		t.Fatalf("Held notifications after failed Pause = %d, want 0", got)
	}

	q.setPauseErr(nil)
	ag.poll(ctx)

	if got := q.pauseCount(); got != 2 {
		t.Fatalf("Pause calls = %d, want 2 after retry", got)
	}
	if got := n.count(); got != 1 {
		t.Fatalf("Held notifications after retry = %d, want 1", got)
	}
}

func TestPollPublishesHeldJobs(t *testing.T) {
	q := newSpyQueue(
		job.Job{ID: 13, User: "dave", Status: job.StatusPaused},
		job.Job{ID: 14, User: "erin", Status: job.StatusSpooling},
	)
	syncer := &spySyncer{}
	ag := New(q, nil, time.Second)
	ag.Watch(syncer)
	ag.Route(stubDecider{allow: false, reason: "blocked"}, &spySender{})

	ag.poll(context.Background())

	if len(syncer.held) != 2 {
		t.Fatalf("Sync held len = %d, want 2 (%+v)", len(syncer.held), syncer.held)
	}
	if got := syncer.notes[13]; got != "blocked" {
		t.Fatalf("notes[13] = %q, want %q", got, "blocked")
	}
	if _, ok := syncer.notes[14]; ok {
		t.Fatalf("did not expect note for spooling job 14")
	}
}

func TestPollSkipsSpoolingJobs(t *testing.T) {
	q := newSpyQueue(job.Job{ID: 15, User: "frank", Status: job.StatusSpooling})
	n := &spyNotifier{}
	sender := &spySender{}
	ag := New(q, n, time.Second)
	ag.Route(stubDecider{allow: true}, sender)

	ag.poll(context.Background())

	if len(sender.sent) != 0 {
		t.Fatalf("sender.sent len = %d, want 0 while spooling", len(sender.sent))
	}
	if got := q.pauseCount(); got != 0 {
		t.Fatalf("Pause calls = %d, want 0 while spooling", got)
	}
	if got := n.count(); got != 0 {
		t.Fatalf("Held notifications = %d, want 0 while spooling", got)
	}
}

func TestPollForwardsAllowedJob(t *testing.T) {
	q := newSpyQueue(job.Job{ID: 16, User: "maria", Machine: "ws1", Document: "aula.pdf"})
	n := &spyNotifier{}
	sender := &spySender{}
	syncer := &spySyncer{}
	ag := New(q, n, time.Second)
	ag.Watch(syncer)
	ag.Route(stubDecider{allow: true}, sender)

	ag.poll(context.Background())

	if len(sender.sent) != 1 || sender.sent[0].ID != 16 {
		t.Fatalf("sender.sent = %+v, want [ID 16]", sender.sent)
	}
	if got := q.pauseCount(); got != 0 {
		t.Fatalf("Pause calls = %d, want 0 when forwarded", got)
	}
	if got := n.count(); got != 0 {
		t.Fatalf("Held notifications = %d, want 0 when forwarded", got)
	}
	if len(syncer.held) != 0 {
		t.Fatalf("Sync held len = %d, want 0 when forwarded", len(syncer.held))
	}
}

func TestPollHoldsWhenForwardFails(t *testing.T) {
	q := newSpyQueue(job.Job{ID: 17, User: "joao"})
	n := &spyNotifier{}
	sender := &spySender{err: errors.New("printer offline")}
	syncer := &spySyncer{}
	ag := New(q, n, time.Second)
	ag.Watch(syncer)
	ag.Route(stubDecider{allow: true}, sender)

	ag.poll(context.Background())

	if got := q.pauseCount(); got != 1 {
		t.Fatalf("Pause calls = %d, want 1 when Send fails", got)
	}
	if got := n.count(); got != 1 {
		t.Fatalf("Held notifications = %d, want 1 when Send fails", got)
	}
	if len(syncer.held) != 1 || syncer.held[0].ID != 17 {
		t.Fatalf("Sync held = %+v, want [ID 17]", syncer.held)
	}
}

func TestResetHandlesTheSameJobAgain(t *testing.T) {
	q := newSpyQueue(job.Job{ID: 18, Status: job.StatusPaused})
	n := &spyNotifier{}
	ag := New(q, n, time.Second)

	ctx := context.Background()
	ag.poll(ctx)
	ag.Reset()
	ag.poll(ctx)

	if got := n.count(); got != 2 {
		t.Fatalf("Held notifications after Reset = %d, want 2", got)
	}
}

func TestRunRejectsZeroInterval(t *testing.T) {
	ag := New(newSpyQueue(), nil, 0)
	if err := ag.Run(context.Background()); err == nil {
		t.Fatalf("Run with zero interval succeeded, want error")
	}
}
