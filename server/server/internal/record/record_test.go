package record

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"
	"time"
)

func TestAccountsRoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "nested", "accounts.json")

	loaded, err := LoadAccounts(path)
	if err != nil {
		t.Fatalf("LoadAccounts missing: %v", err)
	}
	if !loaded.At.IsZero() || len(loaded.Accounts) != 0 {
		t.Fatalf("expected empty AccountFile for missing file, got %+v", loaded)
	}

	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	if err := os.WriteFile(path, []byte("   \n"), 0o600); err != nil {
		t.Fatalf("WriteFile empty: %v", err)
	}
	loaded, err = LoadAccounts(path)
	if err != nil {
		t.Fatalf("LoadAccounts empty: %v", err)
	}
	if len(loaded.Accounts) != 0 {
		t.Fatalf("expected empty accounts for whitespace file, got %+v", loaded.Accounts)
	}

	want := AccountFile{
		At: time.Date(2026, 3, 15, 14, 30, 0, 0, time.UTC),
		Accounts: []Account{
			{
				User:     "alice",
				Display:  "Alice Silva",
				Disabled: false,
				Groups:   []string{"engineering", "staff"},
			},
			{
				User:     "bob",
				Disabled: true,
			},
		},
	}

	if err := SaveAccounts(path, want); err != nil {
		t.Fatalf("SaveAccounts: %v", err)
	}
	assertMode0600(t, path)

	got, err := LoadAccounts(path)
	if err != nil {
		t.Fatalf("LoadAccounts round-trip: %v", err)
	}
	if !got.At.Equal(want.At) {
		t.Fatalf("At = %v, want %v", got.At, want.At)
	}
	if !reflect.DeepEqual(got.Accounts, want.Accounts) {
		t.Fatalf("Accounts = %+v, want %+v", got.Accounts, want.Accounts)
	}
}

func TestBlocksRoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "state", "denali-blocks.json")

	blocks, err := OpenBlocks(path)
	if err != nil {
		t.Fatalf("OpenBlocks missing: %v", err)
	}
	if got := blocks.List(); len(got) != 0 {
		t.Fatalf("expected empty list, got %v", got)
	}
	if blocks.Has("alice") {
		t.Fatal("expected alice not to be blocked initially")
	}

	if err := blocks.Add("   "); err == nil || err.Error() != "account name is required" {
		t.Fatalf("Add blank err = %v, want %q", err, "account name is required")
	}

	for _, user := range []string{"charlie", "CORP\\Alice", "alice", "bob@example.com"} {
		if err := blocks.Add(user); err != nil {
			t.Fatalf("Add(%q): %v", user, err)
		}
	}
	assertMode0600(t, path)

	want := []string{"Alice", "bob", "charlie"}
	if got := blocks.List(); !reflect.DeepEqual(got, want) {
		t.Fatalf("List() = %v, want %v", got, want)
	}
	if !blocks.Has("ALICE") || !blocks.Has("CORP\\Bob") || blocks.Has("dave") {
		t.Fatal("unexpected Has() results after Add")
	}

	reopened, err := OpenBlocks(path)
	if err != nil {
		t.Fatalf("OpenBlocks reopened: %v", err)
	}
	if got := reopened.List(); !reflect.DeepEqual(got, want) {
		t.Fatalf("reopened List() = %v, want %v", got, want)
	}

	if err := reopened.Remove("BOB"); err != nil {
		t.Fatalf("Remove(BOB): %v", err)
	}
	if err := reopened.Remove("unknown"); err != nil {
		t.Fatalf("Remove(unknown): %v", err)
	}

	wantAfterRemove := []string{"Alice", "charlie"}
	if got := reopened.List(); !reflect.DeepEqual(got, wantAfterRemove) {
		t.Fatalf("List() after Remove = %v, want %v", got, wantAfterRemove)
	}
	if reopened.Has("bob") {
		t.Fatal("expected bob to be unblocked after Remove")
	}

	reloaded, err := OpenBlocks(path)
	if err != nil {
		t.Fatalf("OpenBlocks reloaded: %v", err)
	}
	if got := reloaded.List(); !reflect.DeepEqual(got, wantAfterRemove) {
		t.Fatalf("reloaded List() = %v, want %v", got, wantAfterRemove)
	}
}

func assertMode0600(t *testing.T, path string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		return
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("Stat(%s): %v", path, err)
	}
	if mode := info.Mode().Perm(); mode != 0o600 {
		t.Fatalf("file mode = %04o, want 0600", mode)
	}
}

func TestPrintLogAndQuota(t *testing.T) {
	dir := t.TempDir()
	printsPath := filepath.Join(dir, "logs", "denali-prints.jsonl")
	quotasPath := filepath.Join(dir, "state", "denali-quotas.json")

	prints, err := OpenPrints(printsPath)
	if err != nil {
		t.Fatalf("OpenPrints missing: %v", err)
	}

	t1 := time.Date(2026, 4, 10, 9, 0, 0, 0, time.UTC)
	t2 := time.Date(2026, 4, 12, 14, 0, 0, 0, time.UTC)
	t3 := time.Date(2026, 4, 15, 16, 30, 0, 0, time.UTC)

	for _, item := range []Print{
		{At: t1, User: `SCHOOL\Maria`, Machine: `\\LAB-01`, Document: "one.pdf", Pages: 2, Printer: "HP-1"},
		{At: t2, User: "joao.souza", Machine: "SEC-01", Document: "two.pdf", Pages: 5, Printer: "HP-1"},
		{At: t3, User: "maria@school.local", Machine: "LAB-02", Document: "three.pdf", Pages: 4, Printer: "HP-1", File: "1042-1.bin"},
	} {
		if err := prints.Add(item); err != nil {
			t.Fatalf("Prints.Add(%s): %v", item.Document, err)
		}
	}
	assertMode0600(t, printsPath)

	reopenedPrints, err := OpenPrints(printsPath)
	if err != nil {
		t.Fatalf("OpenPrints reopened: %v", err)
	}

	all := reopenedPrints.List("", time.Time{}, time.Time{})
	if len(all) != 3 || all[0].Document != "three.pdf" || all[2].Document != "one.pdf" {
		t.Fatalf("List newest-first = %+v", all)
	}

	mariaFiltered := reopenedPrints.List("MARIA", t2, time.Time{})
	if len(mariaFiltered) != 1 || mariaFiltered[0].Document != "three.pdf" {
		t.Fatalf("filtered List(MARIA, t2) = %+v", mariaFiltered)
	}
	if used := reopenedPrints.Used("maria", t1); used != 6 {
		t.Fatalf("Used(maria, t1) = %d, want 6", used)
	}
	if used := reopenedPrints.Used("maria", t2); used != 4 {
		t.Fatalf("Used(maria, t2) = %d, want 4", used)
	}

	quotas, err := OpenQuotas(quotasPath)
	if err != nil {
		t.Fatalf("OpenQuotas missing: %v", err)
	}
	if _, ok := quotas.RuleFor("maria", "teachers"); ok {
		t.Fatal("expected no rule initially")
	}

	if err := quotas.SaveAll(Rule{Pages: 100, Period: "month"}); err != nil {
		t.Fatalf("SaveAll: %v", err)
	}
	assertMode0600(t, quotasPath)
	if err := quotas.SaveGroup("Teachers", Rule{Pages: 30, Period: "week"}); err != nil {
		t.Fatalf("SaveGroup: %v", err)
	}
	if err := quotas.SaveAccount(`SCHOOL\Maria`, Rule{Pages: 10, Period: "day"}); err != nil {
		t.Fatalf("SaveAccount: %v", err)
	}

	if rule, ok := quotas.RuleFor("maria@school.local", "teachers"); !ok || rule.Pages != 10 || rule.Period != "day" {
		t.Fatalf("RuleFor(maria) = (%+v, %v), want 10/day", rule, ok)
	}
	if rule, ok := quotas.RuleFor("joao.souza", "teachers"); !ok || rule.Pages != 30 || rule.Period != "week" {
		t.Fatalf("RuleFor(joao) = (%+v, %v), want 30/week", rule, ok)
	}
	if rule, ok := quotas.RuleFor("other"); !ok || rule.Pages != 100 || rule.Period != "month" {
		t.Fatalf("RuleFor(other) = (%+v, %v), want 100/month", rule, ok)
	}

	if err := quotas.SaveAccount("maria", Rule{Pages: 0}); err != nil {
		t.Fatalf("SaveAccount clear: %v", err)
	}
	reopenedQuotas, err := OpenQuotas(quotasPath)
	if err != nil {
		t.Fatalf("OpenQuotas reopened: %v", err)
	}
	if rule, ok := reopenedQuotas.RuleFor("maria", "teachers"); !ok || rule.Pages != 30 || rule.Period != "week" {
		t.Fatalf("RuleFor after account clear = (%+v, %v), want 30/week", rule, ok)
	}

	sunday := time.Date(2026, 4, 19, 18, 45, 0, 0, time.UTC)
	if got := Start(sunday, "day"); !got.Equal(time.Date(2026, 4, 19, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("Start(day) = %v", got)
	}
	if got := Start(sunday, "week"); !got.Equal(time.Date(2026, 4, 13, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("Start(week) = %v", got)
	}
	if got := Start(sunday, "month"); !got.Equal(time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("Start(month) = %v", got)
	}
	if got := Start(sunday, "custom"); !got.Equal(time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("Start(fallback) = %v", got)
	}
}

func TestSweepKeepsFreshFiles(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "denali-archives")
	if err := SaveFile(dir, "old.bin", []byte("old-data")); err != nil {
		t.Fatalf("SaveFile old: %v", err)
	}
	if err := SaveFile(dir, "fresh.bin", []byte("fresh-data")); err != nil {
		t.Fatalf("SaveFile fresh: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "nested"), 0o700); err != nil {
		t.Fatalf("MkdirAll nested: %v", err)
	}

	now := time.Date(2026, 4, 20, 12, 0, 0, 0, time.UTC)
	oldTime := now.AddDate(0, 0, -10)
	freshTime := now.AddDate(0, 0, -2)

	if err := os.Chtimes(filepath.Join(dir, "old.bin"), oldTime, oldTime); err != nil {
		t.Fatalf("Chtimes old: %v", err)
	}
	if err := os.Chtimes(filepath.Join(dir, "fresh.bin"), freshTime, freshTime); err != nil {
		t.Fatalf("Chtimes fresh: %v", err)
	}

	if err := Sweep(dir, 0, now); err != nil {
		t.Fatalf("Sweep(0 days): %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "old.bin")); err != nil {
		t.Fatalf("Sweep(0 days) should be a no-op: %v", err)
	}

	if err := Sweep(dir, 7, now); err != nil {
		t.Fatalf("Sweep(7 days): %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "old.bin")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected old.bin removed, stat err = %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "fresh.bin")); err != nil {
		t.Fatalf("expected fresh.bin kept, stat err = %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "nested")); err != nil {
		t.Fatalf("expected nested dir untouched, stat err = %v", err)
	}
}

func TestOpenFileRejectsTraversal(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "denali-archives")
	want := []byte("spool-payload")
	if err := SaveFile(dir, "1042-1.bin", want); err != nil {
		t.Fatalf("SaveFile: %v", err)
	}
	assertMode0600(t, filepath.Join(dir, "1042-1.bin"))

	f, err := OpenFile(dir, "1042-1.bin")
	if err != nil {
		t.Fatalf("OpenFile valid: %v", err)
	}
	got, readErr := io.ReadAll(f)
	_ = f.Close()
	if readErr != nil || string(got) != string(want) {
		t.Fatalf("OpenFile content = (%q, %v), want %q", string(got), readErr, string(want))
	}

	for _, bad := range []string{"../escape", "sub/file", `..\escape`, ".", "..", ""} {
		if f, err := OpenFile(dir, bad); err == nil {
			_ = f.Close()
			t.Fatalf("OpenFile(%q) succeeded, want error", bad)
		}
		if err := SaveFile(dir, bad, want); err == nil {
			t.Fatalf("SaveFile(%q) succeeded, want error", bad)
		}
	}
}
