package record

import (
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
