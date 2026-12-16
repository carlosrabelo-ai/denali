package config

import (
	"errors"
	"flag"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestParseStartsWithoutAPrinter(t *testing.T) {
	cfg, err := Parse(nil)
	if err != nil {
		t.Fatalf("Parse(nil) error: %v", err)
	}
	if cfg.Interval != time.Second {
		t.Fatalf("Interval = %v, want %v", cfg.Interval, time.Second)
	}
	if cfg.Service != "PrintControlAgent" {
		t.Fatalf("Service = %q, want %q", cfg.Service, "PrintControlAgent")
	}
	if cfg.Listen != "127.0.0.1:8080" {
		t.Fatalf("Listen = %q, want %q", cfg.Listen, "127.0.0.1:8080")
	}
	if cfg.Admin != "127.0.0.1:8081" {
		t.Fatalf("Admin = %q, want %q", cfg.Admin, "127.0.0.1:8081")
	}
	if cfg.Demo {
		t.Fatal("Demo = true, want false")
	}
}

func TestParseRejectsPrinterFlags(t *testing.T) {
	for _, flagName := range []string{"--virtual", "--real", "--printer"} {
		_, err := captureStderr(t, func() error {
			_, parseErr := Parse([]string{flagName, "HP"})
			return parseErr
		})
		if err == nil {
			t.Fatalf("Parse(%q) expected error, got nil", flagName)
		}
	}
}

func TestParse(t *testing.T) {
	cfg, err := Parse([]string{
		"--listen", "0.0.0.0:9080",
		"--admin", "127.0.0.1:9081",
		"--settings", "/tmp/custom-settings.json",
		"--interval", "2s",
		"--log", "-",
		"--service", "DenaliSvc",
	})
	if err != nil {
		t.Fatalf("Parse explicit flags error: %v", err)
	}
	if cfg.Listen != "0.0.0.0:9080" || cfg.Admin != "127.0.0.1:9081" {
		t.Fatalf("unexpected listen/admin: %q / %q", cfg.Listen, cfg.Admin)
	}
	if cfg.SettingsPath != "/tmp/custom-settings.json" || cfg.LogPath != "-" {
		t.Fatalf("unexpected settings/log: %q / %q", cfg.SettingsPath, cfg.LogPath)
	}
	if cfg.Interval != 2*time.Second || cfg.Service != "DenaliSvc" {
		t.Fatalf("unexpected interval/service: %v / %q", cfg.Interval, cfg.Service)
	}

	cases := []struct {
		name string
		args []string
	}{
		{name: "equal addresses", args: []string{"--listen", "127.0.0.1:8080", "--admin", "127.0.0.1:8080"}},
		{name: "zero interval", args: []string{"--interval", "0s"}},
		{name: "empty service", args: []string{"--service", ""}},
		{name: "bad listen", args: []string{"--listen", "not-a-host-port"}},
		{name: "positional arg", args: []string{"extra"}},
	}
	for _, tc := range cases {
		if _, err := Parse(tc.args); err == nil {
			t.Fatalf("%s: expected error, got nil", tc.name)
		}
	}
}

func TestParseDemoAlone(t *testing.T) {
	root := t.TempDir()
	demoFile := filepath.Join(root, "demo.json")
	if err := os.WriteFile(demoFile, []byte(`{"virtual":"Denali","real":"HP"}`), 0o600); err != nil {
		t.Fatalf("write demo.json: %v", err)
	}
	nested := filepath.Join(root, "a", "b")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatalf("mkdir nested: %v", err)
	}
	orig, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	t.Cleanup(func() { _ = os.Chdir(orig) })
	if err := os.Chdir(nested); err != nil {
		t.Fatalf("chdir: %v", err)
	}

	cfg, err := Parse([]string{"--demo"})
	if err != nil {
		t.Fatalf("Parse(--demo) error: %v", err)
	}
	if !cfg.Demo {
		t.Fatal("Demo = false, want true")
	}
	if cfg.DemoPath != demoFile {
		t.Fatalf("DemoPath = %q, want %q", cfg.DemoPath, demoFile)
	}
	wantDataDir := filepath.Join(root, "demo", "data")
	wantLogsDir := filepath.Join(root, "demo", "logs")
	if cfg.SettingsPath != filepath.Join(wantDataDir, "denali-settings.json") {
		t.Fatalf("SettingsPath = %q, want inside %q", cfg.SettingsPath, wantDataDir)
	}
	if cfg.LogPath != filepath.Join(wantLogsDir, "denali.log") {
		t.Fatalf("LogPath = %q, want inside %q", cfg.LogPath, wantLogsDir)
	}
}

func TestHelpOmitsDemoAndPrinters(t *testing.T) {
	var parseErr error
	out, err := captureStderr(t, func() error {
		_, parseErr = Parse([]string{"--help"})
		return nil
	})
	if err != nil {
		t.Fatalf("capture stderr: %v", err)
	}
	if !errors.Is(parseErr, flag.ErrHelp) {
		t.Fatalf("Parse(--help) err = %v, want flag.ErrHelp", parseErr)
	}
	for _, want := range []string{"--listen", "--admin", "--settings", "--interval", "--log", "--service"} {
		if !strings.Contains(out, want) {
			t.Fatalf("help output missing %q:\n%s", want, out)
		}
	}
	for _, forbidden := range []string{"demo", "virtual", "real"} {
		if strings.Contains(strings.ToLower(out), forbidden) {
			t.Fatalf("help output must omit %q:\n%s", forbidden, out)
		}
	}
}

func TestParseHelpIsFlagError(t *testing.T) {
	var parseErr error
	_, err := captureStderr(t, func() error {
		_, parseErr = Parse([]string{"--help"})
		return nil
	})
	if err != nil {
		t.Fatalf("capture stderr: %v", err)
	}
	if !errors.Is(parseErr, flag.ErrHelp) {
		t.Fatalf("Parse(--help) = %v, want flag.ErrHelp", parseErr)
	}
}

func captureStderr(t *testing.T, fn func() error) (string, error) {
	t.Helper()
	orig := os.Stderr
	r, w, err := os.Pipe()
	if err != nil {
		return "", err
	}
	os.Stderr = w
	defer func() { os.Stderr = orig }()

	fnErr := fn()
	_ = w.Close()
	data, readErr := io.ReadAll(r)
	_ = r.Close()
	if fnErr != nil {
		return string(data), fnErr
	}
	return string(data), readErr
}
