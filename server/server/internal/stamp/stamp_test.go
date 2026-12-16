package stamp

import (
	"testing"
	"time"
)

func TestFormat(t *testing.T) {
	ts := time.Date(2026, time.April, 23, 14, 5, 0, 0, time.UTC)

	tests := []struct {
		name string
		key  string
		at   time.Time
		want string
	}{
		{name: "iso", key: "iso", at: ts, want: "2026-04-23 14:05"},
		{name: "dmy", key: "dmy", at: ts, want: "23/04/2026 14:05"},
		{name: "mdy", key: "mdy", at: ts, want: "04/23/2026 14:05"},
		{name: "normalized", key: " DMY ", at: ts, want: "23/04/2026 14:05"},
		{name: "fallback", key: "unknown", at: ts, want: "2026-04-23 14:05"},
		{name: "empty key", key: "", at: ts, want: "2026-04-23 14:05"},
		{name: "zero time", key: "iso", at: time.Time{}, want: ""},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := Format(tc.key, tc.at); got != tc.want {
				t.Fatalf("Format(%q, %v) = %q, want %q", tc.key, tc.at, got, tc.want)
			}
		})
	}
}
