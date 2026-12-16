# 005 — Printer administration and live settings

- Status: `implementing`
- Depends on: `002, 003, 004`

## Goal

Serve the isolated administration web interface on `--admin` so an operator can sign in as `owner`, list queues, create and share the virtual queue, switch printers live, change station/admin listen addresses, and configure language, date format, and passwords.

## Invariants

From [000-constitution.md](000-constitution.md):
- The administration server listens on `--admin` (`AdminListen`) and NEVER accepts the station password or shares cookies with the release station (`denali_admin` and `denali_admin_csrf`).
- The local administration account is `owner` (`AdminPassword`); empty passwords NEVER authenticate.
- Passwords (`admin_password`, `station_password`) are NEVER echoed in HTML; leaving a password input blank keeps the existing password.
- Live address changes in Access verify `listen != admin_listen` and bind the new listener BEFORE persisting, applying immediately without restarting `denali`.
- Switching the virtual queue via `Switcher.Use` updates `spool.Follow` immediately and resets `hold.Tracker` and `desk.Board`.

## Behavior

### 1. Administration Server Core (`server/server/internal/admin`)

```go
type Switcher interface {
	Use(name string) error
}

type Binder interface {
	Listen(addr string) error
	ListenAdmin(addr string) error
}
```

- Constructor & wiring: `New(cfg, live, catalog, sessions, board, dir)` (`sessions` and `dir` may be nil until `008`/`010`), `Watch(queues Switcher)`, `Bind(binder Binder)`, `UseStationURL(urlFn)`.
- Authentication (`admin/auth.go`):
  - `const ownerUser = "owner"`, `sessionCookie = "denali_admin"`, `csrfCookie = "denali_admin_csrf"`, `sessionLength = 12 * time.Hour`.
  - `GET /login` / `POST /login`: rejects empty `user` or `password`; matches `owner` against `live.Get().AdminPassword` in constant time (`sameSecret`); redirects `/login?err=1` on failure.
  - All authenticated routes redirect `303` to `/login` when session is missing/expired; all `POST` handlers verify CSRF (`1<<16` body cap, `400 "expired session"`).
- Initial Administration Tabs (`admin/admin.go`, `admin/admin.html`):
  1. **Printers** (`GET /`, `POST /printers`):
     - Populates `<datalist id="queues">` from `catalog.List(ctx)`.
     - Form fields: `virtual` (Shared virtual queue), `real` (Real printer), buttons **Save** (`action=save`) and **Create and share the virtual queue** (`action=share`, calling `catalog.EnsureShared(ctx, virtual)`).
     - Calls `queues.Use(virtual)`; on error preserves `Real` only if non-empty and redirects `/?ok=failed`. On success saves settings and redirects `/?ok=printers`.
     - Tables: **Queues on this server** (`Name`, `Shared` / `Local`), read-only **Held queue** (User, Computer, Document, Pages — no Release/Cancel buttons), and **Recent actions** (without timestamps).
  2. **Access** (`GET /access`, `POST /access`):
     - Fields: `listen`, `admin_listen`, `date_format` (`iso`, `dmy`, `mdy`), `language` (`en`, `pt`), `station_password`, `admin_password`.
     - Validates `listen != admin_listen`; calls `binder.Listen(listen)` and `binder.ListenAdmin(admin)` when changed; updates non-blank passwords; normalizes `Language` (`i18n.Normalize`) and `DateFormat` (`stamp.Key`); saves settings and redirects `/access?ok=access`.

### 2. Localization Extensions (`i18n`)

- Add `page.printers`, `page.access`, `printers.*`, `shared.*`, `access.*`, `notice.printers`, `notice.access` keys to both `en.json` and `pt.json` (keeping `TestCatalogsMatch` green).

### 3. Dual HTTP Hosts & Live Rebind (`server/server/internal/station`)

- Implement `webHost` with `Listen(addr)` (atomic swap of `http.Server`, `ReadHeaderTimeout: 5s`, `ReadTimeout: 15s`, `WriteTimeout: 30s`, shutting down old server with `3s` timeout) and `Close()`.
- Implement `addressBinder` connecting `admin.Bind` to both `stationHost` and `adminHost`.
- Wire `stationURL` and `adminURL` cross-links via `settings.PageURL` in `station.Run`.
- Run both `stationHost` (`cfg.Listen`) and `adminHost` (`cfg.Admin`) concurrently with `agent.Run(ctx)`.

## Acceptance

- `server/server/internal/admin/admin_test.go`:
  - `TestStationPasswordDoesNotEnterAdmin` — verifies station password is rejected for `owner` and admin login.
  - `TestConfigSavesWithoutEchoingSecrets` — verifies blank password preserves stored secrets and rendered HTML never echoes passwords.
  - `TestSavePrintersAndAccessRebind` — verifies `POST /printers` (`save` and `share` actions) triggers `Switcher.Use` and `POST /access` triggers `Binder.Listen` / `ListenAdmin` and rejects equal addresses.
- `server/server/internal/i18n/i18n_test.go`: `TestCatalogsMatch` continues to pass.
- Human checkpoint: start `./server/bin/denali --demo --log -`, open `http://127.0.0.1:8081`, sign in as `owner` / `denali`, create/select a virtual queue and real printer in **Printers**, switch language to Portuguese in **Access**, and verify the release station (`http://127.0.0.1:8080`) updates immediately.
- `make test && make quality` pass.

## Out of scope

- Windows Win32 spooler, printer catalog, and Windows service (`006`).
- Active Directory / LDAP sync, user blocks, and directory administrators (`007`, `008`).
- Print log, archive retention, quotas, and client API (`009`, `010`).

## Tasks

Check a box only in the change that implements that task. One change implements one task and stops. Set this spec to `done` in [INDEX.md](INDEX.md) only when every box is checked. Prefer one git commit per task. Keep each task atomic — do not join independent deliverables with "and".

- [x] 005.1 Localization keys for Printers and Access (`i18n`) — add `page.printers`, `page.access`, `printers.*`, `shared.*`, `access.*`, `notice.printers`, `notice.access` to `en.json` and `pt.json`, verified by `go test -v ./server/internal/i18n`.
- [x] 005.2 Administration auth and base HTML shell (`admin`) — implement `server/server/internal/admin/auth.go` (`owner` login, 12h cookie, CSRF) and `admin.html` shell with Printers and Access tabs, verified by `go vet ./server/internal/admin`.
- [ ] 005.3 Printers and Access handlers (`admin`) — implement `server/server/internal/admin/admin.go` (`show`, `savePrinters`, `saveAccess`, `rebind`) and `admin_test.go`, verified by `go test -v ./server/internal/admin`.
- [ ] 005.4 Dual `webHost` and live rebind in `station.Run` — add `webHost` and `addressBinder` to `server/server/internal/station/station.go` serving both `--listen` and `--admin`, verified by signing into `:8081` and `:8080` in `--demo` and `make test && make quality`.
