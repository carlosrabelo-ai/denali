package directory

import (
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/carlosrabelo/denali/server/server/internal/account"
)

// Status describes the latest state of the synchronized directory book.
type Status struct {
	Synced  bool
	At      time.Time
	Count   int
	Enabled int
	Failure string
}

// Book keeps the latest synchronized directory snapshot in memory.
type Book struct {
	mu      sync.RWMutex
	byUser  map[string]Account
	synced  bool
	at      time.Time
	enabled int
	failure string
}

// NewBook returns an empty, unsynchronized directory book.
func NewBook() *Book {
	return &Book{
		byUser: make(map[string]Account),
	}
}

// Replace stores a fresh snapshot of synced accounts and clears any prior failure.
func (b *Book) Replace(items []Account, at time.Time) {
	next := make(map[string]Account, len(items))
	for _, item := range items {
		name := account.Name(item.User)
		if name == "" {
			continue
		}
		key := strings.ToLower(name)
		next[key] = Account{
			User:     name,
			Display:  strings.TrimSpace(item.Display),
			Disabled: item.Disabled,
			Groups:   copyStrings(item.Groups),
		}
	}

	enabled := 0
	for _, acc := range next {
		if !acc.Disabled {
			enabled++
		}
	}

	b.mu.Lock()
	defer b.mu.Unlock()

	b.byUser = next
	b.at = at
	b.synced = true
	b.enabled = enabled
	b.failure = ""
}

// Fail records err while preserving the previously synchronized account snapshot.
func (b *Book) Fail(err error) {
	if err == nil {
		return
	}

	b.mu.Lock()
	defer b.mu.Unlock()

	b.failure = err.Error()
}

// Allow reports whether user is permitted by the synced book and returns the denial tag if not.
func (b *Book) Allow(user string) (bool, string) {
	b.mu.RLock()
	defer b.mu.RUnlock()

	if !b.synced {
		return false, "unsynced"
	}
	key := strings.ToLower(account.Name(user))
	if key == "" {
		return false, "missing"
	}
	item, ok := b.byUser[key]
	if !ok {
		return false, "missing"
	}
	if item.Disabled {
		return false, "disabled"
	}
	return true, ""
}

// Groups returns a copy of the synced group labels for user.
func (b *Book) Groups(user string) []string {
	b.mu.RLock()
	defer b.mu.RUnlock()

	key := strings.ToLower(account.Name(user))
	if key == "" {
		return nil
	}
	item, ok := b.byUser[key]
	if !ok {
		return nil
	}
	return copyStrings(item.Groups)
}

// Status returns a snapshot of the current synchronization status.
func (b *Book) Status() Status {
	b.mu.RLock()
	defer b.mu.RUnlock()

	return Status{
		Synced:  b.synced,
		At:      b.at,
		Count:   len(b.byUser),
		Enabled: b.enabled,
		Failure: b.failure,
	}
}

// Accounts returns a defensive copy of all synced accounts sorted by User.
func (b *Book) Accounts() []Account {
	b.mu.RLock()
	defer b.mu.RUnlock()

	out := make([]Account, 0, len(b.byUser))
	for _, item := range b.byUser {
		out = append(out, Account{
			User:     item.User,
			Display:  item.Display,
			Disabled: item.Disabled,
			Groups:   copyStrings(item.Groups),
		})
	}
	sortAccounts(out)
	return out
}

func copyStrings(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	out := make([]string, len(in))
	copy(out, in)
	return out
}

func sortAccounts(items []Account) {
	sort.Slice(items, func(i, j int) bool {
		li := strings.ToLower(items[i].User)
		lj := strings.ToLower(items[j].User)
		if li != lj {
			return li < lj
		}
		return items[i].User < items[j].User
	})
}
