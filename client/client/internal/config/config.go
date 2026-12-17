// Package config reads how this workstation client starts.
// The client has no public options. --demo is hidden and signs the
// first enabled account from demo.json into the local demo server.
package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/carlosrabelo/denali/client/client/internal/register"
)

// Config holds how this workstation communicates with the Denali server.
type Config struct {
	// Server is the Denali base URL. Demo sets the local station.
	Server string
	// Machine is the hostname sent with session registration.
	Machine string
	// WiFi sends a username and password. Demo sets this.
	WiFi bool
	// User is the account name. Demo sets the example account.
	User string
	// Password is sent only for the LDAP bind and is not stored.
	Password string
	// Interval is how often this workstation renews its online session.
	Interval time.Duration
	// Report prints this account's usage and exits.
	Report bool
	// Demo signs into the local demo server.
	Demo bool
	// Ready runs after registration and after session re-authentication.
	Ready func(register.Client)
	// Notice runs asynchronously when newly held jobs are discovered.
	Notice func([]register.Hold)
}

// Parse reads args. An empty list uses default settings; --demo is the only accepted flag.
func Parse(args []string) (Config, error) {
	demoOn := false
	for _, arg := range args {
		switch arg {
		case "--demo", "-demo":
			demoOn = true
		default:
			return Config{}, fmt.Errorf("unexpected argument %q", arg)
		}
	}
	host, err := os.Hostname()
	if err != nil || strings.TrimSpace(host) == "" {
		return Config{}, fmt.Errorf("machine name: %w", err)
	}
	cfg := Config{Machine: host, Interval: time.Minute, Demo: demoOn}
	if !demoOn {
		return cfg, nil
	}
	path, err := findDemo("")
	if err != nil {
		return Config{}, err
	}
	user, password, err := demoAccount(path)
	if err != nil {
		return Config{}, err
	}
	cfg.Server = "http://127.0.0.1:8080"
	cfg.User = user
	cfg.Password = password
	cfg.WiFi = true
	return cfg, nil
}

func findDemo(dir string) (string, error) {
	if dir == "" {
		var err error
		dir, err = os.Getwd()
		if err != nil {
			return "", err
		}
	}
	var tried []string
	for {
		candidate := filepath.Join(dir, "demo.json")
		tried = append(tried, candidate)
		info, err := os.Stat(candidate)
		if err == nil && !info.IsDir() {
			return candidate, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("demo.json not found; looked in %s", strings.Join(tried, ", "))
		}
		dir = parent
	}
}

func demoAccount(path string) (string, string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", "", err
	}
	var file struct {
		Accounts []struct {
			User     string `json:"user"`
			Password string `json:"password"`
			Enabled  bool   `json:"enabled"`
		} `json:"accounts"`
	}
	if err := json.Unmarshal(data, &file); err != nil {
		return "", "", fmt.Errorf("demo.json: %w", err)
	}
	for _, item := range file.Accounts {
		if item.Enabled && strings.TrimSpace(item.User) != "" && item.Password != "" {
			return item.User, item.Password, nil
		}
	}
	return "", "", fmt.Errorf("demo.json has no enabled account")
}
