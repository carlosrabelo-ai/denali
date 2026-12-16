package logging

import (
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSetupAppendsToFile(t *testing.T) {
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	path := filepath.Join(t.TempDir(), "denali.log")

	c1, err := Setup(path)
	if err != nil {
		t.Fatalf("first Setup error: %v", err)
	}
	log.Print("first-line")
	if err := c1.Close(); err != nil {
		t.Fatalf("close first log: %v", err)
	}

	c2, err := Setup(path)
	if err != nil {
		t.Fatalf("second Setup error: %v", err)
	}
	log.Print("second-line")
	if err := c2.Close(); err != nil {
		t.Fatalf("close second log: %v", err)
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read log file: %v", err)
	}
	text := string(raw)
	if !strings.Contains(text, "first-line") || !strings.Contains(text, "second-line") {
		t.Fatalf("unexpected log contents:\n%s", text)
	}
}

func TestSetupStderrOnly(t *testing.T) {
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	dir := t.TempDir()
	orig, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	t.Cleanup(func() { _ = os.Chdir(orig) })
	if err := os.Chdir(dir); err != nil {
		t.Fatalf("chdir: %v", err)
	}

	for _, target := range []string{"-", ""} {
		closer, err := Setup(target)
		if err != nil {
			t.Fatalf("Setup(%q) error: %v", target, err)
		}
		if closer == nil {
			t.Fatalf("Setup(%q) returned nil closer", target)
		}
		if err := closer.Close(); err != nil {
			t.Fatalf("Setup(%q) close error: %v", target, err)
		}
	}

	if _, err := os.Stat(filepath.Join(dir, "-")); !os.IsNotExist(err) {
		t.Fatalf("Setup(\"-\") created unexpected file: %v", err)
	}
}

func TestSetupCreatesNestedParentDir(t *testing.T) {
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	path := filepath.Join(t.TempDir(), "nested", "logs", "denali.log")

	closer, err := Setup(path)
	if err != nil {
		t.Fatalf("Setup(%q) error: %v", path, err)
	}
	log.Print("nested-line")
	if err := closer.Close(); err != nil {
		t.Fatalf("Close error: %v", err)
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read nested log file: %v", err)
	}
	if !strings.Contains(string(raw), "nested-line") {
		t.Fatalf("unexpected log contents:\n%s", string(raw))
	}
}
