package pass

import (
	"encoding/hex"
	"testing"
	"time"
)

func TestTicketIsSingleUse(t *testing.T) {
	now := time.Date(2026, 4, 20, 12, 0, 0, 0, time.UTC)
	store := New()
	store.now = func() time.Time { return now }

	if got := store.Issue(Ticket{User: "   "}); got != "" {
		t.Fatalf("Issue(blank) = %q, want empty", got)
	}

	id := store.Issue(Ticket{User: `SCHOOL\Maria`})
	if len(id) != 32 {
		t.Fatalf("ticket length = %d, want 32", len(id))
	}
	if _, err := hex.DecodeString(id); err != nil {
		t.Fatalf("ticket %q is not valid hex: %v", id, err)
	}

	got, ok := store.Take(id)
	if !ok || got.User != "Maria" {
		t.Fatalf("first Take() = (%+v, %v), want (Maria, true)", got, ok)
	}
	if _, ok := store.Take(id); ok {
		t.Fatal("second Take() succeeded, want single-use rejection")
	}
	if _, ok := store.Take("nonexistent"); ok {
		t.Fatal("unknown ticket Take() succeeded, want false")
	}

	expiredID := store.Issue(Ticket{User: "joao.souza"})
	now = now.Add(ticketTTL)
	if _, ok := store.Take(expiredID); ok {
		t.Fatal("expired ticket Take() succeeded, want false")
	}
}
