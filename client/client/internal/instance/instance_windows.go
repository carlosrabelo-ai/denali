//go:build windows

// Package instance coordinates single-instance activation per user session.
package instance

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/sys/windows"
)

const (
	mutexName    = `Local\DenaliClient`
	wmTray       = 0x8000 + 1
	wmLButtonUp  = 0x0202
	pollAttempts = 20
	pollDelay    = 50 * time.Millisecond
)

var (
	user32           = windows.NewLazySystemDLL("user32.dll")
	procPostMessageW = user32.NewProc("PostMessageW")
)

// Acquire claims the per-session mutex or signals the running tray window to open.
func Acquire(_ func()) (release func(), already bool, err error) {
	namePtr, err := windows.UTF16PtrFromString(mutexName)
	if err != nil {
		return nil, false, err
	}

	handle, err := windows.CreateMutex(nil, false, namePtr)
	if errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		if handle != 0 {
			_ = windows.CloseHandle(handle)
		}
		for i := 0; i < pollAttempts; i++ {
			if hwnd := readWindow(); hwnd != 0 {
				_, _, _ = procPostMessageW.Call(hwnd, wmTray, 0, wmLButtonUp)
				break
			}
			if i+1 < pollAttempts {
				time.Sleep(pollDelay)
			}
		}
		return nil, true, nil
	}
	if err != nil {
		return nil, false, err
	}

	var once sync.Once
	return func() {
		once.Do(func() {
			ClearWindow()
			_ = windows.CloseHandle(handle)
		})
	}, false, nil
}

// PublishWindow saves hwnd so a second launch can notify the running tray window.
func PublishWindow(hwnd uintptr) {
	if hwnd == 0 {
		return
	}
	path, err := windowPath()
	if err != nil {
		return
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return
	}
	_ = os.WriteFile(path, []byte(strconv.FormatUint(uint64(hwnd), 10)), 0o600)
}

// ClearWindow removes the stored tray window handle file.
func ClearWindow() {
	path, err := windowPath()
	if err != nil {
		return
	}
	_ = os.Remove(path)
}

func readWindow() uintptr {
	path, err := windowPath()
	if err != nil {
		return 0
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return 0
	}
	value, err := strconv.ParseUint(strings.TrimSpace(string(raw)), 10, 64)
	if err != nil {
		return 0
	}
	return uintptr(value)
}

func windowPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "denali", "tray-window"), nil
}
