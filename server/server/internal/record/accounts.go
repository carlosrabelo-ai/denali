package record

import "time"

// Account describes one synchronized directory user.
type Account struct {
	User     string   `json:"user"`
	Display  string   `json:"display,omitempty"`
	Disabled bool     `json:"disabled,omitempty"`
	Groups   []string `json:"groups,omitempty"`
}

// AccountFile stores a snapshot of synchronized directory accounts.
type AccountFile struct {
	At       time.Time `json:"at"`
	Accounts []Account `json:"accounts"`
}

// LoadAccounts reads an AccountFile from path, returning an empty value if missing.
func LoadAccounts(path string) (AccountFile, error) {
	var file AccountFile
	if err := readJSON(path, &file); err != nil {
		return AccountFile{}, err
	}
	return file, nil
}

// SaveAccounts writes file atomically to path.
func SaveAccounts(path string, file AccountFile) error {
	return writeJSON(path, file)
}
