//go:build linux

// Package instance coordinates single-instance activation per user session.
package instance

import (
	"sync"

	"github.com/godbus/dbus/v5"
)

const (
	busName      = "org.denali.Client"
	busPath      = dbus.ObjectPath("/org/denali/Client")
	busInterface = "org.denali.Client"
)

type target struct {
	open func()
}

// Open activates the running client window when invoked over D-Bus.
func (t target) Open() *dbus.Error {
	if t.open != nil {
		go t.open()
	}
	return nil
}

// Acquire claims the per-session single-instance name or signals the active instance to open.
func Acquire(open func()) (release func(), already bool, err error) {
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return nil, false, err
	}

	if err := conn.Export(target{open: open}, busPath, busInterface); err != nil {
		_ = conn.Close()
		return nil, false, err
	}

	reply, err := conn.RequestName(busName, dbus.NameFlagDoNotQueue)
	if err != nil {
		_ = conn.Close()
		return nil, false, err
	}
	if reply != dbus.RequestNameReplyPrimaryOwner {
		_ = conn.Object(busName, busPath).Call(busInterface+".Open", 0).Err
		_ = conn.Close()
		return nil, true, nil
	}

	var once sync.Once
	return func() {
		once.Do(func() {
			_, _ = conn.ReleaseName(busName)
			_ = conn.Close()
		})
	}, false, nil
}

// PublishWindow records the active window handle on platforms that signal via window messages.
func PublishWindow(uintptr) {}

// ClearWindow removes any stored window handle created by PublishWindow.
func ClearWindow() {}
