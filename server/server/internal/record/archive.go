package record

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"
)

var errInvalidArchiveName = errors.New("invalid archive file name")

func validArchiveName(name string) bool {
	if name == "" || name == "." || name == ".." {
		return false
	}
	if strings.ContainsAny(name, "/\\") {
		return false
	}
	return filepath.Base(name) == name
}

// SaveFile writes retained spool bytes to dir/name with directory 0700 and file 0600.
func SaveFile(dir, name string, data []byte) error {
	if strings.TrimSpace(dir) == "" || !validArchiveName(name) {
		return errInvalidArchiveName
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}

	target := filepath.Join(dir, name)
	if err := os.WriteFile(target, data, 0o600); err != nil {
		return err
	}
	return os.Chmod(target, 0o600)
}

// Sweep deletes regular files under dir modified before now minus days.
func Sweep(dir string, days int, now time.Time) error {
	if days <= 0 || strings.TrimSpace(dir) == "" {
		return nil
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}

	cutoff := now.AddDate(0, 0, -days)
	for _, entry := range entries {
		info, infoErr := entry.Info()
		if infoErr != nil || !info.Mode().IsRegular() {
			continue
		}
		if info.ModTime().Before(cutoff) {
			if rmErr := os.Remove(filepath.Join(dir, entry.Name())); rmErr != nil && !errors.Is(rmErr, os.ErrNotExist) {
				return rmErr
			}
		}
	}
	return nil
}

// OpenFile opens an archived spool file inside dir, rejecting any path traversal.
func OpenFile(dir, name string) (*os.File, error) {
	if strings.TrimSpace(dir) == "" || !validArchiveName(name) {
		return nil, errInvalidArchiveName
	}

	f, err := os.Open(filepath.Join(dir, name))
	if err != nil {
		return nil, err
	}
	info, statErr := f.Stat()
	if statErr != nil {
		_ = f.Close()
		return nil, statErr
	}
	if !info.Mode().IsRegular() {
		_ = f.Close()
		return nil, errInvalidArchiveName
	}
	return f, nil
}
