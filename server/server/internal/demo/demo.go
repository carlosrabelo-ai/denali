// Package demo loads the sample school fixture from demo.json.
package demo

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/carlosrabelo/denali/server/server/internal/job"
)

// Account is one sample teacher account.
type Account struct {
	User     string `json:"user"`
	Password string `json:"password"`
	Enabled  bool   `json:"enabled"`
	Display  string `json:"display"`
}

// Job is one sample print job.
type Job struct {
	ID       uint32 `json:"id"`
	User     string `json:"user"`
	Machine  string `json:"machine"`
	Document string `json:"document"`
	Pages    uint32 `json:"pages"`
	Spooling bool   `json:"spooling"`
}

// File is the sample school fixture described by demo.json.
type File struct {
	Virtual  string    `json:"virtual"`
	Real     string    `json:"real"`
	Accounts []Account `json:"accounts"`
	Jobs     []Job     `json:"jobs"`
}

// Find walks from dir up to the filesystem root looking for demo.json.
func Find(dir string) (string, error) {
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

// Load reads and parses a demo.json file.
func Load(path string) (File, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return File{}, err
	}
	var file File
	if err := json.Unmarshal(data, &file); err != nil {
		return File{}, fmt.Errorf("demo.json: %w", err)
	}
	return file, nil
}

// QueueJobs converts the fixture jobs into spooler jobs.
func (f File) QueueJobs() []job.Job {
	out := make([]job.Job, 0, len(f.Jobs))
	for _, item := range f.Jobs {
		status := job.StatusPaused
		if item.Spooling {
			status = job.StatusSpooling
		}
		out = append(out, job.Job{
			ID:         item.ID,
			User:       item.User,
			Machine:    item.Machine,
			Document:   item.Document,
			TotalPages: item.Pages,
			Status:     status,
		})
	}
	return out
}
