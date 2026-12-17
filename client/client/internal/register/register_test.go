package register

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDomainPostsUserAndMachine(t *testing.T) {
	var gotPath string
	var gotMethod string
	var gotBody struct {
		User    string `json:"user"`
		Machine string `json:"machine"`
	}

	replyStatus := http.StatusOK
	replyBody := `{"ok":true,"token":"tok-domain-1"}`

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotMethod = r.Method
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &gotBody)
		w.WriteHeader(replyStatus)
		_, _ = io.WriteString(w, replyBody)
	}))
	defer srv.Close()

	c := Client{Base: srv.URL + "/"}
	token, err := c.Domain(context.Background(), "maria", "LAB-01")
	if err != nil {
		t.Fatalf("Domain() error = %v", err)
	}
	if gotMethod != http.MethodPost || gotPath != "/api/domain" {
		t.Fatalf("request = %s %s, want POST /api/domain", gotMethod, gotPath)
	}
	if gotBody.User != "maria" || gotBody.Machine != "LAB-01" {
		t.Fatalf("payload = %+v, want maria on LAB-01", gotBody)
	}
	if token != "tok-domain-1" {
		t.Fatalf("token = %q, want tok-domain-1", token)
	}

	replyBody = `{"ok":true,"token":"  "}`
	if _, err := c.Domain(context.Background(), "maria", "LAB-01"); err == nil || err.Error() != "server did not return a token" {
		t.Fatalf("empty token error = %v, want %q", err, "server did not return a token")
	}

	replyStatus = http.StatusUnauthorized
	replyBody = `{"ok":false,"error":"account not allowed"}`
	if _, err := c.Domain(context.Background(), "maria", "LAB-01"); err == nil || !strings.HasPrefix(err.Error(), "server returned 401:") {
		t.Fatalf("401 error = %v, want prefix %q", err, "server returned 401:")
	}
}

func TestOnlineSendsTheSessionToken(t *testing.T) {
	var gotToken string
	var gotPath string
	status := http.StatusOK
	body := `{"ok":true}`

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotToken = r.Header.Get(tokenHeader)
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}))
	defer srv.Close()

	c := Client{Base: srv.URL, Token: "tok-live-9"}
	if err := c.Online(context.Background()); err != nil {
		t.Fatalf("Online() error = %v", err)
	}
	if gotPath != "/api/online" || gotToken != "tok-live-9" {
		t.Fatalf("got path=%q token=%q, want /api/online and tok-live-9", gotPath, gotToken)
	}

	status = http.StatusUnauthorized
	body = "unauthorized"
	err := c.Online(context.Background())
	if err == nil || err.Error() != "server returned 401: unauthorized" {
		t.Fatalf("Online() 401 error = %v, want %q", err, "server returned 401: unauthorized")
	}
}

func TestWiFiSendsPasswordOnce(t *testing.T) {
	type seenCall struct {
		method string
		path   string
		token  string
		body   string
	}
	var calls []seenCall
	redirectHits := 0

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		calls = append(calls, seenCall{
			method: r.Method,
			path:   r.URL.Path,
			token:  r.Header.Get(tokenHeader),
			body:   string(raw),
		})
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/":
			http.Redirect(w, r, "/login", http.StatusFound)
		case r.Method == http.MethodGet && r.URL.Path == "/login":
			redirectHits++
			w.WriteHeader(http.StatusOK)
		case r.URL.Path == "/api/login":
			_, _ = io.WriteString(w, `{"ok":true,"token":"tok-wifi-42"}`)
		case r.URL.Path == "/api/usage":
			_, _ = io.WriteString(w, `{"ok":true,"user":"maria","pages":12,"limit":100,"period":"month","prints":[{"when":"2026-12-17 09:00","document":"oficio.pdf","pages":4,"printer":"LaserJet"}]}`)
		case r.URL.Path == "/api/online", r.URL.Path == "/api/logout":
			_, _ = io.WriteString(w, `{"ok":true}`)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	ctx := context.Background()
	if !Reachable(ctx, srv.URL) {
		t.Fatalf("Reachable(%q) = false, want true", srv.URL)
	}
	if redirectHits != 0 {
		t.Fatalf("Reachable followed redirect (%d hits to /login)", redirectHits)
	}
	if Reachable(ctx, "http://127.0.0.1:1") {
		t.Fatalf("Reachable on closed port returned true")
	}

	c := Client{Base: srv.URL}
	token, err := c.WiFi(ctx, "maria", "secret-pass", "WIFI-03")
	if err != nil {
		t.Fatalf("WiFi() error = %v", err)
	}
	if token != "tok-wifi-42" {
		t.Fatalf("token = %q, want tok-wifi-42", token)
	}

	c.Token = token
	if err := c.Online(ctx); err != nil {
		t.Fatalf("Online() error = %v", err)
	}
	rep, err := c.Usage(ctx)
	if err != nil {
		t.Fatalf("Usage() error = %v", err)
	}
	if rep.User != "maria" || rep.Pages != 12 || rep.Limit != 100 || rep.Period != "month" || len(rep.Prints) != 1 || rep.Prints[0].Document != "oficio.pdf" {
		t.Fatalf("unexpected usage report: %+v", rep)
	}
	if err := c.Logout(ctx); err != nil {
		t.Fatalf("Logout() error = %v", err)
	}

	passwordCount := 0
	for _, call := range calls {
		if strings.Contains(call.body, "secret-pass") {
			passwordCount++
			if call.path != "/api/login" {
				t.Fatalf("password sent to %s, want only /api/login", call.path)
			}
		}
		if call.path == "/api/online" || call.path == "/api/usage" || call.path == "/api/logout" {
			if call.token != "tok-wifi-42" {
				t.Fatalf("%s sent token %q, want tok-wifi-42", call.path, call.token)
			}
		}
	}
	if passwordCount != 1 {
		t.Fatalf("password sent %d times, want 1", passwordCount)
	}
}

func TestHeldAndOpen(t *testing.T) {
	heldBody := `{"ok":true,"jobs":[{"id":41,"document":"prova.pdf","pages":6,"reason":"quota"}]}`
	openBody := `{"ok":true,"url":"http://127.0.0.1:8080/enter?ticket=abc123"}`

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/held":
			_, _ = io.WriteString(w, heldBody)
		case "/api/open":
			_, _ = io.WriteString(w, openBody)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	ctx := context.Background()
	c := Client{Base: srv.URL, Token: "tok-1"}

	jobs, err := c.Held(ctx)
	if err != nil {
		t.Fatalf("Held() error = %v", err)
	}
	if len(jobs) != 1 || jobs[0].ID != 41 || jobs[0].Document != "prova.pdf" || jobs[0].Pages != 6 || jobs[0].Reason != "quota" {
		t.Fatalf("Held() = %+v, unexpected items", jobs)
	}

	heldBody = `{"ok":true,"jobs":null}`
	jobs, err = c.Held(ctx)
	if err != nil {
		t.Fatalf("Held() null jobs error = %v", err)
	}
	if jobs == nil || len(jobs) != 0 {
		t.Fatalf("Held() null jobs = %#v, want non-nil empty slice", jobs)
	}

	url, err := c.Open(ctx)
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	if url != "http://127.0.0.1:8080/enter?ticket=abc123" {
		t.Fatalf("Open() = %q, unexpected URL", url)
	}

	openBody = `{"ok":true,"url":""}`
	if _, err := c.Open(ctx); err == nil || err.Error() != "the server did not return an address" {
		t.Fatalf("Open() empty error = %v, want %q", err, "the server did not return an address")
	}
}
