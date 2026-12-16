// Package account normalizes and matches directory account names.
package account

import "strings"

// Name extracts the bare sAMAccountName from DOMAIN\user or user@domain forms.
func Name(user string) string {
	s := strings.TrimSpace(user)
	if idx := strings.LastIndexByte(s, '\\'); idx >= 0 {
		s = s[idx+1:]
	}
	if idx := strings.IndexByte(s, '@'); idx >= 0 {
		s = s[:idx]
	}
	return strings.TrimSpace(s)
}

// Listed reports whether user matches any entry in names case-insensitively
// after normalization.
func Listed(names []string, user string) bool {
	target := Name(user)
	if target == "" {
		return false
	}
	for _, item := range names {
		cand := Name(item)
		if cand != "" && strings.EqualFold(cand, target) {
			return true
		}
	}
	return false
}
