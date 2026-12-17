package panel

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/carlosrabelo/denali/client/client/internal/register"
)

func TestFormatStatus(t *testing.T) {
	t.Setenv("LANG", "en_US.UTF-8")

	prints := make([]register.Line, 0, 10)
	for i := 1; i <= 10; i++ {
		prints = append(prints, register.Line{
			When:     fmt.Sprintf("2026-12-17 09:%02d", i),
			Document: fmt.Sprintf("doc-%d.pdf", i),
			Pages:    uint32(i),
			Printer:  "LaserJet",
		})
	}

	out := formatStatus(register.Report{
		User:   "maria",
		Pages:  14,
		Limit:  50,
		Period: "week",
		Prints: prints,
	})
	for _, want := range []string{"maria", "14", "50", "Week", "doc-1.pdf", "doc-8.pdf"} {
		if !strings.Contains(out, want) {
			t.Fatalf("formatStatus() missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "doc-9.pdf") || strings.Contains(out, "doc-10.pdf") {
		t.Fatalf("formatStatus() exceeded 8 recent prints:\n%s", out)
	}

	view := statusView("http://127.0.0.1:8080", "maria", register.Report{
		User:   "maria",
		Pages:  14,
		Limit:  50,
		Period: "week",
		Prints: prints,
	})
	if len(view.Prints) != maxRecentPrints {
		t.Fatalf("len(view.Prints) = %d, want %d", len(view.Prints), maxRecentPrints)
	}

	emptyOut := formatStatus(register.Report{User: "joao", Pages: 0, Limit: 0})
	if !strings.Contains(emptyOut, "No limit") || !strings.Contains(emptyOut, "No prints recorded yet.") {
		t.Fatalf("formatStatus() empty/no-limit unexpected:\n%s", emptyOut)
	}
}

func TestPhrasesMatch(t *testing.T) {
	if len(english) != len(portuguese) {
		t.Fatalf("english (%d keys) != portuguese (%d keys)", len(english), len(portuguese))
	}
	for k, enVal := range english {
		ptVal, ok := portuguese[k]
		if !ok {
			t.Fatalf("portuguese catalog missing key %q", k)
		}
		if strings.TrimSpace(enVal) == "" || strings.TrimSpace(ptVal) == "" {
			t.Fatalf("empty translation for key %q: en=%q pt=%q", k, enVal, ptVal)
		}
	}
	for k := range portuguese {
		if _, ok := english[k]; !ok {
			t.Fatalf("english catalog missing key %q", k)
		}
	}

	t.Setenv("LANG", "pt_BR.UTF-8")
	if got := phrase("connect"); got != "Conectar" {
		t.Fatalf("LANG=pt_BR phrase(connect) = %q, want Conectar", got)
	}
	if got := heldPhrase("quota"); got != portuguese["held.quota"] {
		t.Fatalf("heldPhrase(quota) = %q, want %q", got, portuguese["held.quota"])
	}
	if got := periodName("day"); got != portuguese["period.day"] {
		t.Fatalf("periodName(day) = %q, want %q", got, portuguese["period.day"])
	}

	t.Setenv("LANG", "en_US.UTF-8")
	if got := phrase("connect"); got != "Connect" {
		t.Fatalf("LANG=en_US phrase(connect) = %q, want Connect", got)
	}
	if got := heldPhrase("unknown"); got != english["held.other"] {
		t.Fatalf("heldPhrase(unknown) = %q, want %q", got, english["held.other"])
	}
}

var csrfInputRE = regexp.MustCompile(`name="csrf"\s+value="([^"]+)"`)

func readHTTPBody(t *testing.T, resp *http.Response) string {
	t.Helper()
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("ReadAll() error = %v", err)
	}
	return string(raw)
}

func TestWindowSignsInAndRemembersTheAccount(t *testing.T) {
	t.Setenv("LANG", "en_US.UTF-8")

	var (
		mu        sync.Mutex
		loggedOut bool
	)
	apiSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/":
			w.WriteHeader(http.StatusOK)
		case "/api/login":
			_, _ = io.WriteString(w, `{"ok":true,"token":"tok-panel-1"}`)
		case "/api/online":
			_, _ = io.WriteString(w, `{"ok":true}`)
		case "/api/held":
			_, _ = io.WriteString(w, `{"ok":true,"jobs":[]}`)
		case "/api/usage":
			_, _ = io.WriteString(w, `{"ok":true,"user":"maria","pages":5,"limit":25,"period":"month","prints":[{"when":"2026-12-17 09:00","document":"oficio.pdf","pages":5,"printer":"LaserJet"}]}`)
		case "/api/logout":
			mu.Lock()
			loggedOut = true
			mu.Unlock()
			_, _ = io.WriteString(w, `{"ok":true}`)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer apiSrv.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	prefsPath := filepath.Join(t.TempDir(), "denali", "denali-client.json")
	page := New(ctx, cancel, prefsPath)
	page.interval = time.Hour
	page.joined = func() bool { return false }
	page.notify = nil
	defer page.Leave()

	panelSrv := httptest.NewServer(page)
	defer panelSrv.Close()

	noRedirect := &http.Client{
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}

	resp, err := noRedirect.Get(panelSrv.URL + "/")
	if err != nil {
		t.Fatalf("GET / error = %v", err)
	}
	homeBody := readHTTPBody(t, resp)
	match := csrfInputRE.FindStringSubmatch(homeBody)
	if len(match) != 2 {
		t.Fatalf("missing csrf token in home page:\n%s", homeBody)
	}
	csrf := match[1]

	resp, err = noRedirect.PostForm(panelSrv.URL+"/connect", url.Values{
		"csrf":     {csrf},
		"server":   {apiSrv.URL},
		"user":     {"maria"},
		"password": {"secret-pass"},
	})
	if err != nil {
		t.Fatalf("POST /connect error = %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/" {
		t.Fatalf("POST /connect = (%d, %q), want 303 /", resp.StatusCode, resp.Header.Get("Location"))
	}

	resp, err = noRedirect.Get(panelSrv.URL + "/")
	if err != nil {
		t.Fatalf("GET / after sign-in error = %v", err)
	}
	signedBody := readHTTPBody(t, resp)
	for _, want := range []string{"maria", "oficio.pdf", "LaserJet", "25"} {
		if !strings.Contains(signedBody, want) {
			t.Fatalf("signed-in page missing %q:\n%s", want, signedBody)
		}
	}
	if strings.Contains(signedBody, "secret-pass") {
		t.Fatalf("signed-in page leaked password")
	}

	rawPrefs, err := os.ReadFile(prefsPath)
	if err != nil {
		t.Fatalf("ReadFile(%q) error = %v", prefsPath, err)
	}
	info, err := os.Stat(prefsPath)
	if err != nil {
		t.Fatalf("Stat(%q) error = %v", prefsPath, err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("prefs mode = %o, want 0600", info.Mode().Perm())
	}
	prefsText := string(rawPrefs)
	if !strings.Contains(prefsText, apiSrv.URL) || !strings.Contains(prefsText, "maria") {
		t.Fatalf("prefs missing server/user: %s", prefsText)
	}
	if strings.Contains(prefsText, "secret-pass") {
		t.Fatalf("prefs saved password: %s", prefsText)
	}

	resp, err = noRedirect.PostForm(panelSrv.URL+"/leave", url.Values{"csrf": {csrf}})
	if err != nil {
		t.Fatalf("POST /leave error = %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("POST /leave status = %d, want 303", resp.StatusCode)
	}

	mu.Lock()
	didLogout := loggedOut
	mu.Unlock()
	if !didLogout {
		t.Fatal("expected /leave to trigger /api/logout")
	}

	resp, err = noRedirect.Get(panelSrv.URL + "/")
	if err != nil {
		t.Fatalf("GET / after leave error = %v", err)
	}
	afterLeave := readHTTPBody(t, resp)
	if !strings.Contains(afterLeave, `action="/connect"`) {
		t.Fatalf("expected connect form after leave:\n%s", afterLeave)
	}
}

func TestConnectRequiresTheAccount(t *testing.T) {
	t.Setenv("LANG", "en_US.UTF-8")

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	prefsPath := filepath.Join(t.TempDir(), "denali", "denali-client.json")
	page := New(ctx, cancel, prefsPath)
	page.joined = func() bool { return false }

	panelSrv := httptest.NewServer(page)
	defer panelSrv.Close()

	noRedirect := &http.Client{
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}

	resp, err := noRedirect.Get(panelSrv.URL + "/")
	if err != nil {
		t.Fatalf("GET / error = %v", err)
	}
	body := readHTTPBody(t, resp)
	csrf := csrfInputRE.FindStringSubmatch(body)[1]

	// Missing account submits redirect back with error notice and does not create prefs.
	resp, err = noRedirect.PostForm(panelSrv.URL+"/connect", url.Values{
		"csrf":     {csrf},
		"server":   {"http://127.0.0.1:8080"},
		"user":     {""},
		"password": {"secret"},
	})
	if err != nil {
		t.Fatalf("POST /connect missing user error = %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("POST /connect missing user status = %d, want 303", resp.StatusCode)
	}

	resp, err = noRedirect.Get(panelSrv.URL + "/")
	if err != nil {
		t.Fatalf("GET / error = %v", err)
	}
	after := readHTTPBody(t, resp)
	if !strings.Contains(after, phrase("missing")) {
		t.Fatalf("expected %q notice, got:\n%s", phrase("missing"), after)
	}
	if page.SignedIn() {
		t.Fatal("expected SignedIn() == false")
	}
	if _, err := os.Stat(prefsPath); !os.IsNotExist(err) {
		t.Fatalf("prefs file %q should not exist after failed sign-in", prefsPath)
	}

	// Bad CSRF returns 400.
	resp, err = noRedirect.PostForm(panelSrv.URL+"/connect", url.Values{
		"csrf":   {"wrong"},
		"server": {"http://127.0.0.1:8080"},
		"user":   {"maria"},
	})
	if err != nil {
		t.Fatalf("POST /connect bad csrf error = %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("bad csrf status = %d, want 400", resp.StatusCode)
	}

	// Non-loopback client address is rejected with 403.
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "192.168.1.50:41234"
	rec := httptest.NewRecorder()
	page.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("non-loopback status = %d, want 403", rec.Code)
	}
}
