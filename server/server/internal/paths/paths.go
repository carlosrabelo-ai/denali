// Package paths resolves where Denali stores configuration and data files.
package paths

import (
	"os"
	"path/filepath"
)

// Roots holds the configuration directory and the data directory.
type Roots struct {
	Config string
	Data   string
}

// Settings returns the path to the operator configuration file.
func (r Roots) Settings() string { return filepath.Join(r.Config, "denali-settings.json") }

// Accounts returns the path to the last directory sync snapshot.
func (r Roots) Accounts() string { return filepath.Join(r.Data, "denali-accounts.json") }

// Blocks returns the path to the blocked-account list.
func (r Roots) Blocks() string { return filepath.Join(r.Data, "denali-blocks.json") }

// Quotas returns the path to the page-limit rules file.
func (r Roots) Quotas() string { return filepath.Join(r.Data, "denali-quotas.json") }

// Prints returns the path to the append-only print log.
func (r Roots) Prints() string { return filepath.Join(r.Data, "denali-prints.jsonl") }

// Files returns the directory of retained spool byte files.
func (r Roots) Files() string { return filepath.Join(r.Data, "denali-archives") }

// Log returns the path to the server log file.
func (r Roots) Log() string { return filepath.Join(r.Data, "denali.log") }

// Ensure creates the configuration and data directories with mode 0700.
func (r Roots) Ensure() error {
	if err := os.MkdirAll(r.Config, 0o700); err != nil {
		return err
	}
	return os.MkdirAll(r.Data, 0o700)
}
