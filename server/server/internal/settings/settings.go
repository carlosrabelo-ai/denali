// Package settings persists server configuration in denali-settings.json.
package settings

import (
	"encoding/json"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// InitialPassword is assigned when persisted station or admin passwords are empty.
const InitialPassword = "denali"

// Settings holds persisted server configuration.
type Settings struct {
	Virtual         string   `json:"virtual,omitempty"`
	Real            string   `json:"real,omitempty"`
	Listen          string   `json:"listen,omitempty"`
	AdminListen     string   `json:"admin_listen,omitempty"`
	StationPassword string   `json:"station_password,omitempty"`
	AdminPassword   string   `json:"admin_password,omitempty"`
	Language        string   `json:"language,omitempty"`
	DateFormat      string   `json:"date_format,omitempty"`
	LDAPURL         string   `json:"ldap_url,omitempty"`
	LDAPBase        string   `json:"ldap_base,omitempty"`
	LDAPBind        string   `json:"ldap_bind,omitempty"`
	LDAPPassword    string   `json:"ldap_password,omitempty"`
	LDAPDomain      string   `json:"ldap_domain,omitempty"`
	LDAPGroup       string   `json:"ldap_group,omitempty"`
	SyncMinutes     int      `json:"sync_minutes,omitempty"`
	Administrators  []string `json:"administrators,omitempty"`
	Blocked         []string `json:"blocked,omitempty"`
	RecordPrints    bool     `json:"record_prints,omitempty"`
	KeepFiles       bool     `json:"keep_files,omitempty"`
	KeepDays        int      `json:"keep_days,omitempty"`
}

// ApplyInitial populates blank station and admin passwords with InitialPassword
// and reports whether either field changed.
func (s *Settings) ApplyInitial() bool {
	changed := false
	if s.StationPassword == "" {
		s.StationPassword = InitialPassword
		changed = true
	}
	if s.AdminPassword == "" {
		s.AdminPassword = InitialPassword
		changed = true
	}
	return changed
}

// PageURL builds a clean browser base URL for a listener address or URL string.
func PageURL(addr string) string {
	trimmed := strings.TrimSpace(addr)
	if trimmed == "" {
		return ""
	}
	if strings.HasPrefix(trimmed, "http://") || strings.HasPrefix(trimmed, "https://") {
		return strings.TrimRight(trimmed, "/")
	}
	host, port, err := net.SplitHostPort(trimmed)
	if err != nil {
		return "http://" + strings.TrimRight(trimmed, "/")
	}
	if host == "" || host == "0.0.0.0" || host == "::" {
		host = "127.0.0.1"
	}
	return "http://" + net.JoinHostPort(host, port)
}

// Load reads Settings from path, returning zero Settings when the file is missing
// or blank.
func Load(path string) (Settings, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return Settings{}, nil
		}
		return Settings{}, err
	}
	if strings.TrimSpace(string(data)) == "" {
		return Settings{}, nil
	}
	var out Settings
	if err := json.Unmarshal(data, &out); err != nil {
		return Settings{}, err
	}
	return out, nil
}

// Save atomically writes s as indented JSON with mode 0600.
func Save(path string, s Settings) error {
	dir := filepath.Dir(path)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return err
		}
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')

	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	if err := os.Chmod(tmp, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// Live provides synchronized in-memory access backed by a settings file on disk.
type Live struct {
	mu      sync.RWMutex
	path    string
	current Settings
}

// Open loads path (ignoring missing files) and wraps it in a Live store.
func Open(path string) (*Live, error) {
	s, err := Load(path)
	if err != nil {
		return nil, err
	}
	return &Live{
		path:    path,
		current: cloneSettings(s),
	}, nil
}

// Get returns a defensive copy of the current settings.
func (l *Live) Get() Settings {
	l.mu.RLock()
	defer l.mu.RUnlock()

	return cloneSettings(l.current)
}

// Save persists s to disk and updates the in-memory snapshot upon success.
func (l *Live) Save(s Settings) error {
	cloned := cloneSettings(s)

	l.mu.Lock()
	defer l.mu.Unlock()

	if err := Save(l.path, cloned); err != nil {
		return err
	}
	l.current = cloned
	return nil
}

func cloneSettings(s Settings) Settings {
	if s.Administrators != nil {
		s.Administrators = append([]string(nil), s.Administrators...)
	}
	if s.Blocked != nil {
		s.Blocked = append([]string(nil), s.Blocked...)
	}
	return s
}
