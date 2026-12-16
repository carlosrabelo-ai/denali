package station

import (
	"bytes"
	"context"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/carlosrabelo/denali/server/server/internal/config"
	"github.com/carlosrabelo/denali/server/server/internal/demo"
	"github.com/carlosrabelo/denali/server/server/internal/settings"
)

type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func freeLocalAddr(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("net.Listen() error = %v", err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()
	return addr
}

func extractCSRF(t *testing.T, html string) string {
	t.Helper()
	const marker = `name="csrf" value="`
	idx := strings.Index(html, marker)
	if idx < 0 {
		t.Fatalf("csrf input not found in html:\n%s", html)
	}
	rest := html[idx+len(marker):]
	end := strings.IndexByte(rest, '"')
	if end < 0 {
		t.Fatalf("unterminated csrf value")
	}
	return rest[:end]
}

func TestRunDemoWritesSettingsAndLogsHeld(t *testing.T) {
	demoPath, err := demo.Find("")
	if err != nil {
		t.Fatalf("demo.Find() error = %v", err)
	}

	settingsPath := filepath.Join(t.TempDir(), "denali-settings.json")

	var buf syncBuffer
	log.SetOutput(&buf)
	t.Cleanup(func() {
		log.SetOutput(os.Stderr)
	})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	cfg := config.Config{
		Interval:     20 * time.Millisecond,
		SettingsPath: settingsPath,
		Demo:         true,
		DemoPath:     demoPath,
	}
	runErr := make(chan error, 1)
	go func() {
		runErr <- Run(ctx, cfg)
	}()

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if strings.Contains(buf.String(), "[HELD] JobID: 1043") {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	cancel()

	select {
	case err := <-runErr:
		if err != nil {
			t.Fatalf("Run() error = %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Run() did not exit after cancel")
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

func TestRunDemoServesReleaseStation(t *testing.T) {
	demoPath, err := demo.Find("")
	if err != nil {
		t.Fatalf("demo.Find() error = %v", err)
	}

	addr := freeLocalAddr(t)
	baseURL := "http://" + addr
	settingsPath := filepath.Join(t.TempDir(), "denali-settings.json")

	var buf syncBuffer
	log.SetOutput(&buf)
	t.Cleanup(func() {
		log.SetOutput(os.Stderr)
	})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	runErr := make(chan error, 1)
	go func() {
		runErr <- Run(ctx, config.Config{
			Interval:     20 * time.Millisecond,
			Listen:       addr,
			SettingsPath: settingsPath,
			Demo:         true,
			DemoPath:     demoPath,
		})
	}()

	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatalf("cookiejar.New() error = %v", err)
	}
	client := &http.Client{
		Jar: jar,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}

	var loginHTML string
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		resp, err := client.Get(baseURL + "/login")
		if err == nil {
			raw, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				loginHTML = string(raw)
				break
			}
		}
		time.Sleep(15 * time.Millisecond)
	}
	if loginHTML == "" {
		t.Fatalf("station did not become ready at %s", baseURL)
	}

	csrf := extractCSRF(t, loginHTML)
	resp, err := client.PostForm(baseURL+"/login", url.Values{
		"csrf":     {csrf},
		"password": {settings.InitialPassword},
	})
	if err != nil {
		t.Fatalf("POST /login error = %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/" {
		t.Fatalf("POST /login = (%d, %q), want 303 /", resp.StatusCode, resp.Header.Get("Location"))
	}

	var homeBody string
	for time.Now().Before(deadline) {
		resp, err = client.Get(baseURL + "/")
		if err != nil {
			t.Fatalf("GET / error = %v", err)
		}
		raw, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		homeBody = string(raw)
		if strings.Contains(homeBody, "oficio.pdf") && strings.Contains(homeBody, "lista-chamada.xlsx") {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if !strings.Contains(homeBody, "oficio.pdf") || !strings.Contains(homeBody, "lista-chamada.xlsx") {
		t.Fatalf("home page did not list demo held jobs:\n%s", homeBody)
	}
	csrf = extractCSRF(t, homeBody)

	resp, err = client.PostForm(baseURL+"/release", url.Values{
		"csrf": {csrf},
		"id":   {"1042"},
	})
	if err != nil {
		t.Fatalf("POST /release error = %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/?ok=released" {
		t.Fatalf("POST /release = (%d, %q), want 303 /?ok=released", resp.StatusCode, resp.Header.Get("Location"))
	}

	resp, err = client.PostForm(baseURL+"/cancel", url.Values{
		"csrf": {csrf},
		"id":   {"1043"},
	})
	if err != nil {
		t.Fatalf("POST /cancel error = %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/?ok=cancelled" {
		t.Fatalf("POST /cancel = (%d, %q), want 303 /?ok=cancelled", resp.StatusCode, resp.Header.Get("Location"))
	}

	resp, err = client.Get(baseURL + "/")
	if err != nil {
		t.Fatalf("GET / after actions error = %v", err)
	}
	raw, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	afterBody := string(raw)
	for _, want := range []string{"Forwarded", "Cancelled", "oficio.pdf", "lista-chamada.xlsx"} {
		if !strings.Contains(afterBody, want) {
			t.Fatalf("updated home HTML missing %q:\n%s", want, afterBody)
		}
	}

	cancel()
	select {
	case err := <-runErr:
		if err != nil {
			t.Fatalf("Run() exit error = %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Run() did not shut down cleanly after cancel")
	}

	if logs := buf.String(); !strings.Contains(logs, "[FORWARDED] JobID: 1042") {
		t.Fatalf("logs missing forwarded entry for 1042:\n%s", logs)
	}
}
