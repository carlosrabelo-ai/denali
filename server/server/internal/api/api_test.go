package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/carlosrabelo/denali/server/server/internal/directory"
	"github.com/carlosrabelo/denali/server/server/internal/pass"
	"github.com/carlosrabelo/denali/server/server/internal/session"
)

type errDir struct {
	err error
}

func (d errDir) Enabled(context.Context, string) (bool, error) { return false, d.err }
func (d errDir) Authenticate(context.Context, string, string) error {
	return d.err
}
func (d errDir) Ping(context.Context) error                                { return d.err }
func (d errDir) Sync(context.Context, string) ([]directory.Account, error) { return nil, d.err }

func assertAPIHeaders(t *testing.T, resp *http.Response) {
	t.Helper()
	checks := map[string]string{
		"Content-Type":           "application/json; charset=utf-8",
		"X-Content-Type-Options": "nosniff",
		"Cache-Control":          "no-store",
	}
	for k, want := range checks {
		if got := resp.Header.Get(k); got != want {
			t.Fatalf("header %s = %q, want %q", k, got, want)
		}
	}
}

func postJSON(t *testing.T, client *http.Client, targetURL, token, body string) (int, string, *http.Response) {
	t.Helper()
	req, err := http.NewRequest(http.MethodPost, targetURL, strings.NewReader(body))
	if err != nil {
		t.Fatalf("NewRequest error = %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set(tokenHeader, token)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("Do(%s) error = %v", targetURL, err)
	}
	assertAPIHeaders(t, resp)
	raw, err := io.ReadAll(resp.Body)
	resp.Body.Close()
	if err != nil {
		t.Fatalf("ReadAll error = %v", err)
	}
	return resp.StatusCode, string(raw), resp
}

func TestDomainAndWiFi(t *testing.T) {
	sessions := session.New()
	srv := &Server{
		Dir:      directory.Demo(),
		Sessions: sessions,
	}
	ts := httptest.NewServer(srv)
	defer ts.Close()
	client := ts.Client()

	// Non-POST returns 405.
	getResp, err := client.Get(ts.URL + "/api/domain")
	if err != nil {
		t.Fatalf("GET /api/domain error = %v", err)
	}
	assertAPIHeaders(t, getResp)
	getResp.Body.Close()
	if getResp.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("GET /api/domain status = %d, want 405", getResp.StatusCode)
	}

	// Invalid JSON and missing user/machine return 400.
	code, _, _ := postJSON(t, client, ts.URL+"/api/domain", "", "{")
	if code != http.StatusBadRequest {
		t.Fatalf("invalid JSON status = %d, want 400", code)
	}
	code, body, _ := postJSON(t, client, ts.URL+"/api/domain", "", `{"user":"maria","machine":""}`)
	if code != http.StatusBadRequest || !strings.Contains(body, "user and machine are required") {
		t.Fatalf("missing machine = (%d, %s), want 400", code, body)
	}

	// Valid enabled domain login issues token with OriginDomain.
	code, body, _ = postJSON(t, client, ts.URL+"/api/domain", "", `{"user":"SCHOOL\\maria","machine":"\\\\LAB-01"}`)
	if code != http.StatusOK {
		t.Fatalf("POST /api/domain valid = (%d, %s)", code, body)
	}
	var domTok tokenResponse
	if err := json.Unmarshal([]byte(body), &domTok); err != nil || !domTok.Ok || domTok.Token == "" {
		t.Fatalf("unexpected domain response: %s (%v)", body, err)
	}
	if sess, ok := sessions.Get(domTok.Token); !ok || sess.Origin != session.OriginDomain || sess.Machine != "lab-01" {
		t.Fatalf("stored domain session = (%+v, %v)", sess, ok)
	}

	// Disabled account on /api/domain returns 401.
	code, body, _ = postJSON(t, client, ts.URL+"/api/domain", "", `{"user":"direcao","machine":"DIR-02"}`)
	if code != http.StatusUnauthorized || !strings.Contains(body, "account not allowed") {
		t.Fatalf("disabled domain = (%d, %s), want 401", code, body)
	}

	// Valid Wi-Fi login issues token with OriginWiFi.
	code, body, _ = postJSON(t, client, ts.URL+"/api/login", "", `{"user":"joao.souza","password":"joao","machine":"SEC-14"}`)
	if code != http.StatusOK {
		t.Fatalf("POST /api/login valid = (%d, %s)", code, body)
	}
	var wifiTok tokenResponse
	if err := json.Unmarshal([]byte(body), &wifiTok); err != nil || !wifiTok.Ok || wifiTok.Token == "" {
		t.Fatalf("unexpected login response: %s (%v)", body, err)
	}
	if sess, ok := sessions.Get(wifiTok.Token); !ok || sess.Origin != session.OriginWiFi || sess.Machine != "sec-14" {
		t.Fatalf("stored wifi session = (%+v, %v)", sess, ok)
	}

	// Invalid Wi-Fi credentials return 401.
	code, _, _ = postJSON(t, client, ts.URL+"/api/login", "", `{"user":"maria","password":"wrong","machine":"LAB-02"}`)
	if code != http.StatusUnauthorized {
		t.Fatalf("wrong password = %d, want 401", code)
	}

	// Logout revokes the machine session.
	code, _, _ = postJSON(t, client, ts.URL+"/api/logout", wifiTok.Token, "{}")
	if code != http.StatusOK {
		t.Fatalf("POST /api/logout = %d, want 200", code)
	}
	if sessions.Allows("joao.souza", "sec-14") {
		t.Fatal("expected /api/logout to revoke machine session")
	}

	// Directory outage returns 503.
	downSrv := &Server{Dir: errDir{err: errors.New("ldap down")}, Sessions: sessions}
	downTS := httptest.NewServer(downSrv)
	defer downTS.Close()
	code, body, _ = postJSON(t, downTS.Client(), downTS.URL+"/api/domain", "", `{"user":"maria","machine":"LAB-03"}`)
	if code != http.StatusServiceUnavailable || !strings.Contains(body, "directory unavailable") {
		t.Fatalf("down directory = (%d, %s), want 503", code, body)
	}
}

func TestOnlineAndUsageUseTheSessionToken(t *testing.T) {
	sessions := session.New()
	srv := &Server{
		Dir:      directory.Demo(),
		Sessions: sessions,
		Usage: func(user string) Report {
			return Report{
				Ok:     true,
				User:   user,
				Pages:  4,
				Limit:  20,
				Period: "month",
				Prints: []Line{
					{When: "2026-04-20 09:00", Document: "oficio.pdf", Pages: 4, Printer: "HP-Sala1"},
				},
			}
		},
	}
	ts := httptest.NewServer(srv)
	defer ts.Close()
	client := ts.Client()

	for _, endpoint := range []string{"/api/online", "/api/usage", "/api/held", "/api/open", "/api/logout"} {
		code, _, _ := postJSON(t, client, ts.URL+endpoint, "", "{}")
		if code != http.StatusUnauthorized {
			t.Fatalf("%s without token = %d, want 401", endpoint, code)
		}
	}

	_, tokBody, _ := postJSON(t, client, ts.URL+"/api/login", "", `{"user":"maria","password":"maria","machine":"LAB-01"}`)
	var tok tokenResponse
	_ = json.Unmarshal([]byte(tokBody), &tok)

	code, body, _ := postJSON(t, client, ts.URL+"/api/online", tok.Token, "{}")
	if code != http.StatusOK || !strings.Contains(body, `"ok":true`) {
		t.Fatalf("POST /api/online = (%d, %s)", code, body)
	}

	code, body, _ = postJSON(t, client, ts.URL+"/api/usage", tok.Token, "{}")
	if code != http.StatusOK {
		t.Fatalf("POST /api/usage = (%d, %s)", code, body)
	}
	var rep Report
	if err := json.Unmarshal([]byte(body), &rep); err != nil {
		t.Fatalf("Unmarshal Report error = %v", err)
	}
	if !rep.Ok || rep.User != "maria" || rep.Pages != 4 || rep.Limit != 20 || len(rep.Prints) != 1 || rep.Prints[0].Document != "oficio.pdf" {
		t.Fatalf("unexpected Report: %+v", rep)
	}
}

func TestEachLoginGetsANewToken(t *testing.T) {
	sessions := session.New()
	srv := &Server{
		Dir:      directory.Demo(),
		Sessions: sessions,
	}
	ts := httptest.NewServer(srv)
	defer ts.Close()
	client := ts.Client()

	_, b1, _ := postJSON(t, client, ts.URL+"/api/domain", "", `{"user":"maria","machine":"LAB-01"}`)
	_, b2, _ := postJSON(t, client, ts.URL+"/api/login", "", `{"user":"maria","password":"maria","machine":"LAB-01"}`)

	var t1, t2 tokenResponse
	_ = json.Unmarshal([]byte(b1), &t1)
	_ = json.Unmarshal([]byte(b2), &t2)

	if t1.Token == "" || t2.Token == "" || t1.Token == t2.Token {
		t.Fatalf("expected distinct tokens, got %q and %q", t1.Token, t2.Token)
	}

	code, _, _ := postJSON(t, client, ts.URL+"/api/online", t1.Token, "{}")
	if code != http.StatusUnauthorized {
		t.Fatalf("previous token status = %d, want 401", code)
	}
	code, _, _ = postJSON(t, client, ts.URL+"/api/online", t2.Token, "{}")
	if code != http.StatusOK {
		t.Fatalf("latest token status = %d, want 200", code)
	}
}

func TestOpenUsesTheSignedInAccount(t *testing.T) {
	sessions := session.New()
	passes := pass.New()
	srv := &Server{
		Dir:      directory.Demo(),
		Sessions: sessions,
		Passes:   passes,
		Page:     func() string { return "http://127.0.0.1:8080" },
	}
	ts := httptest.NewServer(srv)
	defer ts.Close()
	client := ts.Client()

	_, tokBody, _ := postJSON(t, client, ts.URL+"/api/login", "", `{"user":"joao.souza","password":"joao","machine":"SEC-14"}`)
	var tok tokenResponse
	_ = json.Unmarshal([]byte(tokBody), &tok)

	code, body, _ := postJSON(t, client, ts.URL+"/api/open", tok.Token, "{}")
	if code != http.StatusOK {
		t.Fatalf("POST /api/open = (%d, %s)", code, body)
	}
	var open openResponse
	if err := json.Unmarshal([]byte(body), &open); err != nil || !open.Ok {
		t.Fatalf("Unmarshal open response: %s (%v)", body, err)
	}

	parsed, err := url.Parse(open.URL)
	if err != nil {
		t.Fatalf("url.Parse(%q) error = %v", open.URL, err)
	}
	if parsed.Path != "/enter" || parsed.Host != "127.0.0.1:8080" {
		t.Fatalf("unexpected open URL: %q", open.URL)
	}
	ticketID := parsed.Query().Get("ticket")
	ticket, ok := passes.Take(ticketID)
	if !ok || ticket.User != "joao.souza" {
		t.Fatalf("passes.Take(%q) = (%+v, %v), want joao.souza", ticketID, ticket, ok)
	}
	if _, ok := passes.Take(ticketID); ok {
		t.Fatal("expected single-use ticket to be consumed")
	}
}

func TestHeldFiltersUserAndMachine(t *testing.T) {
	sessions := session.New()
	jobs := []HeldJob{
		{ID: 1042, User: `SCHOOL\Maria`, Machine: `\\LAB-01`, Document: "match.pdf", Pages: 2, Reason: "blocked"},
		{ID: 1043, User: "maria", Machine: "LAB-02", Document: "other-machine.pdf", Pages: 1, Reason: "quota"},
		{ID: 1044, User: "joao.souza", Machine: "LAB-01", Document: "other-user.pdf", Pages: 3, Reason: "disabled"},
	}
	srv := &Server{
		Dir:      directory.Demo(),
		Sessions: sessions,
		Held:     func() []HeldJob { return jobs },
	}
	ts := httptest.NewServer(srv)
	defer ts.Close()
	client := ts.Client()

	_, tokBody, _ := postJSON(t, client, ts.URL+"/api/domain", "", `{"user":"maria","machine":"LAB-01"}`)
	var tok tokenResponse
	_ = json.Unmarshal([]byte(tokBody), &tok)

	code, body, _ := postJSON(t, client, ts.URL+"/api/held", tok.Token, "{}")
	if code != http.StatusOK {
		t.Fatalf("POST /api/held = (%d, %s)", code, body)
	}
	var res heldResponse
	if err := json.Unmarshal([]byte(body), &res); err != nil {
		t.Fatalf("Unmarshal held response error = %v", err)
	}
	if !res.Ok || len(res.Jobs) != 1 || res.Jobs[0].ID != 1042 || res.Jobs[0].Document != "match.pdf" || res.Jobs[0].Reason != "blocked" {
		t.Fatalf("unexpected filtered jobs: %+v", res)
	}

	// Empty held list serializes as [] rather than null.
	jobs = nil
	code, body, _ = postJSON(t, client, ts.URL+"/api/held", tok.Token, "{}")
	if code != http.StatusOK || !strings.Contains(body, `"jobs":[]`) {
		t.Fatalf("empty /api/held = (%d, %s), want jobs:[]", code, body)
	}
}
