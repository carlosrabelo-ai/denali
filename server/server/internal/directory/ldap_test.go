package directory

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"
)

func TestDisabledBit(t *testing.T) {
	cases := []struct {
		uac  string
		want bool
	}{
		{uac: "512", want: false},
		{uac: "514", want: true},
		{uac: "66048", want: false},
		{uac: "66050", want: true},
		{uac: "2", want: true},
		{uac: "0", want: false},
		{uac: "", want: false},
		{uac: "invalid", want: false},
	}

	for _, tc := range cases {
		if got := disabled(tc.uac); got != tc.want {
			t.Errorf("disabled(%q) = %v, want %v", tc.uac, got, tc.want)
		}
	}
}

func TestBookAllowAndFailPreservesPrevious(t *testing.T) {
	book := NewBook()

	if ok, reason := book.Allow("maria"); ok || reason != "unsynced" {
		t.Fatalf("unsynced Allow = (%v, %q), want (false, %q)", ok, reason, "unsynced")
	}

	firstSync := time.Date(2026, 4, 1, 9, 0, 0, 0, time.UTC)
	book.Replace([]Account{
		{User: `SCHOOL\Maria`, Display: "Maria", Disabled: false, Groups: []string{"Teachers", "Staff"}},
		{User: "direcao@school.local", Display: "Direcao", Disabled: true},
	}, firstSync)

	if ok, reason := book.Allow("MARIA@school.local"); !ok || reason != "" {
		t.Fatalf("Allow(maria) = (%v, %q), want (true, %q)", ok, reason, "")
	}
	if ok, reason := book.Allow(`SCHOOL\direcao`); ok || reason != "disabled" {
		t.Fatalf("Allow(direcao) = (%v, %q), want (false, %q)", ok, reason, "disabled")
	}
	if ok, reason := book.Allow("unknown"); ok || reason != "missing" {
		t.Fatalf("Allow(unknown) = (%v, %q), want (false, %q)", ok, reason, "missing")
	}
	if ok, reason := book.Allow("   "); ok || reason != "missing" {
		t.Fatalf("Allow(blank) = (%v, %q), want (false, %q)", ok, reason, "missing")
	}

	groups := book.Groups("maria")
	if !reflect.DeepEqual(groups, []string{"Teachers", "Staff"}) {
		t.Fatalf("Groups(maria) = %v, want [Teachers Staff]", groups)
	}
	groups[0] = "mutated"
	if got := book.Groups("maria"); !reflect.DeepEqual(got, []string{"Teachers", "Staff"}) {
		t.Fatalf("Groups mutated internal state: %v", got)
	}

	accounts := book.Accounts()
	if len(accounts) != 2 || accounts[0].User != "direcao" || accounts[1].User != "Maria" {
		t.Fatalf("Accounts() = %+v, want [direcao, Maria]", accounts)
	}

	st := book.Status()
	if !st.Synced || !st.At.Equal(firstSync) || st.Count != 2 || st.Enabled != 1 || st.Failure != "" {
		t.Fatalf("unexpected status after Replace: %+v", st)
	}

	book.Fail(errors.New("ldap timeout"))

	st = book.Status()
	if !st.Synced || !st.At.Equal(firstSync) || st.Count != 2 || st.Enabled != 1 || st.Failure != "ldap timeout" {
		t.Fatalf("unexpected status after Fail: %+v", st)
	}
	if ok, reason := book.Allow("maria"); !ok || reason != "" {
		t.Fatalf("Fail should preserve prior snapshot, got (%v, %q)", ok, reason)
	}

	secondSync := firstSync.Add(15 * time.Minute)
	book.Replace([]Account{
		{User: "joao.souza", Display: "Joao Souza", Disabled: false},
	}, secondSync)
	st = book.Status()
	if !st.Synced || !st.At.Equal(secondSync) || st.Count != 1 || st.Enabled != 1 || st.Failure != "" {
		t.Fatalf("unexpected status after recovery Replace: %+v", st)
	}
}

func TestCurrentDelegatesAndErrors(t *testing.T) {
	ctx := context.Background()

	var nilCurrent *Current
	if err := nilCurrent.Ping(ctx); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("nil Current Ping err = %v, want %v", err, ErrUnavailable)
	}

	var active Directory
	cur := &Current{
		Lookup: func() Directory {
			return active
		},
	}

	if err := cur.Ping(ctx); !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("nil provider Ping err = %v, want %v", err, ErrNotConfigured)
	}
	if _, err := cur.Enabled(ctx, "maria"); !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("nil provider Enabled err = %v, want %v", err, ErrNotConfigured)
	}
	if err := cur.Authenticate(ctx, "maria", "maria"); !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("nil provider Authenticate err = %v, want %v", err, ErrNotConfigured)
	}
	if _, err := cur.Sync(ctx, ""); !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("nil provider Sync err = %v, want %v", err, ErrNotConfigured)
	}

	active = Demo()
	if err := cur.Ping(ctx); err != nil {
		t.Fatalf("delegated Ping err = %v", err)
	}
	if ok, err := cur.Enabled(ctx, "maria"); err != nil || !ok {
		t.Fatalf("delegated Enabled = (%v, %v), want (true, nil)", ok, err)
	}
	if err := cur.Authenticate(ctx, "maria", "maria"); err != nil {
		t.Fatalf("delegated Authenticate err = %v", err)
	}
	synced, err := cur.Sync(ctx, "")
	if err != nil || len(synced) != 3 {
		t.Fatalf("delegated Sync = (%d items, %v), want 3 items", len(synced), err)
	}
}

func TestMemoryDirectory(t *testing.T) {
	ctx := context.Background()
	mem := Demo()

	if err := mem.Ping(ctx); err != nil {
		t.Fatalf("Ping err = %v", err)
	}

	if ok, err := mem.Enabled(ctx, `LAB\Maria`); err != nil || !ok {
		t.Fatalf("Enabled(maria) = (%v, %v), want (true, nil)", ok, err)
	}
	if ok, err := mem.Enabled(ctx, "direcao"); err != nil || ok {
		t.Fatalf("Enabled(direcao) = (%v, %v), want (false, nil)", ok, err)
	}
	if ok, err := mem.Enabled(ctx, "absent"); err != nil || ok {
		t.Fatalf("Enabled(absent) = (%v, %v), want (false, nil)", ok, err)
	}

	if err := mem.Authenticate(ctx, "joao.souza@school.local", "joao"); err != nil {
		t.Fatalf("Authenticate valid err = %v", err)
	}
	if err := mem.Authenticate(ctx, "maria", "wrong"); !errors.Is(err, ErrCredentialsRefused) {
		t.Fatalf("Authenticate wrong password err = %v, want %v", err, ErrCredentialsRefused)
	}
	if err := mem.Authenticate(ctx, "maria", " "); !errors.Is(err, ErrCredentialsRefused) {
		t.Fatalf("Authenticate blank password err = %v, want %v", err, ErrCredentialsRefused)
	}
	if err := mem.Authenticate(ctx, "direcao", ""); !errors.Is(err, ErrCredentialsRefused) {
		t.Fatalf("Authenticate disabled err = %v, want %v", err, ErrCredentialsRefused)
	}

	fromList := Accounts([]string{"alice", "bob"}, map[string]string{
		"alice": "pass1",
		"carol": "pass3",
	})
	if ok, err := fromList.Enabled(ctx, "alice"); err != nil || !ok {
		t.Fatalf("Accounts Enabled(alice) = (%v, %v)", ok, err)
	}
	if ok, err := fromList.Enabled(ctx, "carol"); err != nil || ok {
		t.Fatalf("Accounts Enabled(carol) = (%v, %v), want false", ok, err)
	}
	synced, err := fromList.Sync(ctx, "CN=Teachers,OU=Groups,DC=school,DC=local")
	if err != nil {
		t.Fatalf("Sync err = %v", err)
	}
	if len(synced) != 3 || !reflect.DeepEqual(synced[0].Groups, []string{"Teachers"}) {
		t.Fatalf("unexpected Sync result: %+v", synced)
	}
}

func TestWithGroupAndCNLabel(t *testing.T) {
	if got := cnLabel("CN=Teachers,OU=Staff,DC=school,DC=local"); got != "Teachers" {
		t.Fatalf("cnLabel DN = %q, want %q", got, "Teachers")
	}
	if got := cnLabel("PrintUsers"); got != "PrintUsers" {
		t.Fatalf("cnLabel plain = %q, want %q", got, "PrintUsers")
	}

	orig := []Account{
		{User: "maria", Groups: []string{"Staff", "Teachers"}},
	}
	updated := WithGroup(orig, "CN=teachers,OU=Groups,DC=school,DC=local")
	if !reflect.DeepEqual(updated[0].Groups, []string{"Staff", "Teachers"}) {
		t.Fatalf("WithGroup dedup failed: %v", updated[0].Groups)
	}
	updated[0].Groups[0] = "changed"
	if !reflect.DeepEqual(orig[0].Groups, []string{"Staff", "Teachers"}) {
		t.Fatalf("WithGroup mutated input slice: %v", orig[0].Groups)
	}
}

func TestLDAPValidation(t *testing.T) {
	ctx := context.Background()
	client := &LDAP{}

	if err := client.Authenticate(ctx, "maria", " "); !errors.Is(err, ErrCredentialsRefused) {
		t.Fatalf("blank password err = %v, want %v", err, ErrCredentialsRefused)
	}
	if err := client.Authenticate(ctx, "maria", "secret"); !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("blank URL Authenticate err = %v, want %v", err, ErrNotConfigured)
	}
	if err := client.Ping(ctx); !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("blank URL Ping err = %v, want %v", err, ErrNotConfigured)
	}
	if _, err := client.Enabled(ctx, "maria"); !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("blank URL Enabled err = %v, want %v", err, ErrNotConfigured)
	}
	if _, err := client.Sync(ctx, ""); !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("blank URL Sync err = %v, want %v", err, ErrNotConfigured)
	}
}
