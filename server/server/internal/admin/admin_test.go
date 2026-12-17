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
	"time"

	"github.com/carlosrabelo/denali/server/server/internal/config"
	"github.com/carlosrabelo/denali/server/server/internal/desk"
	"github.com/carlosrabelo/denali/server/server/internal/directory"
	"github.com/carlosrabelo/denali/server/server/internal/printers"
	"github.com/carlosrabelo/denali/server/server/internal/record"
	"github.com/carlosrabelo/denali/server/server/internal/session"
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

type stubDirectory struct {
	pingErr error
}

func (s *stubDirectory) Enabled(context.Context, string) (bool, error) { return true, nil }
func (s *stubDirectory) Authenticate(context.Context, string, string) error {
	return nil
}
func (s *stubDirectory) Ping(context.Context) error { return s.pingErr }
func (s *stubDirectory) Sync(context.Context, string) ([]directory.Account, error) {
	return nil, nil
}

func TestSyncAndPingBadges(t *testing.T) {
	live := openTestLive(t, settings.Settings{
		AdminPassword: "admin-secret",
		LDAPPassword:  "service-account-secret",
		SyncMinutes:   0,
	})
	dirStub := &stubDirectory{}
	dynamicDir := &directory.Current{
		Lookup: func() directory.Directory {
			if strings.TrimSpace(live.Get().LDAPURL) == "" {
				return nil
			}
			return dirStub
		},
	}
	book := directory.NewBook()

	srv := New(config.Config{}, live, printers.NewMemory(nil), nil, desk.New(""), dynamicDir)
	srv.UseBook(book)
	ts, client := newAdminTestClient(t, srv)

	csrf := signInOwner(t, client, ts.URL, "admin-secret")

	// Empty LDAP URL renders missing badge and never leaks stored password.
	resp, err := client.Get(ts.URL + "/directory")
	if err != nil {
		t.Fatalf("GET /directory (missing) error = %v", err)
	}
	body := readBody(t, resp)
	if !strings.Contains(body, "LDAP is not configured") {
		t.Fatalf("expected missing badge, got:\n%s", body)
	}
	if !strings.Contains(body, "Not synced yet") {
		t.Fatalf("expected unsynced badge, got:\n%s", body)
	}
	if !strings.Contains(body, "Service account password is already stored.") {
		t.Fatalf("expected stored password hint, got:\n%s", body)
	}
	if strings.Contains(body, "service-account-secret") {
		t.Fatalf("rendered /directory HTML leaked stored LDAPPassword")
	}

	// POST /directory saves fields and keeps existing LDAPPassword when left blank.
	resp, err = client.PostForm(ts.URL+"/directory", url.Values{
		"csrf":          {csrf},
		"ldap_url":      {"ldap://dc.school.local:389"},
		"ldap_base":     {"DC=school,DC=local"},
		"ldap_bind":     {"CN=denali,DC=school,DC=local"},
		"ldap_password": {""},
		"ldap_domain":   {"school.local"},
		"ldap_group":    {"PrintUsers"},
		"sync_minutes":  {"20"},
	})
	if err != nil {
		t.Fatalf("POST /directory error = %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/directory?ok=directory" {
		t.Fatalf("POST /directory = (%d, %q), want 303 /directory?ok=directory", resp.StatusCode, resp.Header.Get("Location"))
	}
	saved := live.Get()
	if saved.LDAPPassword != "service-account-secret" {
		t.Fatalf("blank ldap_password overwrote secret: %q", saved.LDAPPassword)
	}
	if saved.LDAPURL != "ldap://dc.school.local:389" || saved.SyncMinutes != 20 || saved.LDAPGroup != "PrintUsers" {
		t.Fatalf("unexpected saved LDAP settings: %+v", saved)
	}

	// Reachable LDAP shows ok badge.
	resp, err = client.Get(ts.URL + "/directory")
	if err != nil {
		t.Fatalf("GET /directory (ok) error = %v", err)
	}
	body = readBody(t, resp)
	if !strings.Contains(body, "LDAP reachable") {
		t.Fatalf("expected reachable badge, got:\n%s", body)
	}
	if strings.Contains(body, "service-account-secret") {
		t.Fatalf("rendered /directory HTML leaked stored LDAPPassword after save")
	}

	// Ping error renders down badge.
	dirStub.pingErr = errors.New("connection refused")
	resp, err = client.Get(ts.URL + "/directory")
	if err != nil {
		t.Fatalf("GET /directory (down) error = %v", err)
	}
	body = readBody(t, resp)
	if !strings.Contains(body, "LDAP did not answer") {
		t.Fatalf("expected down badge, got:\n%s", body)
	}

	// Manual sync success updates Book and shows Synced badge.
	var syncErr error
	srv.UseSync(func(context.Context) error {
		if syncErr != nil {
			book.Fail(syncErr)
			return syncErr
		}
		book.Replace([]directory.Account{
			{User: "maria", Disabled: false},
			{User: "joao.souza", Disabled: false},
			{User: "direcao", Disabled: true},
		}, time.Date(2026, 4, 1, 10, 30, 0, 0, time.UTC))
		return nil
	})
	resp, err = client.PostForm(ts.URL+"/directory/sync", url.Values{"csrf": {csrf}})
	if err != nil {
		t.Fatalf("POST /directory/sync (ok) error = %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/directory?ok=sync" {
		t.Fatalf("POST /directory/sync = (%d, %q), want 303 /directory?ok=sync", resp.StatusCode, resp.Header.Get("Location"))
	}
	resp, err = client.Get(ts.URL + "/directory?ok=sync")
	if err != nil {
		t.Fatalf("GET /directory?ok=sync error = %v", err)
	}
	body = readBody(t, resp)
	if !strings.Contains(body, "Synced") || !strings.Contains(body, "Directory synchronized.") {
		t.Fatalf("expected Synced badge and notice, got:\n%s", body)
	}

	// Manual sync failure records error and shows Sync failed badge.
	syncErr = errors.New("ldap bind failed")
	resp, err = client.PostForm(ts.URL+"/directory/sync", url.Values{"csrf": {csrf}})
	if err != nil {
		t.Fatalf("POST /directory/sync (fail) error = %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/directory?ok=failed" {
		t.Fatalf("POST /directory/sync (fail) = (%d, %q), want 303 /directory?ok=failed", resp.StatusCode, resp.Header.Get("Location"))
	}
	resp, err = client.Get(ts.URL + "/directory?ok=failed")
	if err != nil {
		t.Fatalf("GET /directory?ok=failed error = %v", err)
	}
	body = readBody(t, resp)
	if !strings.Contains(body, "Sync failed") || !strings.Contains(body, "ldap bind failed") {
		t.Fatalf("expected Sync failed badge and failure text, got:\n%s", body)
	}

	// Demo mode renders Demo directory badge.
	demoSrv := New(config.Config{Demo: true}, live, printers.NewMemory(nil), nil, desk.New(""), directory.Demo())
	demoTS, demoClient := newAdminTestClient(t, demoSrv)
	signInOwner(t, demoClient, demoTS.URL, "admin-secret")
	resp, err = demoClient.Get(demoTS.URL + "/directory")
	if err != nil {
		t.Fatalf("GET /directory (demo) error = %v", err)
	}
	body = readBody(t, resp)
	if !strings.Contains(body, "Demo directory") {
		t.Fatalf("expected Demo directory badge, got:\n%s", body)
	}
}

func TestBlockUser(t *testing.T) {
	live := openTestLive(t, settings.Settings{
		AdminPassword: "admin-secret",
	})
	blocksPath := filepath.Join(t.TempDir(), "denali-blocks.json")
	blocks, err := record.OpenBlocks(blocksPath)
	if err != nil {
		t.Fatalf("record.OpenBlocks() error = %v", err)
	}
	book := directory.NewBook()
	book.Replace([]directory.Account{
		{User: "maria", Display: "Maria", Disabled: false},
		{User: "direcao", Display: "Direcao", Disabled: true},
	}, time.Date(2026, 4, 1, 10, 30, 0, 0, time.UTC))

	srv := New(config.Config{}, live, printers.NewMemory(nil), nil, desk.New(""), nil)
	srv.UseBook(book)
	srv.UseBlocks(blocks)
	ts, client := newAdminTestClient(t, srv)

	csrf := signInOwner(t, client, ts.URL, "admin-secret")

	resp, err := client.Get(ts.URL + "/users")
	if err != nil {
		t.Fatalf("GET /users error = %v", err)
	}
	body := readBody(t, resp)
	for _, want := range []string{"maria", "Maria", "Enabled", "direcao", "Disabled"} {
		if !strings.Contains(body, want) {
			t.Fatalf("GET /users missing %q:\n%s", want, body)
		}
	}

	resp, err = client.PostForm(ts.URL+"/users", url.Values{
		"csrf":   {csrf},
		"action": {"block"},
		"user":   {"maria"},
	})
	if err != nil {
		t.Fatalf("POST /users block error = %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/users?ok=blocked" {
		t.Fatalf("POST /users block = (%d, %q), want 303 /users?ok=blocked", resp.StatusCode, resp.Header.Get("Location"))
	}

	reopened, err := record.OpenBlocks(blocksPath)
	if err != nil {
		t.Fatalf("OpenBlocks after block error = %v", err)
	}
	if !reopened.Has("maria") {
		t.Fatalf("expected maria in %s, got %v", blocksPath, reopened.List())
	}

	resp, err = client.Get(ts.URL + "/users?ok=blocked")
	if err != nil {
		t.Fatalf("GET /users?ok=blocked error = %v", err)
	}
	body = readBody(t, resp)
	if !strings.Contains(body, "Remove block") {
		t.Fatalf("expected Remove block button in /users:\n%s", body)
	}

	resp, err = client.PostForm(ts.URL+"/users", url.Values{
		"csrf":   {csrf},
		"action": {"unblock"},
		"user":   {"MARIA"},
	})
	if err != nil {
		t.Fatalf("POST /users unblock error = %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/users?ok=unblocked" {
		t.Fatalf("POST /users unblock = (%d, %q), want 303 /users?ok=unblocked", resp.StatusCode, resp.Header.Get("Location"))
	}

	reopened, err = record.OpenBlocks(blocksPath)
	if err != nil {
		t.Fatalf("OpenBlocks after unblock error = %v", err)
	}
	if reopened.Has("maria") {
		t.Fatalf("expected maria removed from %s, got %v", blocksPath, reopened.List())
	}
}

func TestDirectoryAdministrator(t *testing.T) {
	live := openTestLive(t, settings.Settings{
		AdminPassword: "admin-secret",
	})
	srv := New(config.Config{}, live, printers.NewMemory(nil), nil, desk.New(""), directory.Demo())
	ts, ownerClient := newAdminTestClient(t, srv)

	csrf := signInOwner(t, ownerClient, ts.URL, "admin-secret")

	// Reject owner (case-insensitive) and empty user from Administrators.
	for _, invalid := range []string{"owner", "OWNER", ""} {
		resp, err := ownerClient.PostForm(ts.URL+"/administrators", url.Values{
			"csrf":   {csrf},
			"action": {"add"},
			"user":   {invalid},
		})
		if err != nil {
			t.Fatalf("POST /administrators add %q error = %v", invalid, err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/users?ok=failed" {
			t.Fatalf("POST /administrators add %q = (%d, %q), want 303 /users?ok=failed", invalid, resp.StatusCode, resp.Header.Get("Location"))
		}
	}

	// Add maria as a directory administrator.
	resp, err := ownerClient.PostForm(ts.URL+"/administrators", url.Values{
		"csrf":   {csrf},
		"action": {"add"},
		"user":   {"maria"},
	})
	if err != nil {
		t.Fatalf("POST /administrators add maria error = %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/users?ok=admin" {
		t.Fatalf("POST /administrators add maria = (%d, %q), want 303 /users?ok=admin", resp.StatusCode, resp.Header.Get("Location"))
	}

	// Non-admin directory account and wrong password are refused.
	_, dirClient := newAdminTestClient(t, srv)
	resp, err = dirClient.Get(ts.URL + "/login")
	if err != nil {
		t.Fatalf("GET /login error = %v", err)
	}
	dirCSRF := extractCSRF(t, readBody(t, resp))

	for _, attempt := range []struct {
		user string
		pass string
	}{
		{user: "joao.souza", pass: "joao"},
		{user: "maria", pass: "wrong"},
	} {
		resp, err = dirClient.PostForm(ts.URL+"/login", url.Values{
			"csrf":     {dirCSRF},
			"user":     {attempt.user},
			"password": {attempt.pass},
		})
		if err != nil {
			t.Fatalf("POST /login(%s) error = %v", attempt.user, err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/login?err=1" {
			t.Fatalf("POST /login(%s) = (%d, %q), want 303 /login?err=1", attempt.user, resp.StatusCode, resp.Header.Get("Location"))
		}
	}

	// Valid directory admin signs in and can access GET /.
	resp, err = dirClient.PostForm(ts.URL+"/login", url.Values{
		"csrf":     {dirCSRF},
		"user":     {"maria"},
		"password": {"maria"},
	})
	if err != nil {
		t.Fatalf("POST /login(maria) error = %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/" {
		t.Fatalf("POST /login(maria) = (%d, %q), want 303 /", resp.StatusCode, resp.Header.Get("Location"))
	}

	resp, err = dirClient.Get(ts.URL + "/")
	if err != nil {
		t.Fatalf("dirClient GET / error = %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("dirClient GET / status = %d, want 200", resp.StatusCode)
	}

	// Removing maria from Administrators immediately revokes her session.
	resp, err = ownerClient.PostForm(ts.URL+"/administrators", url.Values{
		"csrf":   {csrf},
		"action": {"remove"},
		"user":   {"maria"},
	})
	if err != nil {
		t.Fatalf("POST /administrators remove maria error = %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/users?ok=admin_removed" {
		t.Fatalf("POST /administrators remove maria = (%d, %q), want 303 /users?ok=admin_removed", resp.StatusCode, resp.Header.Get("Location"))
	}

	resp, err = dirClient.Get(ts.URL + "/")
	if err != nil {
		t.Fatalf("dirClient GET / after remove error = %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/login" {
		t.Fatalf("dirClient GET / after remove = (%d, %q), want 303 /login", resp.StatusCode, resp.Header.Get("Location"))
	}
}

func TestQuotaSaveAndRecordCSVDownload(t *testing.T) {
	tmpDir := t.TempDir()
	live := openTestLive(t, settings.Settings{
		Listen:        "127.0.0.1:8080",
		AdminListen:   "127.0.0.1:8081",
		AdminPassword: "admin-secret",
	})

	printsPath := filepath.Join(tmpDir, "denali-prints.jsonl")
	quotasPath := filepath.Join(tmpDir, "denali-quotas.json")
	filesDir := filepath.Join(tmpDir, "denali-archives")

	prints, err := record.OpenPrints(printsPath)
	if err != nil {
		t.Fatalf("OpenPrints: %v", err)
	}
	quotas, err := record.OpenQuotas(quotasPath)
	if err != nil {
		t.Fatalf("OpenQuotas: %v", err)
	}

	now := time.Now().UTC().Truncate(time.Second)
	if err := record.SaveFile(filesDir, "1042-1.bin", []byte("archived-spool-bytes")); err != nil {
		t.Fatalf("SaveFile: %v", err)
	}
	if err := prints.Add(record.Print{
		At:       now.Add(-time.Minute),
		User:     "maria",
		Machine:  "LAB-01",
		Document: "oficio.pdf",
		Pages:    2,
		Printer:  "HP-Sala1",
		File:     "1042-1.bin",
	}); err != nil {
		t.Fatalf("Prints.Add(maria): %v", err)
	}
	if err := prints.Add(record.Print{
		At:       now,
		User:     "joao.souza",
		Machine:  "SEC-14",
		Document: "lista.xlsx",
		Pages:    6,
		Printer:  "HP-Sala1",
		File:     "1043-2.bin",
	}); err != nil {
		t.Fatalf("Prints.Add(joao): %v", err)
	}

	book := directory.NewBook()
	book.Replace([]directory.Account{
		{User: "maria", Display: "Maria", Disabled: false},
		{User: "joao.souza", Display: "Joao Souza", Disabled: false},
	}, now)

	srv := New(config.Config{Listen: "127.0.0.1:8080", Admin: "127.0.0.1:8081"}, live, printers.NewMemory(nil), nil, desk.New(""), nil)
	srv.UseBook(book)
	srv.UsePrints(prints, filesDir)
	srv.UseQuotas(quotas)
	ts, client := newAdminTestClient(t, srv)

	csrf := signInOwner(t, client, ts.URL, "admin-secret")

	// Save account quota for maria -> 3 pages / month.
	resp, err := client.PostForm(ts.URL+"/quota", url.Values{
		"csrf":   {csrf},
		"scope":  {"account"},
		"target": {"maria"},
		"pages":  {"3"},
		"period": {"month"},
	})
	if err != nil {
		t.Fatalf("POST /quota error = %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/users?ok=quota" {
		t.Fatalf("POST /quota = (%d, %q), want 303 /users?ok=quota", resp.StatusCode, resp.Header.Get("Location"))
	}

	reopenedQuotas, err := record.OpenQuotas(quotasPath)
	if err != nil {
		t.Fatalf("OpenQuotas reload: %v", err)
	}
	if rule, ok := reopenedQuotas.RuleFor("maria"); !ok || rule.Pages != 3 || rule.Period != "month" {
		t.Fatalf("reloaded RuleFor(maria) = (%+v, %v), want 3/month", rule, ok)
	}

	resp, err = client.Get(ts.URL + "/users?ok=quota")
	if err != nil {
		t.Fatalf("GET /users?ok=quota error = %v", err)
	}
	usersBody := readBody(t, resp)
	for _, want := range []string{"Quota saved.", "2 / 3"} {
		if !strings.Contains(usersBody, want) {
			t.Fatalf("GET /users?ok=quota missing %q:\n%s", want, usersBody)
		}
	}

	// GET /record shows Download link for 1042-1.bin and File expired for missing 1043-2.bin.
	resp, err = client.Get(ts.URL + "/record")
	if err != nil {
		t.Fatalf("GET /record error = %v", err)
	}
	recBody := readBody(t, resp)
	for _, want := range []string{"/record/file?name=1042-1.bin", "File expired", "oficio.pdf", "lista.xlsx"} {
		if !strings.Contains(recBody, want) {
			t.Fatalf("GET /record missing %q:\n%s", want, recBody)
		}
	}

	// GET /record.csv?user=maria returns filtered CSV with RFC3339 timestamp.
	resp, err = client.Get(ts.URL + "/record.csv?user=maria")
	if err != nil {
		t.Fatalf("GET /record.csv error = %v", err)
	}
	csvCT := resp.Header.Get("Content-Type")
	csvCD := resp.Header.Get("Content-Disposition")
	csvBody := readBody(t, resp)
	if csvCT != "text/csv; charset=utf-8" || !strings.Contains(csvCD, "denali-prints.csv") {
		t.Fatalf("CSV headers Content-Type=%q Content-Disposition=%q", csvCT, csvCD)
	}
	if !strings.Contains(csvBody, "when,user,computer,document,pages,printer\n") {
		t.Fatalf("CSV missing header:\n%s", csvBody)
	}
	if !strings.Contains(csvBody, now.Add(-time.Minute).Format(time.RFC3339)) || !strings.Contains(csvBody, "oficio.pdf") {
		t.Fatalf("CSV missing filtered maria row:\n%s", csvBody)
	}
	if strings.Contains(csvBody, "lista.xlsx") {
		t.Fatalf("CSV unexpectedly included joao row:\n%s", csvBody)
	}

	// GET /record/file serves valid archive and rejects path traversal.
	resp, err = client.Get(ts.URL + "/record/file?name=1042-1.bin")
	if err != nil {
		t.Fatalf("GET /record/file valid error = %v", err)
	}
	fileCT := resp.Header.Get("Content-Type")
	fileBody := readBody(t, resp)
	if resp.StatusCode != http.StatusOK || fileCT != "application/octet-stream" || fileBody != "archived-spool-bytes" {
		t.Fatalf("GET /record/file = (%d, %q, %q)", resp.StatusCode, fileCT, fileBody)
	}

	resp, err = client.Get(ts.URL + "/record/file?name=../secret")
	if err != nil {
		t.Fatalf("GET /record/file traversal error = %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("GET /record/file traversal status = %d, want 404", resp.StatusCode)
	}

	// POST /access persists record_prints, keep_files, and keep_days.
	resp, err = client.PostForm(ts.URL+"/access", url.Values{
		"csrf":          {csrf},
		"listen":        {"127.0.0.1:8080"},
		"admin_listen":  {"127.0.0.1:8081"},
		"date_format":   {"iso"},
		"language":      {"en"},
		"record_prints": {"on"},
		"keep_files":    {"on"},
		"keep_days":     {"14"},
	})
	if err != nil {
		t.Fatalf("POST /access error = %v", err)
	}
	resp.Body.Close()
	saved := live.Get()
	if !saved.RecordPrints || !saved.KeepFiles || saved.KeepDays != 14 {
		t.Fatalf("saved access flags = (%v, %v, %d), want (true, true, 14)", saved.RecordPrints, saved.KeepFiles, saved.KeepDays)
	}
}

func TestSavePrintersAndEndSession(t *testing.T) {
	live := openTestLive(t, settings.Settings{
		AdminPassword: "admin-secret",
	})
	sess := session.New()
	now := time.Now().UTC()
	first, err := sess.Put("maria", `\\LAB-01`, session.OriginDomain, now.Add(time.Hour))
	if err != nil {
		t.Fatalf("Put(maria) error = %v", err)
	}
	if _, err := sess.Put("joao", "WIFI-02", session.OriginWiFi, now.Add(time.Hour)); err != nil {
		t.Fatalf("Put(joao) error = %v", err)
	}

	cat := printers.NewMemory([]printers.Printer{
		{Name: "VirtualQ"},
		{Name: "LaserJet"},
	})
	switcher := &spySwitcher{}
	srv := New(config.Config{}, live, cat, sess, desk.New(""), nil)
	srv.Watch(switcher)

	ts, client := newAdminTestClient(t, srv)
	csrf := signInOwner(t, client, ts.URL, "admin-secret")

	// Save printers selection.
	resp, err := client.PostForm(ts.URL+"/printers", url.Values{
		"csrf":    {csrf},
		"virtual": {"VirtualQ"},
		"real":    {"LaserJet"},
	})
	if err != nil {
		t.Fatalf("POST /printers error = %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/?ok=printers" {
		t.Fatalf("POST /printers = (%d, %q), want 303 /?ok=printers", resp.StatusCode, resp.Header.Get("Location"))
	}

	// Render active sessions on GET /users.
	resp, err = client.Get(ts.URL + "/users")
	if err != nil {
		t.Fatalf("GET /users error = %v", err)
	}
	body := readBody(t, resp)
	for _, want := range []string{"maria", "lab-01", "Domain", "joao", "wifi-02", "Wi-Fi", first.ID} {
		if !strings.Contains(body, want) {
			t.Fatalf("GET /users missing %q:\n%s", want, body)
		}
	}

	// Reject /sessions/end without CSRF token.
	resp, err = client.PostForm(ts.URL+"/sessions/end", url.Values{
		"id": {first.ID},
	})
	if err != nil {
		t.Fatalf("POST /sessions/end (no csrf) error = %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("POST /sessions/end (no csrf) status = %d, want 400", resp.StatusCode)
	}

	// End maria's session via /sessions/end.
	resp, err = client.PostForm(ts.URL+"/sessions/end", url.Values{
		"csrf": {csrf},
		"id":   {first.ID},
	})
	if err != nil {
		t.Fatalf("POST /sessions/end error = %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/users?ok=session" {
		t.Fatalf("POST /sessions/end = (%d, %q), want 303 /users?ok=session", resp.StatusCode, resp.Header.Get("Location"))
	}

	if sess.Allows("maria", "lab-01") {
		t.Fatalf("expected maria session on lab-01 to be ended")
	}
	if !sess.Allows("joao", "wifi-02") {
		t.Fatalf("expected joao session on wifi-02 to stay active")
	}

	resp, err = client.Get(ts.URL + "/users?ok=session")
	if err != nil {
		t.Fatalf("GET /users?ok=session error = %v", err)
	}
	after := readBody(t, resp)
	if !strings.Contains(after, "Session ended.") {
		t.Fatalf("GET /users?ok=session missing notice:\n%s", after)
	}
	if strings.Contains(after, first.ID) {
		t.Fatalf("GET /users?ok=session still rendered ended session id %q:\n%s", first.ID, after)
	}
	if !strings.Contains(after, "wifi-02") {
		t.Fatalf("GET /users?ok=session missing remaining session:\n%s", after)
	}
}
