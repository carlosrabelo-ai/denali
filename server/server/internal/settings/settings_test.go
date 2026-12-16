package settings

import (
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"
)

func TestRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "denali-settings.json")

	live, err := Open(path)
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}

	want := Settings{
		Virtual:         "Denali",
		Real:            "HP-Sala1",
		Listen:          "127.0.0.1:8080",
		AdminListen:     "127.0.0.1:8081",
		StationPassword: "secret-station",
		AdminPassword:   "secret-admin",
		Language:        "pt",
		DateFormat:      "dmy",
		LDAPURL:         "ldaps://dc.school.local:636",
		LDAPBase:        "dc=school,dc=local",
		LDAPBind:        "cn=svc,dc=school,dc=local",
		LDAPPassword:    "bind-pass",
		LDAPDomain:      "school.local",
		LDAPGroup:       "Teachers",
		SyncMinutes:     15,
		Administrators:  []string{"maria"},
		Blocked:         []string{"guest"},
		RecordPrints:    true,
		KeepFiles:       true,
		KeepDays:        30,
	}

	if err := live.Save(want); err != nil {
		t.Fatalf("Live.Save() error = %v", err)
	}

	gotLive := live.Get()
	if !reflect.DeepEqual(gotLive, want) {
		t.Fatalf("Live.Get() = %+v, want %+v", gotLive, want)
	}

	// Mutating returned slices must not alter Live's stored state.
	gotLive.Administrators[0] = "tampered"
	gotLive.Blocked[0] = "tampered"
	if gotAfter := live.Get(); gotAfter.Administrators[0] != "maria" || gotAfter.Blocked[0] != "guest" {
		t.Fatalf("Live.Get() shared underlying slice: %+v", gotAfter)
	}

	gotDisk, err := Load(path)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if !reflect.DeepEqual(gotDisk, want) {
		t.Fatalf("Load() = %+v, want %+v", gotDisk, want)
	}

	if runtime.GOOS != "windows" {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatalf("Stat(%s) error = %v", path, err)
		}
		if mode := info.Mode().Perm(); mode != 0o600 {
			t.Fatalf("file mode = %#o, want 0600", mode)
		}
	}
}

func TestApplyInitial(t *testing.T) {
	var empty Settings
	if !empty.ApplyInitial() {
		t.Fatalf("ApplyInitial() on empty Settings = false, want true")
	}
	if empty.StationPassword != InitialPassword || empty.AdminPassword != InitialPassword {
		t.Fatalf("ApplyInitial() passwords = (%q, %q), want (%q, %q)", empty.StationPassword, empty.AdminPassword, InitialPassword, InitialPassword)
	}

	partial := Settings{StationPassword: "custom-station"}
	if !partial.ApplyInitial() {
		t.Fatalf("ApplyInitial() on partial Settings = false, want true")
	}
	if partial.StationPassword != "custom-station" || partial.AdminPassword != InitialPassword {
		t.Fatalf("partial passwords = (%q, %q)", partial.StationPassword, partial.AdminPassword)
	}

	both := Settings{StationPassword: "a", AdminPassword: "b"}
	if both.ApplyInitial() {
		t.Fatalf("ApplyInitial() with existing passwords = true, want false")
	}
	if both.StationPassword != "a" || both.AdminPassword != "b" {
		t.Fatalf("existing passwords altered: (%q, %q)", both.StationPassword, both.AdminPassword)
	}
}

func TestPageURL(t *testing.T) {
	tests := []struct {
		addr string
		want string
	}{
		{addr: "127.0.0.1:8080", want: "http://127.0.0.1:8080"},
		{addr: ":8081", want: "http://127.0.0.1:8081"},
		{addr: "0.0.0.0:8080", want: "http://127.0.0.1:8080"},
		{addr: "[::]:8080", want: "http://127.0.0.1:8080"},
		{addr: "[::1]:8080", want: "http://[::1]:8080"},
		{addr: "10.0.0.5:8081", want: "http://10.0.0.5:8081"},
		{addr: "https://print.school.edu/", want: "https://print.school.edu"},
		{addr: "", want: ""},
	}

	for _, tc := range tests {
		if got := PageURL(tc.addr); got != tc.want {
			t.Fatalf("PageURL(%q) = %q, want %q", tc.addr, got, tc.want)
		}
	}
}

func TestLoadMissing(t *testing.T) {
	path := filepath.Join(t.TempDir(), "does-not-exist.json")

	got, err := Load(path)
	if err != nil {
		t.Fatalf("Load(missing) error = %v", err)
	}
	if !reflect.DeepEqual(got, Settings{}) {
		t.Fatalf("Load(missing) = %+v, want zero Settings", got)
	}

	live, err := Open(path)
	if err != nil {
		t.Fatalf("Open(missing) error = %v", err)
	}
	if !reflect.DeepEqual(live.Get(), Settings{}) {
		t.Fatalf("Open(missing).Get() = %+v, want zero Settings", live.Get())
	}
}
