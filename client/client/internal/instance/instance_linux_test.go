//go:build linux

package instance

import (
	"bufio"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestSecondLaunchOpensTheRunningClient(t *testing.T) {
	sock := filepath.Join(t.TempDir(), "bus")
	cmd := exec.Command(
		"dbus-daemon",
		"--session",
		"--nofork",
		"--nopidfile",
		"--address=unix:path="+sock,
		"--print-address=1",
	)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatalf("StdoutPipe() error = %v", err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatalf("start dbus-daemon: %v", err)
	}
	t.Cleanup(func() {
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		_ = cmd.Wait()
	})

	addr, err := bufio.NewReader(stdout).ReadString('\n')
	if err != nil {
		t.Fatalf("read dbus address: %v", err)
	}
	addr = strings.TrimSpace(addr)
	if addr == "" {
		t.Fatal("dbus-daemon printed an empty address")
	}
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", addr)

	opened := make(chan struct{})
	var openOnce sync.Once
	release1, already1, err := Acquire(func() {
		openOnce.Do(func() {
			close(opened)
		})
	})
	if err != nil {
		t.Fatalf("first Acquire() error = %v", err)
	}
	if already1 || release1 == nil {
		t.Fatalf("first Acquire() = (already=%v, release=%v), want (false, non-nil)", already1, release1 != nil)
	}
	defer release1()

	release2, already2, err := Acquire(nil)
	if err != nil {
		t.Fatalf("second Acquire() error = %v", err)
	}
	if !already2 || release2 != nil {
		t.Fatalf("second Acquire() = (already=%v, release=%v), want (true, nil)", already2, release2 != nil)
	}

	select {
	case <-opened:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for second launch to invoke Open")
	}

	release1()

	release3, already3, err := Acquire(nil)
	if err != nil {
		t.Fatalf("third Acquire() error = %v", err)
	}
	if already3 || release3 == nil {
		t.Fatalf("third Acquire() after release = (already=%v, release=%v), want (false, non-nil)", already3, release3 != nil)
	}
	release3()
}
