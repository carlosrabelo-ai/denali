package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestParseStartsTheTray(t *testing.T) {
	cfg, err := Parse(nil)
	if err != nil {
		t.Fatalf("Parse(nil) error: %v", err)
	}
	if cfg.Machine == "" {
		t.Fatal("Machine is empty")
	}
	if cfg.Interval != time.Minute {
		t.Fatalf("Interval = %v, want %v", cfg.Interval, time.Minute)
	}
	if cfg.Demo {
		t.Fatal("Demo = true, want false")
	}
}

func TestParseRejectsOptions(t *testing.T) {
	for _, arg := range []string{"--help", "--server", "foo"} {
		if _, err := Parse([]string{arg}); err == nil {
			t.Fatalf("Parse(%q) expected error, got nil", arg)
		}
	}
}

func TestParseDemo(t *testing.T) {
	root := t.TempDir()
	demoJSON := `{
  "accounts": [
    {"user": "direcao", "password": "", "enabled": false},
    {"user": "maria", "password": "secret", "enabled": true}
  ]
}`
	if err := os.WriteFile(filepath.Join(root, "demo.json"), []byte(demoJSON), 0o600); err != nil {
		t.Fatalf("write demo.json: %v", err)
	}
	nested := filepath.Join(root, "sub", "dir")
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
	if !cfg.Demo || !cfg.WiFi {
		t.Fatalf("Demo/WiFi = %v/%v, want true/true", cfg.Demo, cfg.WiFi)
	}
	if cfg.Server != "http://127.0.0.1:8080" {
		t.Fatalf("Server = %q, want %q", cfg.Server, "http://127.0.0.1:8080")
	}
	if cfg.User != "maria" || cfg.Password != "secret" {
		t.Fatalf("User/Password = %q/%q, want maria/secret", cfg.User, cfg.Password)
	}
}
