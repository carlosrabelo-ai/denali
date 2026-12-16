// Package stamp formats timestamps according to the configured date layout.
package stamp

import (
	"strings"
	"time"
)

// Key normalizes raw to one of the supported layout keys: iso, dmy, or mdy.
func Key(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "dmy":
		return "dmy"
	case "mdy":
		return "mdy"
	default:
		return "iso"
	}
}

// Layout returns the Go time layout string corresponding to key.
func Layout(key string) string {
	switch Key(key) {
	case "dmy":
		return "02/01/2006 15:04"
	case "mdy":
		return "01/02/2006 15:04"
	default:
		return "2006-01-02 15:04"
	}
}

// Format formats t using the layout identified by key, or returns "" for zero
// timestamps.
func Format(key string, t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Format(Layout(key))
}
