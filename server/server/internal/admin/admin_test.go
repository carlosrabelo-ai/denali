package admin

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"github.com/carlosrabelo/denali/server/server/internal/config"
	"github.com/carlosrabelo/denali/server/server/internal/desk"
	"github.com/carlosrabelo/denali/server/server/internal/printers"
	"github.com/carlosrabelo/denali/server/server/internal/settings"
)

type spySwitcher struct {
	used []string
	err  error
}

func (s *spySwitcher) Use(name string) error {
	s.used = append(s.used, name)
	return s.err
}

type spyBinder struct {
	listen      []string
	adminListen []string
	listenErr   error
	adminErr    error
}

func (b *spyBinder) Listen(addr string) error {
	b.listen = append(b.listen, addr)
	return b.listenErr
}

func (b *spyBinder) ListenAdmin(addr string) error {
	b.adminListen = append(b.adminListen, addr)
	return b.adminErr
}

func openTestLive(t *testing.T, s settings.Settings) *settings.Live {
	t.Helper()
	live, err := settings.Open(filepath.Join(t.TempDir(), "denali-settings.json"))
	if err != nil {
		t.Fatalf("settings.Open() error = %v", err)
	}
	if err := live.Save(s); err != nil {
		t.Fatalf("live.Save() error = %v", err)
	}
	return live
}

func newAdminTestClient(t *testing.T, srv http.Handler) (*httptest.Server, *http.Client) {
	t.Helper()
	ts := httptest.NewServer(srv)
	t.Cleanup(ts.Close)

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
	return ts, client
}

func extractCSRF(t *testing.T, html string) string {
	t.Helper()
	const marker = `name="csrf" value="`
	idx := strings.Index(html, marker)
	if idx < 0 {
		t.Fatalf("csrf token not found in html:\n%s", html)
	}
	rest := html[idx+len(marker):]
	end := strings.IndexByte(rest, '"')
	if end < 0 {
		t.Fatalf("unterminated csrf token")
	}
	return rest[:end]
}

func readBody(t *testing.T, resp *http.Response) string {
	t.Helper()
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("io.ReadAll() error = %v", err)
	}
	return string(raw)
}

func signInOwner(t *testing.T, client *http.Client, baseURL, password string) string {
	t.Helper()
	resp, err := client.Get(baseURL + "/login")
	if err != nil {
		t.Fatalf("GET /login error = %v", err)
	}
	csrf := extractCSRF(t, readBody(t, resp))

	resp, err = client.PostForm(baseURL+"/login", url.Values{
		"csrf":     {csrf},
		"user":     {ownerUser},
		"password": {password},
	})
	if err != nil {
		t.Fatalf("POST /login error = %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/" {
		t.Fatalf("POST /login = (%d, %q), want 303 /", resp.StatusCode, resp.Header.Get("Location"))
	}
	return csrf
}

func TestStationPasswordDoesNotEnterAdmin(t *testing.T) {
	live := openTestLive(t, settings.Settings{
		StationPassword: "station-only-secret",
		AdminPassword:   "admin-only-secret",
	})
	srv := New(config.Config{Listen: "127.0.0.1:8080", Admin: "127.0.0.1:8081"}, live, printers.NewMemory(nil), nil, desk.New(""), nil)
	ts, client := newAdminTestClient(t, srv)

	resp, err := client.Get(ts.URL + "/login")
	if err != nil {
		t.Fatalf("GET /login error = %v", err)
	}
	csrf := extractCSRF(t, readBody(t, resp))

	for _, user := range []string{"owner", "station", ""} {
		resp, err = client.PostForm(ts.URL+"/login", url.Values{
			"csrf":     {csrf},
			"user":     {user},
			"password": {"station-only-secret"},
		})
		if err != nil {
			t.Fatalf("POST /login(%q) error = %v", user, err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/login?err=1" {
			t.Fatalf("station password accepted for %q: (%d, %q)", user, resp.StatusCode, resp.Header.Get("Location"))
		}
	}

	resp, err = client.Get(ts.URL + "/")
	if err != nil {
		t.Fatalf("GET / unauthenticated error = %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/login" {
		t.Fatalf("unauthenticated GET / = (%d, %q), want 303 /login", resp.StatusCode, resp.Header.Get("Location"))
	}
}

func TestConfigSavesWithoutEchoingSecrets(t *testing.T) {
	live := openTestLive(t, settings.Settings{
		Listen:          "127.0.0.1:8080",
		AdminListen:     "127.0.0.1:8081",
		StationPassword: "super-station-secret",
		AdminPassword:   "super-admin-secret",
		Language:        "en",
		DateFormat:      "iso",
	})
	srv := New(config.Config{Listen: "127.0.0.1:8080", Admin: "127.0.0.1:8081"}, live, printers.NewMemory(nil), nil, desk.New(""), nil)
	ts, client := newAdminTestClient(t, srv)

	csrf := signInOwner(t, client, ts.URL, "super-admin-secret")

	resp, err := client.Get(ts.URL + "/access")
	if err != nil {
		t.Fatalf("GET /access error = %v", err)
	}
	accessHTML := readBody(t, resp)
	if strings.Contains(accessHTML, "super-station-secret") || strings.Contains(accessHTML, "super-admin-secret") {
		t.Fatalf("rendered /access HTML leaked stored password")
	}

	resp, err = client.PostForm(ts.URL+"/access", url.Values{
		"csrf":             {csrf},
		"listen":           {"127.0.0.1:8080"},
		"admin_listen":     {"127.0.0.1:8081"},
		"date_format":      {"dmy"},
		"language":         {"pt"},
		"station_password": {""},
		"admin_password":   {""},
	})
	if err != nil {
		t.Fatalf("POST /access error = %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/access?ok=access" {
		t.Fatalf("POST /access = (%d, %q), want 303 /access?ok=access", resp.StatusCode, resp.Header.Get("Location"))
	}

	got := live.Get()
	if got.StationPassword != "super-station-secret" || got.AdminPassword != "super-admin-secret" {
		t.Fatalf("blank passwords overwrote stored secrets: %+v", got)
	}
	if got.DateFormat != "dmy" || got.Language != "pt" {
		t.Fatalf("saved prefs = (%q, %q), want (dmy, pt)", got.DateFormat, got.Language)
	}
}

func TestSavePrintersAndAccessRebind(t *testing.T) {
	live := openTestLive(t, settings.Settings{
		Listen:          "127.0.0.1:8080",
		AdminListen:     "127.0.0.1:8081",
		StationPassword: "denali-station",
		AdminPassword:   "denali-admin",
	})
	cat := printers.NewMemory([]printers.Printer{{Name: "HP-Sala1", Shared: false}})
	switcher := &spySwitcher{}
	binder := &spyBinder{}

	srv := New(config.Config{Listen: "127.0.0.1:8080", Admin: "127.0.0.1:8081"}, live, cat, nil, desk.New(""), nil)
	srv.Watch(switcher)
	srv.Bind(binder)
	ts, client := newAdminTestClient(t, srv)

	csrf := signInOwner(t, client, ts.URL, "denali-admin")

	// action=share creates/shares the virtual queue and switches live.
	resp, err := client.PostForm(ts.URL+"/printers", url.Values{
		"csrf":    {csrf},
		"virtual": {"Denali"},
		"real":    {"HP-Sala1"},
		"action":  {"share"},
	})
	if err != nil {
		t.Fatalf("POST /printers share error = %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/?ok=printers" {
		t.Fatalf("POST /printers share = (%d, %q), want 303 /?ok=printers", resp.StatusCode, resp.Header.Get("Location"))
	}
	if len(switcher.used) != 1 || switcher.used[0] != "Denali" {
		t.Fatalf("switcher.used = %v, want [Denali]", switcher.used)
	}
	list, _ := cat.List(context.Background())
	foundShared := false
	for _, p := range list {
		if p.Name == "Denali" && p.Shared {
			foundShared = true
		}
	}
	if !foundShared {
		t.Fatalf("expected catalog to share Denali: %+v", list)
	}

	// action=save fails when Switcher returns error, preserving non-empty Real.
	switcher.err = errors.New("queue unavailable")
	resp, err = client.PostForm(ts.URL+"/printers", url.Values{
		"csrf":    {csrf},
		"virtual": {"MissingQueue"},
		"real":    {"HP-Sala2"},
		"action":  {"save"},
	})
	if err != nil {
		t.Fatalf("POST /printers save error = %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/?ok=failed" {
		t.Fatalf("POST /printers failed switch = (%d, %q), want 303 /?ok=failed", resp.StatusCode, resp.Header.Get("Location"))
	}
	if cur := live.Get(); cur.Virtual != "Denali" || cur.Real != "HP-Sala2" {
		t.Fatalf("failed switch altered Virtual or lost Real: %+v", cur)
	}

	// Equal listen and admin_listen is rejected before rebind.
	resp, err = client.PostForm(ts.URL+"/access", url.Values{
		"csrf":         {csrf},
		"listen":       {"127.0.0.1:9090"},
		"admin_listen": {"127.0.0.1:9090"},
		"date_format":  {"iso"},
		"language":     {"en"},
	})
	if err != nil {
		t.Fatalf("POST /access equal addrs error = %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/access?ok=failed" {
		t.Fatalf("POST /access equal addrs = (%d, %q), want 303 /access?ok=failed", resp.StatusCode, resp.Header.Get("Location"))
	}
	if len(binder.listen) != 0 || len(binder.adminListen) != 0 {
		t.Fatalf("unexpected binder calls on rejected addresses: %v / %v", binder.listen, binder.adminListen)
	}

	// Valid new addresses trigger Binder.Listen and Binder.ListenAdmin.
	resp, err = client.PostForm(ts.URL+"/access", url.Values{
		"csrf":         {csrf},
		"listen":       {"127.0.0.1:9080"},
		"admin_listen": {"127.0.0.1:9081"},
		"date_format":  {"mdy"},
		"language":     {"pt"},
	})
	if err != nil {
		t.Fatalf("POST /access rebind error = %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/access?ok=access" {
		t.Fatalf("POST /access rebind = (%d, %q), want 303 /access?ok=access", resp.StatusCode, resp.Header.Get("Location"))
	}
	if len(binder.listen) != 1 || binder.listen[0] != "127.0.0.1:9080" {
		t.Fatalf("binder.listen = %v, want [127.0.0.1:9080]", binder.listen)
	}
	if len(binder.adminListen) != 1 || binder.adminListen[0] != "127.0.0.1:9081" {
		t.Fatalf("binder.adminListen = %v, want [127.0.0.1:9081]", binder.adminListen)
	}
	if cur := live.Get(); cur.Listen != "127.0.0.1:9080" || cur.AdminListen != "127.0.0.1:9081" {
		t.Fatalf("saved listen addresses = %+v", cur)
	}
}
