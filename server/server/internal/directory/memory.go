package directory

import (
	"context"
	"crypto/subtle"
	"strings"
	"sync"

	"github.com/carlosrabelo/denali/server/server/internal/account"
)

// Memory is an in-memory Directory implementation for tests and demo mode.
type Memory struct {
	mu        sync.RWMutex
	accounts  map[string]Account
	passwords map[string]string
}

// Demo returns an in-memory directory populated with the demo school fixture accounts.
func Demo() *Memory {
	return FromAccounts(
		[]Account{
			{User: "maria", Display: "Maria", Disabled: false},
			{User: "joao.souza", Display: "Joao Souza", Disabled: false},
			{User: "direcao", Display: "Direcao", Disabled: true},
		},
		map[string]string{
			"maria":      "maria",
			"joao.souza": "joao",
		},
	)
}

// FromAccounts creates a Memory directory populated with items and passwords.
func FromAccounts(items []Account, passwords map[string]string) *Memory {
	m := &Memory{
		accounts:  make(map[string]Account, len(items)),
		passwords: make(map[string]string, len(passwords)),
	}
	for _, item := range items {
		name := account.Name(item.User)
		if name == "" {
			continue
		}
		key := strings.ToLower(name)
		m.accounts[key] = Account{
			User:     name,
			Display:  strings.TrimSpace(item.Display),
			Disabled: item.Disabled,
			Groups:   copyStrings(item.Groups),
		}
	}
	for user, pass := range passwords {
		name := account.Name(user)
		if name == "" {
			continue
		}
		m.passwords[strings.ToLower(name)] = pass
	}
	return m
}

// Accounts creates a Memory directory from enabled user names and password mappings.
func Accounts(enabled []string, passwords map[string]string) *Memory {
	items := make([]Account, 0, len(enabled)+len(passwords))
	seen := make(map[string]struct{}, len(enabled))
	for _, user := range enabled {
		name := account.Name(user)
		if name == "" {
			continue
		}
		key := strings.ToLower(name)
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		items = append(items, Account{
			User:     name,
			Display:  name,
			Disabled: false,
		})
	}
	for user := range passwords {
		name := account.Name(user)
		if name == "" {
			continue
		}
		key := strings.ToLower(name)
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		items = append(items, Account{
			User:     name,
			Display:  name,
			Disabled: true,
		})
	}
	return FromAccounts(items, passwords)
}

// Enabled reports whether user exists and is enabled in the directory.
func (m *Memory) Enabled(ctx context.Context, user string) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	key := strings.ToLower(account.Name(user))
	if key == "" {
		return false, nil
	}

	m.mu.RLock()
	defer m.mu.RUnlock()

	item, ok := m.accounts[key]
	return ok && !item.Disabled, nil
}

// Authenticate verifies user credentials against the in-memory directory.
func (m *Memory) Authenticate(ctx context.Context, user, password string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	key := strings.ToLower(account.Name(user))
	if key == "" || strings.TrimSpace(password) == "" {
		return ErrCredentialsRefused
	}

	m.mu.RLock()
	item, ok := m.accounts[key]
	want, hasPass := m.passwords[key]
	m.mu.RUnlock()

	if !ok || item.Disabled || !hasPass || want == "" {
		return ErrCredentialsRefused
	}
	if subtle.ConstantTimeCompare([]byte(want), []byte(password)) != 1 {
		return ErrCredentialsRefused
	}
	return nil
}

// Ping reports that the in-memory directory is reachable.
func (m *Memory) Ping(ctx context.Context) error {
	return ctx.Err()
}

// Sync returns all stored accounts, appending group when non-empty.
func (m *Memory) Sync(ctx context.Context, group string) ([]Account, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	m.mu.RLock()
	out := make([]Account, 0, len(m.accounts))
	for _, item := range m.accounts {
		out = append(out, Account{
			User:     item.User,
			Display:  item.Display,
			Disabled: item.Disabled,
			Groups:   copyStrings(item.Groups),
		})
	}
	m.mu.RUnlock()

	sortAccounts(out)
	if strings.TrimSpace(group) != "" {
		out = WithGroup(out, group)
	}
	return out, nil
}
