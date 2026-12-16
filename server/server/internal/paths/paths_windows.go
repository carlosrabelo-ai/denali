//go:build windows

package paths

import (
	"os"
	"path/filepath"
)

// Default keeps configuration and data files beside the executable on Windows.
func Default() Roots {
	dir := exeDir()
	return Roots{Config: dir, Data: dir}
}

func exeDir() string {
	exe, err := os.Executable()
	if err != nil {
		return "."
	}
	return filepath.Dir(exe)
}
