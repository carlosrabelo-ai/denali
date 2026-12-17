// Package panel implements client preferences, localization, and the desktop control panel.
package panel

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

// Prefs persists non-secret client preferences between launches.
type Prefs struct {
	Server string `json:"server"`
	User   string `json:"user"`
}

// DefaultPath returns the user configuration file path for saved client preferences.
func DefaultPath() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "denali", "denali-client.json")
}

func loadPrefs(path string) Prefs {
	if strings.TrimSpace(path) == "" {
		return Prefs{}
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return Prefs{}
	}
	var out Prefs
	if err := json.Unmarshal(raw, &out); err != nil {
		return Prefs{}
	}
	out.Server = strings.TrimSpace(out.Server)
	out.User = strings.TrimSpace(out.User)
	return out
}

func savePrefs(path string, p Prefs) error {
	if strings.TrimSpace(path) == "" {
		return nil
	}
	clean := Prefs{
		Server: strings.TrimSpace(p.Server),
		User:   strings.TrimSpace(p.User),
	}
	data, err := json.MarshalIndent(clean, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')

	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
