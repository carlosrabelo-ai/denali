package web

import (
	"context"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/carlosrabelo/denali/server/server/internal/desk"
	"github.com/carlosrabelo/denali/server/server/internal/directory"
	"github.com/carlosrabelo/denali/server/server/internal/forward"
	"github.com/carlosrabelo/denali/server/server/internal/job"
	"github.com/carlosrabelo/denali/server/server/internal/pass"
	"github.com/carlosrabelo/denali/server/server/internal/printers"
	"github.com/carlosrabelo/denali/server/server/internal/record"
	"github.com/carlosrabelo/denali/server/server/internal/settings"
	"github.com/carlosrabelo/denali/server/server/internal/spool"
)

func newTestClient(t *testing.T, srv http.Handler) (*httptest.Server, *http.Client) {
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
		t.Fatalf("csrf token input not found in html:\n%s", html)
	}
	rest := html[idx+len(marker):]
	end := strings.IndexByte(rest, '"')
	if end < 0 {
		t.Fatalf("unterminated csrf token attribute")
	}
	return rest[:end]
}

func readBody(t *testing.T, resp *http.Response) string {
	t.Helper()
	defer resp.Body.Close()
	buf := make([]byte, 0, 4096)
	tmp := make([]byte, 1024)
	for {
		n, err := resp.Body.Read(tmp)
		if n > 0 {
			buf = append(buf, tmp[:n]...)
		}
		if err != nil {
			break
		}
	}
	return string(buf)
}

func signIn(t *testing.T, client *http.Client, baseURL, password string) string {
	t.Helper()
	resp, err := client.Get(baseURL + "/login")
	if err != nil {
		t.Fatalf("GET /login error = %v", err)
	}
	csrf := extractCSRF(t, readBody(t, resp))

	form := url.Values{}
	form.Set("csrf", csrf)
	form.Set("password", password)
	resp, err = client.PostForm(baseURL+"/login", form)
	if err != nil {
		t.Fatalf("POST /login error = %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/" {
		t.Fatalf("POST /login status=%d loc=%q, want 303 /", resp.StatusCode, resp.Header.Get("Location"))
	}
	return csrf
}

func assertSecurityHeaders(t *testing.T, resp *http.Response) {
	t.Helper()
	checks := map[string]string{
		"Content-Type":           "text/html; charset=utf-8",
		"X-Content-Type-Options": "nosniff",
		"Referrer-Policy":        "no-referrer",
		"Cache-Control":          "no-store",
	}
	for k, want := range checks {
		if got := resp.Header.Get(k); got != want {
			t.Fatalf("header %s = %q, want %q", k, got, want)
		}
	}
}

func TestHomeListsHeldJob(t *testing.T) {
	item := job.Job{ID: 1042, Printer: "Denali", User: "maria", Machine: "LAB-01", Document: "oficio.pdf", TotalPages: 2, Status: job.StatusPaused}
	q := spool.NewMemory(item)
	board := desk.New("Denali")
	board.Sync([]job.Job{item})

	srv := New(q, board)
	srv.UsePassword(func() string { return "denali" })
	ts, client := newTestClient(t, srv)

	csrf := signIn(t, client, ts.URL, "denali")
	if csrf == "" {
		t.Fatal("expected non-empty CSRF token")
	}

	resp, err := client.Get(ts.URL + "/")
	if err != nil {
		t.Fatalf("GET / error = %v", err)
	}
	assertSecurityHeaders(t, resp)
	body := readBody(t, resp)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET / status = %d, want 200", resp.StatusCode)
	}
	for _, want := range []string{`http-equiv="refresh"`, "Denali", "maria", "LAB-01", "oficio.pdf"} {
		if !strings.Contains(body, want) {
			t.Fatalf("home HTML missing %q:\n%s", want, body)
		}
	}
}

func TestReleaseCopiesToRealPrinter(t *testing.T) {
	item := job.Job{ID: 1042, Printer: "Denali", User: "maria", Machine: "LAB-01", Document: "oficio.pdf", TotalPages: 2, Status: job.StatusPaused}
	q := spool.NewMemory(item)
	board := desk.New("Denali")
	board.Sync([]job.Job{item})
	cat := printers.NewMemory(nil)

	live, err := settings.Open(filepath.Join(t.TempDir(), "denali-settings.json"))
	if err != nil {
		t.Fatalf("settings.Open() error = %v", err)
	}
	if err := live.Save(settings.Settings{Virtual: "Denali", Real: "HP-Sala1"}); err != nil {
		t.Fatalf("live.Save() error = %v", err)
	}
	fwd := &forward.Forwarder{
		Queue:   q,
		Catalog: cat,
		Live:    live,
		Board:   board,
	}

	srv := New(q, board)
	srv.UsePassword(func() string { return "denali" })
	srv.UseRelease(fwd.Send)
	ts, client := newTestClient(t, srv)

	csrf := signIn(t, client, ts.URL, "denali")
	form := url.Values{}
	form.Set("csrf", csrf)
	form.Set("id", "1042")
	resp, err := client.PostForm(ts.URL+"/release", form)
	if err != nil {
		t.Fatalf("POST /release error = %v", err)
	}
	assertSecurityHeaders(t, resp)
	resp.Body.Close()

	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/?ok=released" {
		t.Fatalf("POST /release status=%d loc=%q, want 303 /?ok=released", resp.StatusCode, resp.Header.Get("Location"))
	}
	sent := cat.Sent()
	if len(sent) != 1 || sent[0].Job.ID != 1042 || sent[0].Dest != "HP-Sala1" {
		t.Fatalf("cat.Sent() = %+v, want job 1042 -> HP-Sala1", sent)
	}
	jobs, _ := q.Jobs(context.Background())
	if len(jobs) != 0 {
		t.Fatalf("remaining queue jobs = %+v, want empty", jobs)
	}
}

func TestCancelDeletesJob(t *testing.T) {
	item := job.Job{ID: 1043, Printer: "Denali", User: "joao.souza", Document: "lista.xlsx", Status: job.StatusPaused}
	q := spool.NewMemory(item)
	board := desk.New("Denali")
	board.Sync([]job.Job{item})

	srv := New(q, board)
	srv.UsePassword(func() string { return "denali" })
	ts, client := newTestClient(t, srv)

	csrf := signIn(t, client, ts.URL, "denali")
	form := url.Values{}
	form.Set("csrf", csrf)
	form.Set("id", "1043")
	resp, err := client.PostForm(ts.URL+"/cancel", form)
	if err != nil {
		t.Fatalf("POST /cancel error = %v", err)
	}
	assertSecurityHeaders(t, resp)
	resp.Body.Close()

	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/?ok=cancelled" {
		t.Fatalf("POST /cancel status=%d loc=%q, want 303 /?ok=cancelled", resp.StatusCode, resp.Header.Get("Location"))
	}
	jobs, _ := q.Jobs(context.Background())
	if len(jobs) != 0 {
		t.Fatalf("remaining jobs = %+v, want empty", jobs)
	}
	entries, events := board.Snapshot()
	if len(entries) != 0 || len(events) != 1 || events[0].Action != "cancelled" {
		t.Fatalf("board snapshot = (entries:%d events:%+v), want 0 held + cancelled event", len(entries), events)
	}
}

func TestRejectsMissingCSRF(t *testing.T) {
	item := job.Job{ID: 1042, Printer: "Denali", Status: job.StatusPaused}
	q := spool.NewMemory(item)
	board := desk.New("Denali")
	board.Sync([]job.Job{item})

	srv := New(q, board)
	srv.UsePassword(func() string { return "denali" })
	ts, client := newTestClient(t, srv)

	signIn(t, client, ts.URL, "denali")
	form := url.Values{}
	form.Set("id", "1042")
	resp, err := client.PostForm(ts.URL+"/cancel", form)
	if err != nil {
		t.Fatalf("POST /cancel without csrf error = %v", err)
	}
	assertSecurityHeaders(t, resp)
	body := readBody(t, resp)
	if resp.StatusCode != http.StatusBadRequest || !strings.Contains(body, "expired session") {
		t.Fatalf("missing CSRF response = (%d, %q), want 400 expired session", resp.StatusCode, body)
	}
	jobs, _ := q.Jobs(context.Background())
	if len(jobs) != 1 {
		t.Fatalf("job should still exist after rejected CSRF")
	}
}

func TestPasswordGatesTheStation(t *testing.T) {
	srv := New(spool.NewMemory(), desk.New("Denali"))
	secret := ""
	srv.UsePassword(func() string { return secret })
	ts, client := newTestClient(t, srv)

	// Unauthenticated GET / redirects to /login.
	resp, err := client.Get(ts.URL + "/")
	if err != nil {
		t.Fatalf("GET / error = %v", err)
	}
	assertSecurityHeaders(t, resp)
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/login" {
		t.Fatalf("unauthenticated GET / status=%d loc=%q, want 303 /login", resp.StatusCode, resp.Header.Get("Location"))
	}

	// Empty station password never signs in.
	resp, err = client.Get(ts.URL + "/login")
	if err != nil {
		t.Fatalf("GET /login error = %v", err)
	}
	csrf := extractCSRF(t, readBody(t, resp))

	form := url.Values{}
	form.Set("csrf", csrf)
	form.Set("password", "")
	resp, err = client.PostForm(ts.URL+"/login", form)
	if err != nil {
		t.Fatalf("POST /login empty password error = %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/login?err=1" {
		t.Fatalf("empty password login = (%d, %q), want 303 /login?err=1", resp.StatusCode, resp.Header.Get("Location"))
	}

	// Valid password opens station, wrong password is rejected, logout revokes session.
	secret = "denali"
	form.Set("password", "wrong")
	resp, err = client.PostForm(ts.URL+"/login", form)
	if err != nil {
		t.Fatalf("POST /login wrong password error = %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/login?err=1" {
		t.Fatalf("wrong password login = (%d, %q), want 303 /login?err=1", resp.StatusCode, resp.Header.Get("Location"))
	}

	csrf = signIn(t, client, ts.URL, "denali")
	form = url.Values{}
	form.Set("csrf", csrf)
	resp, err = client.PostForm(ts.URL+"/logout", form)
	if err != nil {
		t.Fatalf("POST /logout error = %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/login" {
		t.Fatalf("POST /logout = (%d, %q), want 303 /login", resp.StatusCode, resp.Header.Get("Location"))
	}

	resp, err = client.Get(ts.URL + "/")
	if err != nil {
		t.Fatalf("GET / after logout error = %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/login" {
		t.Fatalf("GET / after logout = (%d, %q), want 303 /login", resp.StatusCode, resp.Header.Get("Location"))
	}
}

func TestHomeRendersReasonTag(t *testing.T) {
	heldJob := job.Job{
		ID:         1044,
		Printer:    "Denali",
		User:       "direcao",
		Machine:    "DIR-02",
		Document:   "comunicado.docx",
		TotalPages: 1,
		Status:     job.StatusPaused,
	}
	spoolJob := job.Job{
		ID:         1045,
		Printer:    "Denali",
		User:       "maria",
		Machine:    "LAB-01",
		Document:   "aula.pdf",
		TotalPages: 0,
		Status:     job.StatusSpooling,
	}
	q := spool.NewMemory(heldJob, spoolJob)
	board := desk.New("Denali")
	board.Sync([]job.Job{heldJob, spoolJob})
	board.SetNotes(map[uint32]string{1044: "disabled"})

	lang := "en"
	srv := New(q, board)
	srv.UsePassword(func() string { return "denali" })
	srv.UseLanguage(func() string { return lang })
	ts, client := newTestClient(t, srv)

	signIn(t, client, ts.URL, "denali")

	resp, err := client.Get(ts.URL + "/")
	if err != nil {
		t.Fatalf("GET / (en) error = %v", err)
	}
	body := readBody(t, resp)
	if !strings.Contains(body, `<span class="tag warn">Account disabled</span>`) {
		t.Fatalf("expected English reason tag in HTML:\n%s", body)
	}
	if !strings.Contains(body, `<span class="tag">Receiving</span>`) {
		t.Fatalf("expected English receiving tag in HTML:\n%s", body)
	}

	lang = "pt"
	resp, err = client.Get(ts.URL + "/")
	if err != nil {
		t.Fatalf("GET / (pt) error = %v", err)
	}
	body = readBody(t, resp)
	if !strings.Contains(body, `<span class="tag warn">Conta desativada</span>`) {
		t.Fatalf("expected Portuguese reason tag in HTML:\n%s", body)
	}
	if !strings.Contains(body, `<span class="tag">Recebendo</span>`) {
		t.Fatalf("expected Portuguese receiving tag in HTML:\n%s", body)
	}
}

func TestLDAPReplacesStationPassword(t *testing.T) {
	srv := New(spool.NewMemory(), desk.New("Denali"))
	srv.UsePassword(func() string { return "denali" })
	srv.UseDirectory(func() directory.Directory { return directory.Demo() })
	ts, client := newTestClient(t, srv)

	resp, err := client.Get(ts.URL + "/login")
	if err != nil {
		t.Fatalf("GET /login error = %v", err)
	}
	loginHTML := readBody(t, resp)
	if !strings.Contains(loginHTML, `name="user"`) {
		t.Fatalf("expected directory username input in /login HTML:\n%s", loginHTML)
	}
	csrf := extractCSRF(t, loginHTML)

	for _, attempt := range []url.Values{
		{"csrf": {csrf}, "password": {"denali"}},
		{"csrf": {csrf}, "user": {"maria"}, "password": {"denali"}},
	} {
		resp, err = client.PostForm(ts.URL+"/login", attempt)
		if err != nil {
			t.Fatalf("POST /login error = %v", err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/login?err=1" {
			t.Fatalf("station password attempt = (%d, %q), want 303 /login?err=1", resp.StatusCode, resp.Header.Get("Location"))
		}
	}

	resp, err = client.PostForm(ts.URL+"/login", url.Values{
		"csrf":     {csrf},
		"user":     {"maria"},
		"password": {"maria"},
	})
	if err != nil {
		t.Fatalf("POST /login directory error = %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/" {
		t.Fatalf("POST /login directory = (%d, %q), want 303 /", resp.StatusCode, resp.Header.Get("Location"))
	}
}

func TestDirectoryUserSeesOnlyTheirJobs(t *testing.T) {
	mariaJob := job.Job{ID: 1042, Printer: "Denali", User: "maria", Machine: "LAB-01", Document: "oficio.pdf", TotalPages: 2, Status: job.StatusPaused}
	joaoJob := job.Job{ID: 1043, Printer: "Denali", User: "joao.souza", Machine: "SEC-14", Document: "lista.xlsx", TotalPages: 6, Status: job.StatusPaused}
	dirJob := job.Job{ID: 1044, Printer: "Denali", User: "direcao", Machine: "DIR-02", Document: "aviso.docx", TotalPages: 1, Status: job.StatusPaused}

	q := spool.NewMemory(mariaJob, joaoJob, dirJob)
	board := desk.New("Denali")
	board.Sync([]job.Job{mariaJob, joaoJob, dirJob})

	srv := New(q, board)
	srv.UseDirectory(func() directory.Directory { return directory.Demo() })
	srv.UseStaff(func(user string) bool { return strings.EqualFold(user, "maria") })
	srv.UseAdminURL(func() string { return "http://127.0.0.1:8081" })

	ts, userClient := newTestClient(t, srv)
	resp, err := userClient.Get(ts.URL + "/login")
	if err != nil {
		t.Fatalf("GET /login error = %v", err)
	}
	userCSRF := extractCSRF(t, readBody(t, resp))

	resp, err = userClient.PostForm(ts.URL+"/login", url.Values{
		"csrf":     {userCSRF},
		"user":     {"joao.souza"},
		"password": {"joao"},
	})
	if err != nil {
		t.Fatalf("POST /login(joao.souza) error = %v", err)
	}
	resp.Body.Close()

	resp, err = userClient.Get(ts.URL + "/")
	if err != nil {
		t.Fatalf("user GET / error = %v", err)
	}
	homeBody := readBody(t, resp)
	if !strings.Contains(homeBody, "Showing only your own print jobs.") {
		t.Fatalf("non-admin view missing station.own notice:\n%s", homeBody)
	}
	if !strings.Contains(homeBody, "lista.xlsx") {
		t.Fatalf("non-admin view missing own job:\n%s", homeBody)
	}
	for _, forbidden := range []string{"oficio.pdf", "aviso.docx", "http://127.0.0.1:8081"} {
		if strings.Contains(homeBody, forbidden) {
			t.Fatalf("non-admin view leaked %q:\n%s", forbidden, homeBody)
		}
	}

	// Non-admin cannot release or cancel Maria's job 1042.
	for _, action := range []string{"/release", "/cancel"} {
		resp, err = userClient.PostForm(ts.URL+action, url.Values{
			"csrf": {userCSRF},
			"id":   {"1042"},
		})
		if err != nil {
			t.Fatalf("POST %s forbidden error = %v", action, err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/?ok=failed" {
			t.Fatalf("non-admin POST %s on other job = (%d, %q), want 303 /?ok=failed", action, resp.StatusCode, resp.Header.Get("Location"))
		}
	}

	// Non-admin CAN cancel own job 1043.
	resp, err = userClient.PostForm(ts.URL+"/cancel", url.Values{
		"csrf": {userCSRF},
		"id":   {"1043"},
	})
	if err != nil {
		t.Fatalf("POST /cancel own error = %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/?ok=cancelled" {
		t.Fatalf("non-admin POST /cancel own job = (%d, %q), want 303 /?ok=cancelled", resp.StatusCode, resp.Header.Get("Location"))
	}

	// Directory admin Maria sees all remaining jobs and the Administration link.
	_, adminClient := newTestClient(t, srv)
	resp, err = adminClient.Get(ts.URL + "/login")
	if err != nil {
		t.Fatalf("admin GET /login error = %v", err)
	}
	adminCSRF := extractCSRF(t, readBody(t, resp))

	resp, err = adminClient.PostForm(ts.URL+"/login", url.Values{
		"csrf":     {adminCSRF},
		"user":     {"maria"},
		"password": {"maria"},
	})
	if err != nil {
		t.Fatalf("POST /login(maria) error = %v", err)
	}
	resp.Body.Close()

	resp, err = adminClient.Get(ts.URL + "/")
	if err != nil {
		t.Fatalf("admin GET / error = %v", err)
	}
	adminHome := readBody(t, resp)
	if strings.Contains(adminHome, "Showing only your own print jobs.") {
		t.Fatalf("admin view unexpectedly showed station.own notice")
	}
	for _, want := range []string{"oficio.pdf", "aviso.docx", "http://127.0.0.1:8081"} {
		if !strings.Contains(adminHome, want) {
			t.Fatalf("admin view missing %q:\n%s", want, adminHome)
		}
	}

	// Directory admin CAN act on another user's job (direcao's 1044).
	resp, err = adminClient.PostForm(ts.URL+"/cancel", url.Values{
		"csrf": {adminCSRF},
		"id":   {"1044"},
	})
	if err != nil {
		t.Fatalf("admin POST /cancel error = %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/?ok=cancelled" {
		t.Fatalf("admin POST /cancel = (%d, %q), want 303 /?ok=cancelled", resp.StatusCode, resp.Header.Get("Location"))
	}
}

func TestUsageShowsTheSignedInAccount(t *testing.T) {
	// Shared station-password session receives shared-session notice.
	sharedSrv := New(spool.NewMemory(), desk.New("Denali"))
	sharedSrv.UsePassword(func() string { return "denali" })
	sharedTS, sharedClient := newTestClient(t, sharedSrv)
	signIn(t, sharedClient, sharedTS.URL, "denali")

	resp, err := sharedClient.Get(sharedTS.URL + "/usage")
	if err != nil {
		t.Fatalf("shared GET /usage error = %v", err)
	}
	sharedBody := readBody(t, resp)
	if !strings.Contains(sharedBody, "Usage is available only when signed in with a directory account.") {
		t.Fatalf("expected shared usage notice, got:\n%s", sharedBody)
	}

	// Signed-in directory account receives quota stats and print history.
	srv := New(spool.NewMemory(), desk.New("Denali"))
	srv.UseDirectory(func() directory.Directory { return directory.Demo() })

	var limit uint32 = 10
	srv.UseSpend(func(user string) Spend {
		if !strings.EqualFold(user, "maria") {
			t.Fatalf("UseSpend called with unexpected user %q", user)
		}
		return Spend{
			Pages:  4,
			Limit:  limit,
			Period: "month",
			Items: []record.Print{
				{
					At:       time.Date(2026, 4, 15, 10, 0, 0, 0, time.UTC),
					User:     "maria",
					Machine:  "LAB-01",
					Document: "oficio.pdf",
					Pages:    4,
					Printer:  "HP-Sala1",
				},
			},
		}
	})

	ts, client := newTestClient(t, srv)
	resp, err = client.Get(ts.URL + "/login")
	if err != nil {
		t.Fatalf("GET /login error = %v", err)
	}
	csrf := extractCSRF(t, readBody(t, resp))
	resp, err = client.PostForm(ts.URL+"/login", url.Values{
		"csrf":     {csrf},
		"user":     {"maria"},
		"password": {"maria"},
	})
	if err != nil {
		t.Fatalf("POST /login error = %v", err)
	}
	resp.Body.Close()

	resp, err = client.Get(ts.URL + "/usage")
	if err != nil {
		t.Fatalf("GET /usage error = %v", err)
	}
	body := readBody(t, resp)
	for _, want := range []string{"maria", ">4<", ">10<", "This month", "oficio.pdf", "HP-Sala1"} {
		if !strings.Contains(body, want) {
			t.Fatalf("/usage missing %q:\n%s", want, body)
		}
	}

	limit = 0
	resp, err = client.Get(ts.URL + "/usage")
	if err != nil {
		t.Fatalf("GET /usage no-limit error = %v", err)
	}
	body = readBody(t, resp)
	if !strings.Contains(body, "No limit") {
		t.Fatalf("/usage missing No limit when Limit == 0:\n%s", body)
	}
}

func TestReleaseEnforcesQuotaAndReportsRemainingPages(t *testing.T) {
	item := job.Job{ID: 1042, Printer: "Denali", User: "maria", Machine: "LAB-01", Document: "oficio.pdf", TotalPages: 2, Status: job.StatusPaused}
	q := spool.NewMemory(item)
	board := desk.New("Denali")
	board.Sync([]job.Job{item})

	released := 0
	var remaining uint32 = 1

	srv := New(q, board)
	srv.UsePassword(func() string { return "denali" })
	srv.UseRelease(func(context.Context, job.Job) error {
		released++
		return nil
	})
	srv.UsePermit(func(job.Job) (bool, string) {
		return false, "quota"
	})
	srv.UseRemain(func(user string) (uint32, bool) {
		return remaining, true
	})

	ts, client := newTestClient(t, srv)
	csrf := signIn(t, client, ts.URL, "denali")

	resp, err := client.PostForm(ts.URL+"/release", url.Values{
		"csrf": {csrf},
		"id":   {"1042"},
	})
	if err != nil {
		t.Fatalf("POST /release (left=1) error = %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/?ok=quota&left=1" {
		t.Fatalf("POST /release (left=1) = (%d, %q), want 303 /?ok=quota&left=1", resp.StatusCode, resp.Header.Get("Location"))
	}
	if released != 0 {
		t.Fatalf("release called %d times on quota denial, want 0", released)
	}

	resp, err = client.Get(ts.URL + "/?ok=quota&left=1")
	if err != nil {
		t.Fatalf("GET /?ok=quota&left=1 error = %v", err)
	}
	body := readBody(t, resp)
	if !strings.Contains(body, "Page quota exceeded. Remaining pages: 1.") {
		t.Fatalf("missing quota_left notice:\n%s", body)
	}

	remaining = 0
	resp, err = client.PostForm(ts.URL+"/release", url.Values{
		"csrf": {csrf},
		"id":   {"1042"},
	})
	if err != nil {
		t.Fatalf("POST /release (left=0) error = %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/?ok=quota" {
		t.Fatalf("POST /release (left=0) = (%d, %q), want 303 /?ok=quota", resp.StatusCode, resp.Header.Get("Location"))
	}

	resp, err = client.Get(ts.URL + "/?ok=quota")
	if err != nil {
		t.Fatalf("GET /?ok=quota error = %v", err)
	}
	body = readBody(t, resp)
	if !strings.Contains(body, "Page quota reached. This job cannot be released.") {
		t.Fatalf("missing quota notice:\n%s", body)
	}
}

func TestEnterOpensTheAccountWithoutAPassword(t *testing.T) {
	mariaJob := job.Job{ID: 1042, Printer: "Denali", User: "maria", Machine: "LAB-01", Document: "oficio.pdf", TotalPages: 2, Status: job.StatusPaused}
	joaoJob := job.Job{ID: 1043, Printer: "Denali", User: "joao.souza", Machine: "SEC-14", Document: "lista.xlsx", TotalPages: 6, Status: job.StatusPaused}
	q := spool.NewMemory(mariaJob, joaoJob)
	board := desk.New("Denali")
	board.Sync([]job.Job{mariaJob, joaoJob})

	passes := pass.New()
	ticket := passes.Issue(pass.Ticket{User: "maria"})

	srv := New(q, board)
	srv.UsePasses(passes)
	ts, client := newTestClient(t, srv)

	resp, err := client.Get(ts.URL + "/enter?ticket=" + ticket)
	if err != nil {
		t.Fatalf("GET /enter error = %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/" {
		t.Fatalf("GET /enter = (%d, %q), want 303 /", resp.StatusCode, resp.Header.Get("Location"))
	}

	var hasSession bool
	for _, c := range resp.Cookies() {
		if c.Name == sessionCookie && c.Value != "" {
			hasSession = true
		}
	}
	if !hasSession {
		t.Fatal("expected denali_session cookie from /enter")
	}

	resp, err = client.Get(ts.URL + "/")
	if err != nil {
		t.Fatalf("GET / after /enter error = %v", err)
	}
	homeBody := readBody(t, resp)
	if resp.StatusCode != http.StatusOK || !strings.Contains(homeBody, "oficio.pdf") || strings.Contains(homeBody, "lista.xlsx") {
		t.Fatalf("expected maria's filtered view after /enter, got (%d):\n%s", resp.StatusCode, homeBody)
	}

	// Reusing the same single-use ticket or passing an invalid one redirects to /login.
	for _, target := range []string{"/enter?ticket=" + ticket, "/enter?ticket=invalid", "/enter"} {
		resp, err = client.Get(ts.URL + target)
		if err != nil {
			t.Fatalf("GET %s error = %v", target, err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/login" {
			t.Fatalf("GET %s = (%d, %q), want 303 /login", target, resp.StatusCode, resp.Header.Get("Location"))
		}
	}
}
