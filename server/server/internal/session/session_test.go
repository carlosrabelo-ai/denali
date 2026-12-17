package session

import (
	"testing"
	"time"

	"github.com/carlosrabelo/denali/server/server/internal/gate"
)

var _ gate.SessionChecker = (*Store)(nil)

func TestAllowsUserAndMachine(t *testing.T) {
	now := time.Date(2026, 4, 20, 10, 0, 0, 0, time.UTC)
	store := New()
	store.now = func() time.Time { return now }

	if got := Machine(`  \\LAB-01  `); got != "lab-01" {
		t.Fatalf("Machine() = %q, want %q", got, "lab-01")
	}

	if _, err := store.Put("", "LAB-01", OriginDomain, now.Add(time.Hour)); err == nil {
		t.Fatal("expected error for empty user")
	}
	if _, err := store.Put("maria", `\\\`, OriginWiFi, now.Add(time.Hour)); err == nil {
		t.Fatal("expected error for empty machine")
	}

	sess, err := store.Put(`SCHOOL\Maria`, `\\LAB-01`, OriginDomain, now.Add(time.Hour))
	if err != nil {
		t.Fatalf("Put() error = %v", err)
	}
	if len(sess.ID) != 32 || sess.User != "Maria" || sess.Machine != "lab-01" || sess.Origin != OriginDomain {
		t.Fatalf("unexpected Session: %+v", sess)
	}

	if !store.Allows("maria@school.local", "lab-01") {
		t.Fatal("expected normalized user and machine to be allowed")
	}
	if store.Allows("maria", "lab-02") {
		t.Fatal("expected mismatched machine to be denied")
	}
	if store.Allows("joao", `\\LAB-01`) {
		t.Fatal("expected mismatched user to be denied")
	}
	if store.Allows("", "lab-01") || store.Allows("maria", "") {
		t.Fatal("expected blank user or machine to be denied")
	}

	extended := now.Add(12 * time.Hour)
	touched, ok := store.Touch(sess.ID, extended)
	if !ok || !touched.Until.Equal(extended) {
		t.Fatalf("Touch() = (%+v, %v), want until %v", touched, ok, extended)
	}

	now = extended
	if store.Allows("maria", "lab-01") {
		t.Fatal("expected expired session to be denied")
	}
	if _, ok := store.Get(sess.ID); ok {
		t.Fatal("expected expired session to be removed on Get")
	}
}

func TestPutReplacesTheMachine(t *testing.T) {
	now := time.Date(2026, 4, 20, 10, 0, 0, 0, time.UTC)
	store := New()
	store.now = func() time.Time { return now }

	first, err := store.Put("maria", `\\LAB-01`, OriginDomain, now.Add(time.Hour))
	if err != nil {
		t.Fatalf("first Put() error = %v", err)
	}
	second, err := store.Put("joao.souza", "lab-01", OriginWiFi, now.Add(time.Hour))
	if err != nil {
		t.Fatalf("second Put() error = %v", err)
	}

	if second.ID == first.ID {
		t.Fatal("expected second Put to issue a distinct token")
	}
	if _, ok := store.Get(first.ID); ok {
		t.Fatal("expected first token to be revoked after machine replacement")
	}
	if got, ok := store.Get(second.ID); !ok || got.User != "joao.souza" || got.Origin != OriginWiFi {
		t.Fatalf("Get(second) = (%+v, %v), want joao.souza wifi", got, ok)
	}
	if store.Allows("maria", "lab-01") {
		t.Fatal("expected previous user on machine to be disallowed")
	}
	if !store.Allows("joao.souza", `\\LAB-01`) {
		t.Fatal("expected replacement user on machine to be allowed")
	}
}

func TestEndMachine(t *testing.T) {
	now := time.Date(2026, 4, 20, 10, 0, 0, 0, time.UTC)
	store := New()
	store.now = func() time.Time { return now }

	s1, err := store.Put("maria", `\\LAB-01`, OriginDomain, now.Add(time.Hour))
	if err != nil {
		t.Fatalf("Put s1 error = %v", err)
	}
	s2, err := store.Put("joao", `\\LAB-02`, OriginWiFi, now.Add(time.Hour))
	if err != nil {
		t.Fatalf("Put s2 error = %v", err)
	}
	_, err = store.Put("ana", `\\LAB-03`, OriginDomain, now.Add(-time.Minute))
	if err != nil {
		t.Fatalf("Put expired error = %v", err)
	}

	list := store.List()
	if len(list) != 2 || list[0].Machine != "lab-01" || list[1].Machine != "lab-02" {
		t.Fatalf("List() = %+v, want active lab-01 and lab-02", list)
	}

	store.End(s1.ID)
	if store.Allows("maria", "lab-01") {
		t.Fatal("expected End(id) to revoke session")
	}
	if !store.Allows("joao", "lab-02") {
		t.Fatal("expected End(id) not to affect lab-02")
	}

	store.EndMachine(`\\LAB-02`)
	if store.Allows("joao", "lab-02") {
		t.Fatal("expected EndMachine to revoke lab-02")
	}
	if _, ok := store.Get(s2.ID); ok {
		t.Fatal("expected EndMachine to remove s2")
	}
}
