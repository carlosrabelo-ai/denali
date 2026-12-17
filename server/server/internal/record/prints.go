package record

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/carlosrabelo/denali/server/server/internal/account"
)

const maxPrintLineBytes = 1 << 20

// Print represents one forwarded job recorded in denali-prints.jsonl.
type Print struct {
	At       time.Time `json:"at"`
	User     string    `json:"user"`
	Machine  string    `json:"machine,omitempty"`
	Document string    `json:"document"`
	Pages    uint32    `json:"pages"`
	Printer  string    `json:"printer"`
	File     string    `json:"file,omitempty"`
}

// Prints manages an append-only JSONL print log backed by an in-memory slice.
type Prints struct {
	mu    sync.RWMutex
	path  string
	items []Print
}

// OpenPrints loads existing print records from path, or starts empty if absent.
func OpenPrints(path string) (*Prints, error) {
	store := &Prints{path: path}

	f, err := os.Open(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return store, nil
		}
		return nil, err
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 64*1024), maxPrintLineBytes)
	for scanner.Scan() {
		line := bytes.TrimSpace(scanner.Bytes())
		if len(line) == 0 {
			continue
		}
		var item Print
		if err := json.Unmarshal(line, &item); err != nil {
			return nil, err
		}
		store.items = append(store.items, item)
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return store, nil
}

// Add appends item to disk with mode 0600 and updates the in-memory log.
func (p *Prints) Add(item Print) error {
	if item.At.IsZero() {
		item.At = time.Now().UTC()
	}

	line, err := json.Marshal(item)
	if err != nil {
		return err
	}
	line = append(line, '\n')

	p.mu.Lock()
	defer p.mu.Unlock()

	if err := os.MkdirAll(filepath.Dir(p.path), 0o700); err != nil {
		return err
	}

	f, err := os.OpenFile(p.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	if _, err := f.Write(line); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Chmod(0o600); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}

	p.items = append(p.items, item)
	return nil
}

// List returns matching print records newest first.
func (p *Prints) List(user string, from, to time.Time) []Print {
	target := account.Name(user)

	p.mu.RLock()
	out := make([]Print, 0, len(p.items))
	for i := len(p.items) - 1; i >= 0; i-- {
		item := p.items[i]
		if target != "" && !strings.EqualFold(account.Name(item.User), target) {
			continue
		}
		if !from.IsZero() && item.At.Before(from) {
			continue
		}
		if !to.IsZero() && item.At.After(to) {
			continue
		}
		out = append(out, item)
	}
	p.mu.RUnlock()

	sort.SliceStable(out, func(i, j int) bool {
		return out[i].At.After(out[j].At)
	})
	return out
}

// Used returns the total pages printed by normalized user at or after start.
func (p *Prints) Used(user string, start time.Time) uint32 {
	target := account.Name(user)
	if target == "" {
		return 0
	}

	p.mu.RLock()
	defer p.mu.RUnlock()

	var total uint32
	for _, item := range p.items {
		if !strings.EqualFold(account.Name(item.User), target) {
			continue
		}
		if !start.IsZero() && item.At.Before(start) {
			continue
		}
		total += item.Pages
	}
	return total
}
