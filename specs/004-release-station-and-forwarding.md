# 004 — Release station and forwarding

- Status: `done`
- Depends on: `002, 003`

## Goal

Serve the bilingual web release station on `--listen` so an operator can sign in with the station password and release held jobs to the real printer (on Linux CUPS or `--demo`) or cancel them.

## Invariants

From [000-constitution.md](000-constitution.md):
- Every response sets `Content-Type: text/html; charset=utf-8`, `X-Content-Type-Options: nosniff`, `Referrer-Policy: no-referrer`, and `Cache-Control: no-store`.
- An empty station password NEVER opens the release station (`open()` returns `false`; `accept` rejects empty secrets).
- All state-changing POST routes verify the `denali_csrf` cookie against the `csrf` form field in constant time (`crypto/subtle.ConstantTimeCompare` over SHA-256 digests) and bound request bodies to `64 KiB` (`1<<16`).
- `desk.Board` retains at most `20` recent actions (newest first) and preserves each held job's original `HeldAt` timestamp across polling snapshots.
- When `Forwarder.Send` fails, the virtual job is NOT deleted and stays held on the queue and board.
- `en.json` and `pt.json` maintain identical key sets at all times (`TestCatalogsMatch`).

## Behavior

### 1. Printer Catalog & Linux CUPS Backend (`server/server/internal/printers`)

```go
type Printer struct {
	Name   string
	Shared bool
	Driver string
}

type Catalog interface {
	List(ctx context.Context) ([]Printer, error)
	EnsureShared(ctx context.Context, name string) error
	Send(ctx context.Context, item job.Job, dest string) error
}
```

- **`Memory`** (`memory.go`, `pdf.go`): Thread-safe catalog for `--demo` and tests (`NewMemory`, `SetOutputDir` writing one PDF per released job in `--demo`, `List`, `EnsureShared` error `"set the virtual queue name"`, `Send` error `"real printer is not configured"`, `Capture` returning `[]byte("demo")`, `Sent`).
- **`CUPS`** (`system_other.go`, `//go:build !windows`): `System() Catalog` returns `CUPS{}` implementing `List` (`cups.List`), `EnsureShared` (`cups.Ensure`), `Send` (`cups.Queue.Move` via `lpmove`), and `Capture` (`nil, nil`).
- **`system_windows.go`** (`//go:build windows`): minimal placeholder `System() Catalog` returning `NewMemory(nil)` (or explicit error catalog) until `006` implements the Win32 `Windows` catalog, keeping `make build` (`build-linux` + `build-windows`) green.

### 2. Station Board & Forwarding (`desk`, `forward`)

- **`desk.Board`** (`server/server/internal/desk`):
  - `maxEvents = 20`, `Entry{Job, HeldAt, Note}`, `Event{At, ID, User, Document, Action}`.
  - `New`, `Printer`, `Rename`, `Sync` (preserves `HeldAt`, hides IDs in `released` until absent from snapshot), `Note`, `Finish`, `SetNotes`, `Snapshot` (sorted oldest `HeldAt` / ascending `ID` for held jobs; newest first for events).
- **`forward.Forwarder`** (`server/server/internal/forward`):
  - Fields: `Queue`, `Catalog`, `Live`, `Board`, `Virtual` (plus optional `Prints`, `Record`, `Keep`, `Files` hooks wired in `009`).
  - `Send(ctx, item)`: checks `Live != nil && Catalog != nil && Queue != nil` (`"forwarding unavailable"`) and `Real != ""` (`"real printer is not configured"`); uses `Queue.Move(ctx, item.ID, dest)` when implemented (CUPS fast-path) else `Catalog.Send` + `Queue.Delete`; records `Board.Note(item, "forwarded")`.

### 3. Localization & Stylesheet (`i18n`, `ui`)

- **`i18n`** (`server/server/internal/i18n`): Embeds `en.json` and `pt.json`; `Normalize(lang)` (`"pt"` if prefix `"pt"`, else `"en"`); `T(lang, key)` with English fallback. Initial key set covers `brand`, `nav.*`, `lang.*`, `station.*`, `login.*`, `col.*`, `tag.receiving`, `action.*`, `event.*`, `empty.held`, `history.*`, and station `notice.*` (`released`, `cancelled`, `failed`). `pt.json` translates every key to Brazilian Portuguese.
- **`ui`** (`server/server/internal/ui`): Embeds `theme.css` (`var Style = template.CSS(theme)`), including responsive `@media (max-width: 700px)` stacked table layout (`td::before { content: attr(data-label); }`).

### 4. Release Station Web Server (`server/server/internal/web`)

- `Server` (`New(queue, board)`), cookies `denali_session` (`12h`, `HttpOnly`, `SameSite=Lax`) and `denali_csrf` (`32` hex chars).
- Hooks: `UsePassword`, `UseRelease`, `UseLanguage`, `UseDate`, `UseAdminURL`, `SetPrinter` (plus directory/quota/pass hooks added in `008`–`010`).
- Routes:
  - `GET /login` / `POST /login`: verifies CSRF (`400 "expired session"`), compares password against `secret()` in constant time (`sameSecret`), redirects `/login?err=1` on failure or `/` with cookie on success.
  - `GET /`: requires valid session (else `303` `/login`). Renders `<meta http-equiv="refresh" content="5;url=/">`, printer name, waiting count, total pages, `?ok=...` notice, held-job table (`receiving` tag if `Job.Spooling()`, **Release** button, **Cancel** button with JS `confirm(...)`), and 20-entry history formatted via `stamp.Format`.
  - `POST /release`: verifies CSRF, looks up job, invokes `release(ctx, item)`, redirects `/?ok=released` (or `/?ok=failed`).
  - `POST /cancel`: verifies CSRF, calls `queue.Delete(ctx, id)`, calls `board.Finish(id, "cancelled")`, redirects `/?ok=cancelled` (or `/?ok=failed`).
  - `POST /logout`: verifies CSRF, removes session, expires cookie (`MaxAge: -1`), redirects `/login`.
- Wire `printers.System()` (or `printers.NewMemory` in `--demo`), `desk.Board`, `forward.Forwarder`, `web.Server`, and HTTP listener (`cfg.Listen`, `ReadHeaderTimeout: 5s`, `ReadTimeout: 15s`, `WriteTimeout: 30s`, `3s` shutdown) into `station.Run`, connecting `agent.Watch(board)` and `spool.Follow`'s `onSwitch`.

## Acceptance

- `server/server/internal/printers/memory_test.go`: `TestEnsureShared`.
- `server/server/internal/desk/desk_test.go`: `TestRenameDropsHeldJobs`, `TestSyncAndFinish`, `TestSyncKeepsHeldAt`, `TestFinishCapsHistory`.
- `server/server/internal/forward/forward_test.go`: `TestSendDeletesVirtualJob`.
- `server/server/internal/i18n/i18n_test.go`: `TestFallbackToEnglish`, `TestCatalogsMatch`.
- `server/server/internal/web/web_test.go`: `TestHomeListsHeldJob`, `TestReleaseCopiesToRealPrinter`, `TestCancelDeletesJob`, `TestRejectsMissingCSRF`, `TestPasswordGatesTheStation`.
- Human checkpoint: start `./server/bin/denali --demo --log -`, open `http://127.0.0.1:8080`, sign in with password `denali`, release job `1042` (`oficio.pdf`), cancel job `1043`, and observe `[FORWARDED]` in the log and updated history on `/`.
- `make test && make quality` pass.

## Out of scope

- Administration HTTP server, printer selection UI, and live listener rebind (`005`).
- Windows Win32 spooler and Windows service (`006`).
- Active Directory / LDAP sync, user blocks, quotas, and client API (`007`..`010`).

## Tasks

Check a box only in the change that implements that task. One change implements one task and stops. Set this spec to `done` in [INDEX.md](INDEX.md) only when every box is checked. Prefer one git commit per task. Keep each task atomic — do not join independent deliverables with "and".

- [x] 004.1 Printer catalog and Linux CUPS catalog (`printers`) — implement `server/server/internal/printers/{catalog,memory,system_other}.go` and `memory_test.go`, verified by `go test -v ./server/internal/printers`.
- [x] 004.2 Station board (`desk`) — implement `server/server/internal/desk/desk.go` and `desk_test.go`, verified by `go test -v ./server/internal/desk`.
- [x] 004.3 Job forwarder (`forward`) — implement `server/server/internal/forward/forward.go` and `forward_test.go`, verified by `go test -v ./server/internal/forward`.
- [x] 004.4 Localization and stylesheet (`i18n`, `ui`) — implement `server/server/internal/i18n/{i18n.go,en.json,pt.json}` (`i18n_test.go`) and `server/server/internal/ui/{ui.go,theme.css}`, verified by `go test -v ./server/internal/i18n`.
- [x] 004.5 Release station web UI (`web`) — implement `server/server/internal/web/{web,auth,action}.go`, `page.html`, and `web_test.go`, verified by `go test -v ./server/internal/web`.
- [x] 004.6 Wire Release Station into `station.Run` — serve `web.Server` on `cfg.Listen` with `agent.Watch(board)` and `forward.Forwarder`, verified by signing into `http://127.0.0.1:8080` in `--demo` and `make test && make quality`.
