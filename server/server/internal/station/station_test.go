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
	"github.com/carlosrabelo/denali/server/server/internal/record"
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

func newTestHTTPClient(t *testing.T) *http.Client {
	t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatalf("cookiejar.New() error = %v", err)
	}
	return &http.Client{
		Jar: jar,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

func waitForOK(t *testing.T, client *http.Client, targetURL string) string {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		resp, err := client.Get(targetURL)
		if err == nil {
			raw, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return string(raw)
			}
		}
		time.Sleep(15 * time.Millisecond)
	}
	t.Fatalf("endpoint %s did not return 200 OK", targetURL)
	return ""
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

func TestRunDemoAutoForwardsAndWritesSettings(t *testing.T) {
	demoPath, err := demo.Find("")
	if err != nil {
		t.Fatalf("demo.Find() error = %v", err)
	}

	tmpDir := t.TempDir()
	settingsPath := filepath.Join(tmpDir, "denali-settings.json")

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
		logs := buf.String()
		if strings.Contains(logs, "[FORWARDED] JobID: 1042") && strings.Contains(logs, "[FORWARDED] JobID: 1043") {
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

	accountsPath := filepath.Join(tmpDir, "denali-accounts.json")
	accountsRaw, err := os.ReadFile(accountsPath)
	if err != nil {
		t.Fatalf("ReadFile(%s) error = %v", accountsPath, err)
	}
	if strings.Contains(strings.ToLower(string(accountsRaw)), "password") {
		t.Fatalf("denali-accounts.json unexpectedly contains password field:\n%s", string(accountsRaw))
	}
	accountsFile, err := record.LoadAccounts(accountsPath)
	if err != nil {
		t.Fatalf("record.LoadAccounts() error = %v", err)
	}
	if accountsFile.At.IsZero() || len(accountsFile.Accounts) != 3 {
		t.Fatalf("unexpected synced accounts snapshot: %+v", accountsFile)
	}

	for _, pdfName := range []string{"1042-oficio.pdf", "1043-lista-chamada.xlsx.pdf"} {
		pdfRaw, err := os.ReadFile(filepath.Join(tmpDir, "pdf", pdfName))
		if err != nil {
			t.Fatalf("expected demo PDF %s: %v", pdfName, err)
		}
		if !strings.HasPrefix(string(pdfRaw), "%PDF-1.4") {
			t.Fatalf("demo PDF %s missing header: %q", pdfName, string(pdfRaw))
		}
	}

	logs := buf.String()
	for _, want := range []string{
		"watching queue Denali",
		"[FORWARDED] JobID: 1042",
		"[FORWARDED] JobID: 1043",
	} {
		if !strings.Contains(logs, want) {
			t.Fatalf("logs missing %q:\n%s", want, logs)
		}
	}
	for _, unwanted := range []string{"[HELD] JobID: 1044", "[FORWARDED] JobID: 1044"} {
		if strings.Contains(logs, unwanted) {
			t.Fatalf("logs unexpectedly processed spooling job 1044 (%s):\n%s", unwanted, logs)
		}
	}
}

func TestRunDemoServesReleaseStation(t *testing.T) {
	demoPath, err := demo.Find("")
	if err != nil {
		t.Fatalf("demo.Find() error = %v", err)
	}

	addr := freeLocalAddr(t)
	baseURL := "http://" + addr
	tmpDir := t.TempDir()
	settingsPath := filepath.Join(tmpDir, "denali-settings.json")
	if err := settings.Save(settingsPath, settings.Settings{
		Blocked:        []string{"maria", "joao.souza"},
		Administrators: []string{"maria"},
	}); err != nil {
		t.Fatalf("settings.Save() error = %v", err)
	}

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

	client := newTestHTTPClient(t)
	loginHTML := waitForOK(t, client, baseURL+"/login")
	csrf := extractCSRF(t, loginHTML)
	resp, err := client.PostForm(baseURL+"/login", url.Values{
		"csrf":     {csrf},
		"user":     {"maria"},
		"password": {"maria"},
	})
	if err != nil {
		t.Fatalf("POST /login error = %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/" {
		t.Fatalf("POST /login = (%d, %q), want 303 /", resp.StatusCode, resp.Header.Get("Location"))
	}

	var homeBody string
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		resp, err = client.Get(baseURL + "/")
		if err != nil {
			t.Fatalf("GET / error = %v", err)
		}
		raw, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		homeBody = string(raw)
		if strings.Contains(homeBody, "oficio.pdf") &&
			strings.Contains(homeBody, "lista-chamada.xlsx") &&
			strings.Contains(homeBody, `<span class="tag warn">Blocked</span>`) {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if !strings.Contains(homeBody, "oficio.pdf") ||
		!strings.Contains(homeBody, "lista-chamada.xlsx") ||
		!strings.Contains(homeBody, `<span class="tag warn">Blocked</span>`) {
		t.Fatalf("home page did not list demo held jobs with Blocked badge:\n%s", homeBody)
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

	pdfRaw, err := os.ReadFile(filepath.Join(tmpDir, "pdf", "1042-oficio.pdf"))
	if err != nil {
		t.Fatalf("expected demo PDF for 1042: %v", err)
	}
	if !strings.HasPrefix(string(pdfRaw), "%PDF-1.4") {
		t.Fatalf("demo PDF missing header: %q", string(pdfRaw))
	}

	blocks, err := record.OpenBlocks(filepath.Join(tmpDir, "denali-blocks.json"))
	if err != nil {
		t.Fatalf("record.OpenBlocks() error = %v", err)
	}
	if !blocks.Has("maria") || !blocks.Has("joao.souza") {
		t.Fatalf("migrated blocks = %v, want maria and joao.souza", blocks.List())
	}
	migratedSettings, err := settings.Load(settingsPath)
	if err != nil {
		t.Fatalf("settings.Load() after migration error = %v", err)
	}
	if len(migratedSettings.Blocked) != 0 {
		t.Fatalf("legacy Settings.Blocked not cleared: %v", migratedSettings.Blocked)
	}
}

func TestRunDemoServesAdminAndLiveSettings(t *testing.T) {
	demoPath, err := demo.Find("")
	if err != nil {
		t.Fatalf("demo.Find() error = %v", err)
	}

	stationAddr := freeLocalAddr(t)
	adminAddr := freeLocalAddr(t)
	reboundAddr := freeLocalAddr(t)
	stationURL := "http://" + stationAddr
	adminURL := "http://" + adminAddr
	reboundURL := "http://" + reboundAddr
	tmpDir := t.TempDir()
	settingsPath := filepath.Join(tmpDir, "denali-settings.json")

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
			Listen:       stationAddr,
			Admin:        adminAddr,
			SettingsPath: settingsPath,
			Demo:         true,
			DemoPath:     demoPath,
		})
	}()

	adminClient := newTestHTTPClient(t)
	adminLoginHTML := waitForOK(t, adminClient, adminURL+"/login")
	adminCSRF := extractCSRF(t, adminLoginHTML)

	resp, err := adminClient.PostForm(adminURL+"/login", url.Values{
		"csrf":     {adminCSRF},
		"user":     {"owner"},
		"password": {settings.InitialPassword},
	})
	if err != nil {
		t.Fatalf("admin POST /login error = %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/" {
		t.Fatalf("admin POST /login = (%d, %q), want 303 /", resp.StatusCode, resp.Header.Get("Location"))
	}

	adminHome := waitForOK(t, adminClient, adminURL+"/")
	if !strings.Contains(adminHome, stationURL) {
		t.Fatalf("admin home missing station link %q:\n%s", stationURL, adminHome)
	}
	adminCSRF = extractCSRF(t, adminHome)

	resp, err = adminClient.PostForm(adminURL+"/printers", url.Values{
		"csrf":    {adminCSRF},
		"virtual": {"Denali"},
		"real":    {"HP-Sala1"},
		"action":  {"share"},
	})
	if err != nil {
		t.Fatalf("admin POST /printers error = %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/?ok=printers" {
		t.Fatalf("admin POST /printers = (%d, %q), want 303 /?ok=printers", resp.StatusCode, resp.Header.Get("Location"))
	}

	resp, err = adminClient.PostForm(adminURL+"/administrators", url.Values{
		"csrf":   {adminCSRF},
		"action": {"add"},
		"user":   {"maria"},
	})
	if err != nil {
		t.Fatalf("admin POST /administrators error = %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/users?ok=admin" {
		t.Fatalf("admin POST /administrators = (%d, %q), want 303 /users?ok=admin", resp.StatusCode, resp.Header.Get("Location"))
	}

	resp, err = adminClient.PostForm(adminURL+"/access", url.Values{
		"csrf":         {adminCSRF},
		"listen":       {reboundAddr},
		"admin_listen": {adminAddr},
		"date_format":  {"dmy"},
		"language":     {"pt"},
	})
	if err != nil {
		t.Fatalf("admin POST /access error = %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/access?ok=access" {
		t.Fatalf("admin POST /access = (%d, %q), want 303 /access?ok=access", resp.StatusCode, resp.Header.Get("Location"))
	}

	stationClient := newTestHTTPClient(t)
	reboundLogin := waitForOK(t, stationClient, reboundURL+"/login")
	for _, want := range []string{"Entrar", "Usuário", "Senha"} {
		if !strings.Contains(reboundLogin, want) {
			t.Fatalf("rebound Portuguese login missing %q:\n%s", want, reboundLogin)
		}
	}

	stationCSRF := extractCSRF(t, reboundLogin)
	resp, err = stationClient.PostForm(reboundURL+"/login", url.Values{
		"csrf":     {stationCSRF},
		"user":     {"maria"},
		"password": {"maria"},
	})
	if err != nil {
		t.Fatalf("rebound station POST /login error = %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/" {
		t.Fatalf("rebound station POST /login = (%d, %q), want 303 /", resp.StatusCode, resp.Header.Get("Location"))
	}

	reboundHome := waitForOK(t, stationClient, reboundURL+"/")
	if !strings.Contains(reboundHome, adminURL) {
		t.Fatalf("station home missing admin link %q:\n%s", adminURL, reboundHome)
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
}
