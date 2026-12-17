# 011 — Client registration and session loop

- Status: `implementing`
- Depends on: `002, 010`

## Goal

Detect the workstation user and Active Directory domain membership, register and renew sessions against the Denali server API with automatic re-authentication on 401, and notify on held jobs.

## Invariants

From [000-constitution.md](000-constitution.md):
- Every client package compiles under Go 1.20.14 for Windows 7 (`windows/amd64`, `CGO_ENABLED=0`) as well as Linux.
- On a non-domain workstation (`!identity.Joined()`), the client MUST verify `register.Reachable` before prompting for or sending a password.
- The password is sent once over `POST /api/login` and is NEVER stored on disk or written to logs.
- Every client API request after login carries `X-Denali-Token`.
- All client-side HTTP error strings are English (`"server did not return a token"`, `"the server did not return an address"`, `"server returned %d: %s"`).
- Each held job ID triggers `cfg.Notice` at most once per session loop unless cleared.

## Behavior

### 1. OS Identity & Domain Detection (`client/client/internal/identity`)

- `Current() (string, error)` and `Joined() bool`:
  - `identity_windows.go` (`//go:build windows`):
    - `current()`: calls `windows.GetUserNameEx(windows.NameSamCompatible, ...)` (resizing buffer on `ERROR_MORE_DATA`) returning `DOMAIN\user`; errors `"Windows user: %w"` or `"Windows user is empty"`.
    - `joined()`: calls `netapi32.dll` `NetGetJoinInformation` and `NetApiBufferFree`, returning `true` when status equals `NetSetupDomainName` (`3`).
  - `identity_other.go` (`//go:build !windows`):
    - `current()`: calls `os/user.Current()`, returning `who.Username` (`"no session user"` if empty).
    - `joined()`: returns `false`.

### 2. HTTP Registration Client (`client/client/internal/register`)

```go
type Client struct {
	Base  string
	HTTP  *http.Client
	Token string
}

type Line struct {
	When     string `json:"when"`
	Document string `json:"document"`
	Pages    uint32 `json:"pages"`
	Printer  string `json:"printer"`
}

type Report struct {
	User   string `json:"user"`
	Pages  uint32 `json:"pages"`
	Limit  uint32 `json:"limit"`
	Period string `json:"period"`
	Prints []Line `json:"prints"`
}

type Hold struct {
	ID       uint32 `json:"id"`
	Document string `json:"document"`
	Pages    uint32 `json:"pages"`
	Reason   string `json:"reason"`
}
```

- `Reachable(ctx context.Context, base string) bool`: issues a `3s` `GET <base>/` request with `CheckRedirect` returning `http.ErrUseLastResponse`; returns `true` on any HTTP response, `false` on transport error.
- `Client` methods (all `POST` JSON, `10s` default timeout, `1 MiB` response read cap, setting `X-Denali-Token` when `Token != ""`, returning `fmt.Errorf("server returned %d: %s", res.StatusCode, strings.TrimSpace(string(reply)))` on non-2xx):
  - `Domain(ctx, user, machine) (string, error)` -> `POST /api/domain` (requires non-empty `token`, else `"server did not return a token"`).
  - `WiFi(ctx, user, password, machine) (string, error)` -> `POST /api/login`.
  - `Online(ctx) error` -> `POST /api/online`.
  - `Open(ctx) (string, error)` -> `POST /api/open` (requires non-empty `url`, else `"the server did not return an address"`).
  - `Logout(ctx) error` -> `POST /api/logout`.
  - `Held(ctx) ([]Hold, error)` -> `POST /api/held` (normalizes nil slice to `[]Hold{}`).
  - `Usage(ctx) (Report, error)` -> `POST /api/usage`.

### 3. Client Config Callbacks & Session Loop (`client/client/internal/{config,run}`)

- Extend `config.Config` with `Ready func(register.Client)` and `Notice func([]register.Hold)`.
- `run.Run(ctx context.Context, cfg config.Config) error`:
  1. Resolves `user := strings.TrimSpace(cfg.User)` via `identity.Current()` if empty.
  2. Sets `wifi := cfg.WiFi || !identity.Joined()`. If `wifi && password == ""`, verifies `register.Reachable(ctx, cfg.Server)` (`"server did not answer"` if unreachable), then reads password from stdin with localized prompt (`LANG` prefix `"pt"` -> `"Senha de %s:"`, else `"Password for %s:"`; `"empty password"` if blank).
  3. Authenticates via `once(...)` (`Domain` or `WiFi`), stores `client.Token`, and invokes `cfg.Ready(client)` when `!cfg.Report`.
  4. If `cfg.Report` is true, prints usage report, logs out (`3s` timeout), and returns.
  5. Logs `"session registered for %s on %s"`.
  6. Polls `client.Held(ctx)` immediately and on every `cfg.Interval` tick: passes unseen `Hold` items (`seen[item.ID]`) asynchronously to `cfg.Notice(fresh)`.
  7. On every `cfg.Interval` tick, calls `client.Online(ctx)`: non-401 errors log `"renew session: %v"` and keep the current token; 401 errors (`strings.Contains(err.Error(), "returned 401")`) clear `Token`, re-run `once(...)`, update `Token`, and invoke `cfg.Ready(client)`.
  8. On `ctx.Done()`, calls `client.Logout` with a `3s` timeout and returns `nil`.

## Acceptance

- `client/client/internal/register/register_test.go`: `TestDomainPostsUserAndMachine`, `TestOnlineSendsTheSessionToken`, `TestWiFiSendsPasswordOnce`, `TestHeldAndOpen`.
- `client/client/internal/run/run_test.go`: `TestRunRenewsAndReauthenticatesOn401`, `TestRunNotifiesHeldJobOnce`.
- `make -C client test && make -C client quality` and `cd client && GOOS=windows GOARCH=amd64 go vet ./...` pass.
- Test-only checkpoint justified because this spec builds the pure client registration prerequisite before the interactive tray binary in `012`.

## Out of scope

- Single-instance coordination, native dialogs, system tray icon, local HTTP panel, and `panel.Run` entry point (`012`).
- Public bilingual documentation (`013`).

## Tasks

Check a box only in the change that implements that task. One change implements one task and stops. Set this spec to `done` in [INDEX.md](INDEX.md) only when every box is checked. Prefer one git commit per task. Keep each task atomic — do not join independent deliverables with "and".

- [x] 011.1 OS identity and domain join detection (`identity`) — implement `client/client/internal/identity/{identity,identity_other,identity_windows}.go`, verified by `GOOS=windows GOARCH=amd64 go vet ./...` and `go vet ./client/...`.
- [ ] 011.2 HTTP registration client (`register`) — implement `client/client/internal/register/register.go` and `register_test.go`, verified by `go test -v ./client/internal/register`.
- [ ] 011.3 Session renewal and held-job loop (`run`) — extend `config.Config` with `Ready`/`Notice` callbacks and implement `client/client/internal/run/run.go`, verified by `go vet ./client/...`.
- [ ] 011.4 Session loop unit tests — add `client/client/internal/run/run_test.go` covering 401 re-authentication and one-time held-job notices, verified by `make -C client test && make -C client quality`.
