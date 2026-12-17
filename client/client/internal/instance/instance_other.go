//go:build !linux && !windows

// Package instance coordinates single-instance activation per user session.
package instance

// Acquire is a no-op on platforms without session-bus or tray-window single-instance support.
func Acquire(func()) (release func(), already bool, err error) {
	return nil, false, nil
}

// PublishWindow is a no-op on unsupported platforms.
func PublishWindow(uintptr) {}

// ClearWindow is a no-op on unsupported platforms.
func ClearWindow() {}
