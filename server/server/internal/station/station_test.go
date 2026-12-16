package station

import (
	"bytes"
	"context"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/carlosrabelo/denali/server/server/internal/config"
	"github.com/carlosrabelo/denali/server/server/internal/demo"
	"github.com/carlosrabelo/denali/server/server/internal/settings"
)

func TestRunDemoWritesSettingsAndLogsHeld(t *testing.T) {
	demoPath, err := demo.Find("")
	if err != nil {
		t.Fatalf("demo.Find() error = %v", err)
	}

	settingsPath := filepath.Join(t.TempDir(), "denali-settings.json")

	var buf bytes.Buffer
	log.SetOutput(&buf)
	t.Cleanup(func() {
		log.SetOutput(os.Stderr)
	})

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	cfg := config.Config{
		Interval:     20 * time.Millisecond,
		SettingsPath: settingsPath,
		Demo:         true,
		DemoPath:     demoPath,
	}
	if err := Run(ctx, cfg); err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	saved, err := settings.Load(settingsPath)
	if err != nil {
		t.Fatalf("settings.Load() error = %v", err)
	}
	if saved.StationPassword != settings.InitialPassword || saved.AdminPassword != settings.InitialPassword {
		t.Fatalf("saved passwords = (%q, %q), want %q", saved.StationPassword, saved.AdminPassword, settings.InitialPassword)
	}
	if saved.Virtual != "Denali" || saved.Real != "HP-Sala1" {
		t.Fatalf("saved printers = (%q, %q), want (Denali, HP-Sala1)", saved.Virtual, saved.Real)
	}

	if runtime.GOOS != "windows" {
		info, err := os.Stat(settingsPath)
		if err != nil {
			t.Fatalf("Stat(%s) error = %v", settingsPath, err)
		}
		if mode := info.Mode().Perm(); mode != 0o600 {
			t.Fatalf("settings file mode = %#o, want 0600", mode)
		}
	}

	logs := buf.String()
	for _, want := range []string{
		"watching queue Denali",
		"[HELD] JobID: 1042",
		"[HELD] JobID: 1043",
	} {
		if !strings.Contains(logs, want) {
			t.Fatalf("logs missing %q:\n%s", want, logs)
		}
	}
	if strings.Contains(logs, "[HELD] JobID: 1044") {
		t.Fatalf("logs unexpectedly held spooling job 1044:\n%s", logs)
	}
}
