# Denali Architecture

> English | [Português](architecture-PT.md) · Back to [README](../README.md)

## Monorepo Boundaries

Denali is structured as a two-component Go 1.20 monorepo coordinated by a root `Makefile`. Neither the repository root nor external runtime services hold shared Go packages across the boundary; server and client communicate exclusively over HTTP JSON endpoints.

- **`server/` (`github.com/carlosrabelo/denali/server`)**: central print server (`denali`) watching virtual queues, running policy checks, forwarding approved jobs, and serving the web interfaces.
- **`client/` (`github.com/carlosrabelo/denali/client`)**: optional workstation tray application (`denali-client`) registering active user sessions, polling held jobs, and launching authenticated browser sessions.
- **Target Compatibility**: both modules target `go 1.20` and cross-compile for Windows Server 2008 R2 and Windows 7 (`Windows 6.1`) with `GOTOOLCHAIN=go1.20.14 GOOS=windows GOARCH=amd64 CGO_ENABLED=0`.

### Server Packages (`server/server/internal/`)

| Package | Responsibility |
| --- | --- |
| `account` | Normalizes Windows/UPN usernames (`DOMAIN\user`, `user@domain`) and performs case-insensitive lookups |
| `admin` | Isolated administration web server, authentication, printer selection, LDAP config, quotas, and print records |
| `agent` | Queue polling loop orchestrating pause, hold notification, and automatic forwarding |
| `api` | Workstation JSON HTTP API (`/api/*`) protected by session tokens |
| `config` | Server CLI flag parsing and validation |
| `cups` | Linux CUPS CLI wrapper and `lpstat` job parser |
| `desk` | In-memory snapshot of held jobs and 20-entry recent action history |
| `directory` | Active Directory / LDAP sync client, in-memory `Book`, and live fallback checks |
| `forward` | Moves or streams spool bytes to the physical printer, logs prints, and retains archive files |
| `gate` | Strict five-step release policy evaluation |
| `hold` | Tracks job IDs across polls so held-job alerts are logged once per pause |
| `i18n` | Embedded `en.json` and `pt.json` localization catalogs |
| `job` | Core `Job` metadata and Win32 `JOB_STATUS_*` / `JOB_CONTROL_*` constants |
| `logging` | Log initialization to stderr or an append file (`0644`) |
| `notify` | Held-job notification interface and log adapter |
| `pass` | Single-use 90-second browser handoff tickets (16 random bytes) |
| `paths` | Platform configuration, data, and archive directory resolution |
| `printers` | Printer catalog abstraction and Windows/CUPS/Memory implementations |
| `record` | Persistent atomic JSON (`accounts`, `blocks`, `quotas`), JSONL (`prints`), and spool retention cleanup |
| `service` | Windows Service Control Manager integration |
| `session` | In-memory authenticated workstation session store and UNC machine normalization |
| `settings` | `denali-settings.json` persistence, defaults, and thread-safe live settings access |
| `spool` | Virtual queue polling, `Idle` placeholder, `Follow` live switching, CUPS, and Win32 spoolers |
| `stamp` | Configurable timestamp formatting (`iso`, `dmy`, `mdy`) |
| `station` | Top-level server wiring connecting stores, queues, agent, listeners, and background directory sync |
| `ui` | Shared embedded stylesheet (`theme.css`) |
| `web` | Release station web UI, CSRF validation, user sessions, usage view, and `/enter` ticket exchange |

### Client Packages (`client/client/internal/`)

| Package | Responsibility |
| --- | --- |
| `config` | Client startup configuration and callback wiring (`Ready`, `Notice`) |
| `form` | Native Linux (GTK3 / `zenity`) and Windows (`DLGTEMPLATE` / `MessageBoxW`) connect, status, and alert dialogs |
| `identity` | OS username detection and Active Directory domain-join check (`NetGetJoinInformation`) |
| `instance` | Single-instance lock and raise signaling (D-Bus `org.denali.Client` on Linux; `Local\DenaliClient` mutex + tray window message on Windows) |
| `panel` | Preferences (`denali-client.json`), EN/PT UI phrases, loopback web fallback, and tray/session orchestration |
| `register` | HTTP JSON client for `/api/*` and server reachability probe (`Reachable`) |
| `run` | Registration, 1-minute heartbeat renewal, 401 re-authentication, held-job polling, and shutdown logout |
| `tray` | System tray integration (`StatusNotifierItem` + `dbusmenu` on Linux; `Shell_NotifyIconW` on Windows) |

## Queue Polling and Forwarding Loop

1. `spool.Follow` tracks the active virtual queue selected in `denali-settings.json`. When an administrator switches queues in the admin UI, `agent.Agent.Reset()` clears tracked IDs and `desk.Board.Rename()` resets held state.
2. On every `--interval` tick (default `1s`), `agent.Agent` lists jobs on the virtual queue:
   - Jobs still spooling (`JOB_STATUS_SPOOLING`, `0x00000008`) are never paused or forwarded; they appear on `desk.Board` as receiving until spooling finishes.
   - Completed incoming jobs are evaluated through `gate.Gate`.
   - Jobs already paused are re-evaluated on every subsequent poll so a directory sync, quota update, unblock, or new workstation session forwards them automatically.
3. Approved jobs move through `forward.Forwarder`:
   - If the queue driver supports native moving (`lpmove` on CUPS when moving queues locally), `Move` runs directly.
   - Otherwise `Catalog.Send` copies raw spool data (in `64 KiB` chunks on Win32) to the physical printer and deletes the virtual job.
   - After forwarding succeeds, `Forwarder` optionally archives the captured spool file under `denali-archives/` and appends a record line to `denali-prints.jsonl`.

## Policy Gate Precedence

Every completed print job passes through `gate.Gate.Allow(job)` in strict priority order:

| Step | Check | Source | Hold Reason on Denial |
| --- | --- | --- | --- |
| 1 | Local account block | `denali-blocks.json` | `blocked` |
| 2 | Hierarchical page quota | `denali-quotas.json` + `denali-prints.jsonl` | `quota` |
| 3 | Active workstation session | `session.Store` (`user` + `machine`) | Falls through |
| 4 | Synced directory snapshot | `directory.Book` (`denali-accounts.json`) | `unsynced`, `missing`, or `disabled` |
| 5 | Live directory check | `directory.Directory.Enabled` (only if `Book` is nil) | Empty reason |

Quota lookup resolves rules in **Account > Group > Everyone** precedence and sums logged pages since the start of the active period (`day`, `week`, or `month` in UTC).

### Normalization Rules

- **User accounts (`account.Name`)**: trims whitespace, strips any `DOMAIN\` prefix after the last `\`, and strips any `@domain` UPN suffix; comparisons are case-insensitive.
- **Machine names (`session.Machine`)**: trims whitespace, strips leading `\` characters from UNC names, and lowercases the identifier.

## Storage Formats and Atomicity

### Directory Resolution

- **Windows**: configuration, data files, and logs live alongside `denali.exe`.
- **Linux**: configuration lives in `/etc/denali`; runtime data and logs live in `/var/lib/denali`.
- **`--settings <path>` override**: both configuration and data directories resolve to `filepath.Dir(settingsPath)`.

### File Modes and Guarantees

- All managed directories are created with mode `0700`.
- `denali-settings.json`, `denali-accounts.json`, `denali-blocks.json`, `denali-quotas.json`, and `denali-client.json` (`<UserConfigDir>/denali/denali-client.json`) are written atomically to `<path>.tmp` with mode `0600` and renamed into place.
- `denali-prints.jsonl` is an append-only JSON Lines ledger opened with mode `0600`.
- `denali-archives/` stores retained spool files as `<jobID>-<unix>.bin` (`0600`); downloads reject path traversal and enforce configured retention limits (`keep_files` or `keep_days`, defaulting to 7 days).
- `denali.log` opens in append mode (`0644`), or logs go exclusively to stderr when `--log -` is specified.
- Passwords are never written to logs, echoed in administration HTML, or persisted in `denali-client.json`.

## Listener Isolation and Client HTTP API

The server binds two independent HTTP listeners with separate handlers, credentials, and cookies:

- **Release Station + Client API (`--listen`, default `127.0.0.1:8080`)**:
  - Station browser routes: `GET /`, `GET/POST /login`, `GET /usage`, `GET /enter`, `POST /release`, `POST /cancel`, `POST /logout`.
  - Workstation API routes (`POST` only, `4096`-byte JSON body cap): `/api/domain`, `/api/login`, `/api/online`, `/api/logout`, `/api/usage`, `/api/held`, `/api/open`.
- **Administration (`--admin`, default `127.0.0.1:8081`)**:
  - Admin routes: `GET /`, `GET/POST /login`, `POST /printers`, `GET/POST /directory`, `POST /directory/sync`, `GET/POST /users`, `POST /administrators`, `POST /sessions/end`, `POST /quota`, `GET /record`, `GET /record.csv`, `GET /record/file`, `GET/POST /access`, `POST /logout`.
  - Requests to `/api/*` on `--admin` return `404`.

### Workstation Session Lifecycle

1. On a domain-joined workstation (`identity.Joined()`), `denali-client` sends `POST /api/domain` with `user` and `machine`.
2. On a non-domain workstation, `denali-client` probes `Reachable(ctx, server)` (`3s` timeout, no redirect following) before prompting for credentials and posting `POST /api/login` once.
3. Authenticated API calls include `X-Denali-Token` with a `12h` in-memory TTL. `run.Run` renews the session every `1m` via `POST /api/online`, silently re-authenticates on HTTP `401`, polls `POST /api/held`, and sends `POST /api/logout` (`3s` timeout) on shutdown.
4. Selecting **Open release station** invokes `POST /api/open`, which issues a single-use `90s` ticket in `pass.Store` and opens `<station>/enter?ticket=<id>` in the browser without re-prompting for a password.

## Platform Abstraction Boundaries

OS-specific code stays strictly confined to edge adapters selected by Go build tags:

- **Server (`//go:build windows`, `!windows`)**: `paths`, `spool` (Win32 `EnumJobsW` vs CUPS `lpstat`), `printers` (Win32 `winspool.drv` vs CUPS `lp`/`lpadmin`), `cups` (Linux-only runner), `service`, `console`, and `cmd/denali/run_*.go`.
- **Client (`//go:build linux`, `windows`, `!linux && !windows`)**: `identity`, `instance`, `form`, `tray`, `panel/open_*.go`, and `panel/console_*.go`.
- Core policy evaluation, directory synchronization, quota accounting, JSON/JSONL persistence, HTTP APIs, and localization catalogs contain no platform-specific branches.
