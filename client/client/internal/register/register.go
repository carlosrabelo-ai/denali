// Package register implements the HTTP client for the workstation API.
package register

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const (
	defaultTimeout   = 10 * time.Second
	probeTimeout     = 3 * time.Second
	maxResponseBytes = 1 << 20
	tokenHeader      = "X-Denali-Token"
)

// Client calls the server workstation endpoints using an active session token.
type Client struct {
	Base  string
	HTTP  *http.Client
	Token string
}

// Line represents one printed document row in a user usage report.
type Line struct {
	When     string `json:"when"`
	Document string `json:"document"`
	Pages    uint32 `json:"pages"`
	Printer  string `json:"printer"`
}

// Report contains a user's current page count, quota limit, period, and print history.
type Report struct {
	User   string `json:"user"`
	Pages  uint32 `json:"pages"`
	Limit  uint32 `json:"limit"`
	Period string `json:"period"`
	Prints []Line `json:"prints"`
}

// Hold describes one paused job awaiting action on the print server.
type Hold struct {
	ID       uint32 `json:"id"`
	Document string `json:"document"`
	Pages    uint32 `json:"pages"`
	Reason   string `json:"reason"`
}

// Reachable reports whether base responds to an HTTP GET on "/" without following redirects.
func Reachable(ctx context.Context, base string) bool {
	trimmed := strings.TrimRight(strings.TrimSpace(base), "/")
	if trimmed == "" {
		return false
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, trimmed+"/", nil)
	if err != nil {
		return false
	}

	probe := &http.Client{
		Timeout: probeTimeout,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	res, err := probe.Do(req)
	if err != nil {
		return false
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, maxResponseBytes))
	_ = res.Body.Close()
	return true
}

func (c Client) post(ctx context.Context, path string, payload any, out any) error {
	base := strings.TrimRight(strings.TrimSpace(c.Base), "/")
	if base == "" {
		return errors.New("server address is empty")
	}

	var body io.Reader
	if payload != nil {
		encoded, err := json.Marshal(payload)
		if err != nil {
			return err
		}
		body = bytes.NewReader(encoded)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+path, body)
	if err != nil {
		return err
	}
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token := strings.TrimSpace(c.Token); token != "" {
		req.Header.Set(tokenHeader, token)
	}

	httpClient := c.HTTP
	if httpClient == nil {
		httpClient = &http.Client{Timeout: defaultTimeout}
	}

	res, err := httpClient.Do(req)
	if err != nil {
		return err
	}
	reply, readErr := io.ReadAll(io.LimitReader(res.Body, maxResponseBytes))
	_ = res.Body.Close()
	if readErr != nil {
		return readErr
	}

	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return fmt.Errorf("server returned %d: %s", res.StatusCode, strings.TrimSpace(string(reply)))
	}
	if out != nil {
		if err := json.Unmarshal(reply, out); err != nil {
			return err
		}
	}
	return nil
}

// Domain registers a domain-joined workstation session and returns its token.
func (c Client) Domain(ctx context.Context, user, machine string) (string, error) {
	req := struct {
		User    string `json:"user"`
		Machine string `json:"machine"`
	}{
		User:    user,
		Machine: machine,
	}
	var resp struct {
		Token string `json:"token"`
	}
	if err := c.post(ctx, "/api/domain", req, &resp); err != nil {
		return "", err
	}
	token := strings.TrimSpace(resp.Token)
	if token == "" {
		return "", errors.New("server did not return a token")
	}
	return token, nil
}

// WiFi registers a credential-authenticated workstation session and returns its token.
func (c Client) WiFi(ctx context.Context, user, password, machine string) (string, error) {
	req := struct {
		User     string `json:"user"`
		Password string `json:"password"`
		Machine  string `json:"machine"`
	}{
		User:     user,
		Password: password,
		Machine:  machine,
	}
	var resp struct {
		Token string `json:"token"`
	}
	if err := c.post(ctx, "/api/login", req, &resp); err != nil {
		return "", err
	}
	token := strings.TrimSpace(resp.Token)
	if token == "" {
		return "", errors.New("server did not return a token")
	}
	return token, nil
}

// Online renews the active workstation session TTL on the server.
func (c Client) Online(ctx context.Context) error {
	return c.post(ctx, "/api/online", nil, nil)
}

// Open requests a single-use browser handoff URL for opening the release station.
func (c Client) Open(ctx context.Context) (string, error) {
	var resp struct {
		URL string `json:"url"`
	}
	if err := c.post(ctx, "/api/open", nil, &resp); err != nil {
		return "", err
	}
	addr := strings.TrimSpace(resp.URL)
	if addr == "" {
		return "", errors.New("the server did not return an address")
	}
	return addr, nil
}

// Logout terminates the workstation session associated with Client.Token.
func (c Client) Logout(ctx context.Context) error {
	return c.post(ctx, "/api/logout", nil, nil)
}

// Held fetches paused print jobs matching the active user and workstation.
func (c Client) Held(ctx context.Context) ([]Hold, error) {
	var resp struct {
		Jobs []Hold `json:"jobs"`
	}
	if err := c.post(ctx, "/api/held", nil, &resp); err != nil {
		return nil, err
	}
	if resp.Jobs == nil {
		return []Hold{}, nil
	}
	return resp.Jobs, nil
}

// Usage retrieves the user's current print quota usage and recent print lines.
func (c Client) Usage(ctx context.Context) (Report, error) {
	var rep Report
	if err := c.post(ctx, "/api/usage", nil, &rep); err != nil {
		return Report{}, err
	}
	if rep.Prints == nil {
		rep.Prints = []Line{}
	}
	return rep, nil
}
