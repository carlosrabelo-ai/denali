package record

import (
	"errors"
	"sort"
	"strings"
	"sync"

	"github.com/carlosrabelo/denali/server/server/internal/account"
)

type blockFile struct {
	Blocked []string `json:"blocked"`
}

// Blocks manages the persisted set of blocked account names.
type Blocks struct {
	mu    sync.RWMutex
	path  string
	users []string
}

// OpenBlocks loads the block list from path, or starts empty if the file is absent.
func OpenBlocks(path string) (*Blocks, error) {
	var file blockFile
	if err := readJSON(path, &file); err != nil {
		return nil, err
	}
	return &Blocks{
		path:  path,
		users: normalizeBlockList(file.Blocked),
	}, nil
}

// List returns a sorted copy of blocked account names.
func (b *Blocks) List() []string {
	b.mu.RLock()
	defer b.mu.RUnlock()

	out := make([]string, len(b.users))
	copy(out, b.users)
	return out
}

// Has reports whether user is currently blocked.
func (b *Blocks) Has(user string) bool {
	b.mu.RLock()
	defer b.mu.RUnlock()

	return account.Listed(b.users, user)
}

// Add inserts user into the block list and persists it to disk.
func (b *Blocks) Add(user string) error {
	name := account.Name(user)
	if name == "" {
		return errors.New("account name is required")
	}

	b.mu.Lock()
	defer b.mu.Unlock()

	if account.Listed(b.users, name) {
		return nil
	}

	next := make([]string, len(b.users)+1)
	copy(next, b.users)
	next[len(b.users)] = name
	sortNames(next)

	if err := writeJSON(b.path, blockFile{Blocked: next}); err != nil {
		return err
	}
	b.users = next
	return nil
}

// Remove deletes user from the block list and persists the change to disk.
func (b *Blocks) Remove(user string) error {
	name := account.Name(user)
	if name == "" {
		return nil
	}

	b.mu.Lock()
	defer b.mu.Unlock()

	next := make([]string, 0, len(b.users))
	removed := false
	for _, existing := range b.users {
		if strings.EqualFold(existing, name) {
			removed = true
			continue
		}
		next = append(next, existing)
	}
	if !removed {
		return nil
	}

	if err := writeJSON(b.path, blockFile{Blocked: next}); err != nil {
		return err
	}
	b.users = next
	return nil
}

func normalizeBlockList(raw []string) []string {
	out := make([]string, 0, len(raw))
	for _, entry := range raw {
		name := account.Name(entry)
		if name == "" || account.Listed(out, name) {
			continue
		}
		out = append(out, name)
	}
	sortNames(out)
	return out
}

func sortNames(names []string) {
	sort.Slice(names, func(i, j int) bool {
		li := strings.ToLower(names[i])
		lj := strings.ToLower(names[j])
		if li != lj {
			return li < lj
		}
		return names[i] < names[j]
	})
}
