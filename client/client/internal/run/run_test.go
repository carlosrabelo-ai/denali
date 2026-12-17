package run

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/carlosrabelo/denali/client/client/internal/config"
	"github.com/carlosrabelo/denali/client/client/internal/register"
)

func TestRunRenewsAndReauthenticatesOn401(t *testing.T) {
	var (
		mu             sync.Mutex
		loginCount     int
		onlineCount    int
		loggedOut      bool
		readyTokens    []string
		reauthedClosed bool
		srvErr         string
	)
	reauthed := make(chan struct{})

	recordErr := func(msg string) {
		if srvErr == "" {
			srvErr = msg
		}
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/login":
			raw, _ := io.ReadAll(r.Body)
			var req struct {
				User     string `json:"user"`
				Password string `json:"password"`
				Machine  string `json:"machine"`
			}
			_ = json.Unmarshal(raw, &req)

			mu.Lock()
			if req.User != "maria" || req.Password != "secret" || req.Machine != "LAB-01" {
				recordErr(fmt.Sprintf("unexpected login payload: %+v", req))
			}
			loginCount++
			token := fmt.Sprintf("tok-%d", loginCount)
			mu.Unlock()

			_, _ = fmt.Fprintf(w, `{"ok":true,"token":%q}`, token)

		case "/api/online":
			tok := r.Header.Get("X-Denali-Token")
			mu.Lock()
			onlineCount++
			n := onlineCount
			switch {
			case n == 1:
				if tok != "tok-1" {
					recordErr(fmt.Sprintf("online #1 token = %q, want tok-1", tok))
				}
				mu.Unlock()
				_, _ = io.WriteString(w, `{"ok":true}`)
			case n == 2:
				if tok != "tok-1" {
					recordErr(fmt.Sprintf("online #2 token = %q, want tok-1", tok))
				}
				mu.Unlock()
				w.WriteHeader(http.StatusUnauthorized)
				_, _ = io.WriteString(w, `{"ok":false,"error":"unauthorized"}`)
			default:
				if tok != "tok-2" {
					recordErr(fmt.Sprintf("online #%d token = %q, want tok-2", n, tok))
				}
				if !reauthedClosed {
					reauthedClosed = true
					close(reauthed)
				}
				mu.Unlock()
				_, _ = io.WriteString(w, `{"ok":true}`)
			}

		case "/api/logout":
			tok := r.Header.Get("X-Denali-Token")
			mu.Lock()
			if tok != "tok-2" {
				recordErr(fmt.Sprintf("logout token = %q, want tok-2", tok))
			}
			loggedOut = true
			mu.Unlock()
			_, _ = io.WriteString(w, `{"ok":true}`)

		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	cfg := config.Config{
		Server:   srv.URL,
		Machine:  "LAB-01",
		User:     "maria",
		Password: "secret",
		WiFi:     true,
		Interval: 15 * time.Millisecond,
		Ready: func(c register.Client) {
			mu.Lock()
			readyTokens = append(readyTokens, c.Token)
			mu.Unlock()
		},
	}

	done := make(chan error, 1)
	go func() {
		done <- Run(ctx, cfg)
	}()

	select {
	case <-reauthed:
	case err := <-done:
		t.Fatalf("Run exited early: %v", err)
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for 401 re-authentication")
	}

	cancel()
	if err := <-done; err != nil {
		t.Fatalf("Run() error = %v, want nil", err)
	}

	mu.Lock()
	defer mu.Unlock()
	if srvErr != "" {
		t.Fatal(srvErr)
	}
	if loginCount != 2 {
		t.Fatalf("loginCount = %d, want 2", loginCount)
	}
	if !loggedOut {
		t.Fatal("expected logout call on shutdown")
	}
	if len(readyTokens) != 2 || readyTokens[0] != "tok-1" || readyTokens[1] != "tok-2" {
		t.Fatalf("readyTokens = %v, want [tok-1 tok-2]", readyTokens)
	}
}

func TestRunNotifiesHeldJobOnce(t *testing.T) {
	var (
		mu          sync.Mutex
		heldPolls   int
		notifiedIDs = make(map[uint32]int)
		pollsDone   bool
	)
	pollsReached := make(chan struct{})
	noticeEvent := make(chan struct{}, 16)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/login":
			_, _ = io.WriteString(w, `{"ok":true,"token":"tok-held"}`)
		case "/api/online":
			_, _ = io.WriteString(w, `{"ok":true}`)
		case "/api/held":
			mu.Lock()
			heldPolls++
			n := heldPolls
			if n >= 6 && !pollsDone {
				pollsDone = true
				close(pollsReached)
			}
			mu.Unlock()

			switch {
			case n <= 3:
				_, _ = io.WriteString(w, `{"ok":true,"jobs":[{"id":101,"document":"prova.pdf","pages":5,"reason":"quota"}]}`)
			case n == 4:
				_, _ = io.WriteString(w, `{"ok":true,"jobs":[]}`)
			default:
				_, _ = io.WriteString(w, `{"ok":true,"jobs":[{"id":102,"document":"lista.pdf","pages":2,"reason":"blocked"}]}`)
			}
		case "/api/logout":
			_, _ = io.WriteString(w, `{"ok":true}`)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	cfg := config.Config{
		Server:   srv.URL,
		Machine:  "LAB-01",
		User:     "maria",
		Password: "secret",
		WiFi:     true,
		Interval: 15 * time.Millisecond,
		Notice: func(items []register.Hold) {
			mu.Lock()
			for _, item := range items {
				notifiedIDs[item.ID]++
			}
			mu.Unlock()
			noticeEvent <- struct{}{}
		},
	}

	done := make(chan error, 1)
	go func() {
		done <- Run(ctx, cfg)
	}()

	select {
	case <-pollsReached:
	case err := <-done:
		t.Fatalf("Run exited early: %v", err)
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for held polls")
	}

	// Wait for both asynchronous Notice callbacks to finish recording.
	for i := 0; i < 2; i++ {
		select {
		case <-noticeEvent:
		case <-time.After(3 * time.Second):
			t.Fatalf("timed out waiting for notice %d", i+1)
		}
	}

	cancel()
	if err := <-done; err != nil {
		t.Fatalf("Run() error = %v, want nil", err)
	}

	mu.Lock()
	defer mu.Unlock()
	if notifiedIDs[101] != 1 {
		t.Fatalf("job 101 notified %d times, want 1", notifiedIDs[101])
	}
	if notifiedIDs[102] != 1 {
		t.Fatalf("job 102 notified %d times, want 1", notifiedIDs[102])
	}
	if len(notifiedIDs) != 2 {
		t.Fatalf("notifiedIDs = %v, want only jobs 101 and 102", notifiedIDs)
	}
}
