package gate

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/carlosrabelo/denali/server/server/internal/agent"
	"github.com/carlosrabelo/denali/server/server/internal/directory"
	"github.com/carlosrabelo/denali/server/server/internal/job"
)

var _ agent.Decider = (*Gate)(nil)

type stubSessions struct {
	user    string
	machine string
}

func (s stubSessions) Allows(user, machine string) bool {
	return strings.EqualFold(s.user, user) && strings.EqualFold(s.machine, machine)
}

type stubDir struct {
	enabled bool
	err     error
	calls   int
}

func (d *stubDir) Enabled(_ context.Context, _ string) (bool, error) {
	d.calls++
	return d.enabled, d.err
}

func (d *stubDir) Authenticate(_ context.Context, _, _ string) error {
	return nil
}

func (d *stubDir) Ping(_ context.Context) error {
	return nil
}

func (d *stubDir) Sync(_ context.Context, _ string) ([]directory.Account, error) {
	return nil, nil
}

func TestAllow(t *testing.T) {
	sample := job.Job{ID: 101, User: "maria", Machine: "LAB-01", TotalPages: 2}

	t.Run("blocked_precedence", func(t *testing.T) {
		book := directory.NewBook()
		book.Replace([]directory.Account{{User: "maria", Disabled: false}}, time.Now())
		dir := &stubDir{enabled: true}

		g := &Gate{
			Dir:      dir,
			Book:     book,
			Sessions: stubSessions{user: "maria", machine: "LAB-01"},
			Denied:   func(user string) bool { return user == "maria" },
			Quota:    func(item job.Job) (bool, string) { return true, "" },
		}

		allow, reason := g.Allow(sample)
		if allow || reason != "blocked" {
			t.Fatalf("Allow() = (%v, %q), want (false, %q)", allow, reason, "blocked")
		}
		if dir.calls != 0 {
			t.Fatalf("live Dir called %d times, want 0", dir.calls)
		}
	})

	t.Run("quota_precedence", func(t *testing.T) {
		book := directory.NewBook()
		book.Replace([]directory.Account{{User: "maria", Disabled: false}}, time.Now())

		g := &Gate{
			Book:     book,
			Sessions: stubSessions{user: "maria", machine: "LAB-01"},
			Quota:    func(item job.Job) (bool, string) { return false, "" },
		}

		allow, reason := g.Allow(sample)
		if allow || reason != "quota" {
			t.Fatalf("Allow() with empty quota reason = (%v, %q), want (false, %q)", allow, reason, "quota")
		}

		g.Quota = func(item job.Job) (bool, string) { return false, "quota" }
		allow, reason = g.Allow(sample)
		if allow || reason != "quota" {
			t.Fatalf("Allow() = (%v, %q), want (false, %q)", allow, reason, "quota")
		}
	})

	t.Run("session_precedence", func(t *testing.T) {
		unsyncedBook := directory.NewBook()
		g := &Gate{
			Book:     unsyncedBook,
			Sessions: stubSessions{user: "maria", machine: "LAB-01"},
		}

		allow, reason := g.Allow(sample)
		if !allow || reason != "" {
			t.Fatalf("Allow() matching session = (%v, %q), want (true, %q)", allow, reason, "")
		}

		otherMachine := job.Job{ID: 102, User: "maria", Machine: "LAB-02", TotalPages: 2}
		allow, reason = g.Allow(otherMachine)
		if allow || reason != "unsynced" {
			t.Fatalf("Allow() non-matching machine = (%v, %q), want (false, %q)", allow, reason, "unsynced")
		}
	})

	t.Run("book_precedence", func(t *testing.T) {
		dir := &stubDir{enabled: true}
		book := directory.NewBook()
		g := &Gate{Dir: dir, Book: book}

		if allow, reason := g.Allow(sample); allow || reason != "unsynced" {
			t.Fatalf("unsynced Allow() = (%v, %q), want (false, %q)", allow, reason, "unsynced")
		}
		if dir.calls != 0 {
			t.Fatalf("unsynced Book fell through to live Dir (%d calls)", dir.calls)
		}

		book.Replace([]directory.Account{
			{User: "maria", Disabled: false},
			{User: "direcao", Disabled: true},
		}, time.Now())

		if allow, reason := g.Allow(job.Job{User: "absent"}); allow || reason != "missing" {
			t.Fatalf("missing Allow() = (%v, %q), want (false, %q)", allow, reason, "missing")
		}
		if allow, reason := g.Allow(job.Job{User: "direcao"}); allow || reason != "disabled" {
			t.Fatalf("disabled Allow() = (%v, %q), want (false, %q)", allow, reason, "disabled")
		}
		if allow, reason := g.Allow(job.Job{User: `SCHOOL\Maria`}); !allow || reason != "" {
			t.Fatalf("enabled Allow() = (%v, %q), want (true, %q)", allow, reason, "")
		}
		if dir.calls != 0 {
			t.Fatalf("synced Book fell through to live Dir (%d calls)", dir.calls)
		}
	})

	t.Run("live_directory_fallback", func(t *testing.T) {
		dir := &stubDir{enabled: true}
		g := &Gate{Dir: dir}

		if allow, reason := g.Allow(sample); !allow || reason != "" {
			t.Fatalf("live enabled Allow() = (%v, %q), want (true, %q)", allow, reason, "")
		}

		dir.enabled = false
		if allow, reason := g.Allow(sample); allow || reason != "" {
			t.Fatalf("live disabled Allow() = (%v, %q), want (false, %q)", allow, reason, "")
		}

		dir.enabled = true
		dir.err = errors.New("ldap timeout")
		if allow, reason := g.Allow(sample); allow || reason != "" {
			t.Fatalf("live error Allow() = (%v, %q), want (false, %q)", allow, reason, "")
		}
	})

	t.Run("empty_and_nil_gate", func(t *testing.T) {
		var nilGate *Gate
		if allow, reason := nilGate.Allow(sample); allow || reason != "" {
			t.Fatalf("nil Gate Allow() = (%v, %q), want (false, %q)", allow, reason, "")
		}
		empty := &Gate{}
		if allow, reason := empty.Allow(sample); allow || reason != "" {
			t.Fatalf("empty Gate Allow() = (%v, %q), want (false, %q)", allow, reason, "")
		}
	})
}
