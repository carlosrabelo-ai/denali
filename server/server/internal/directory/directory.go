// Package directory defines directory account lookups, authentication, and sync.
package directory

import (
	"context"
	"errors"
)

var (
	// ErrUnavailable reports that no directory provider has been attached.
	ErrUnavailable = errors.New("directory unavailable")
	// ErrNotConfigured reports that LDAP connection settings have not been configured.
	ErrNotConfigured = errors.New("ldap is not configured")
	// ErrCredentialsRefused reports rejected directory authentication credentials.
	ErrCredentialsRefused = errors.New("credentials refused")
)

// Account represents a user entry retrieved from or synchronized with a directory.
type Account struct {
	User     string
	Display  string
	Disabled bool
	Groups   []string
}

// Directory provides account status, authentication, health check, and synchronization.
type Directory interface {
	Enabled(ctx context.Context, user string) (bool, error)
	Authenticate(ctx context.Context, user, password string) error
	Ping(ctx context.Context) error
	Sync(ctx context.Context, group string) ([]Account, error)
}
