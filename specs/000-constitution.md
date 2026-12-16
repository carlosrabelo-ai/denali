# 000 — Constitution

- Status: `done`
- Depends on: none

## Goal

Lock the architectural rules, Go 1.20+ monorepo conventions, data formats, domain invariants, route/API vocabulary, and project layout so implementations do not drift across specifications.

## Language

Code, comments, commit messages, logs, on-disk filenames, client API JSON, and technical files are English. Files named `*-PT.md` are Brazilian Portuguese. End-user web pages (release station and administration) and desktop client prompts load localized strings from embedded English (`en`) and Brazilian Portuguese (`pt`) catalogs, falling back to English when a key or locale is absent.

## Workspace

The repository is a Go monorepo organized according to **skeleton-monorepo** and **skeleton-go**: the git root is an orchestrator only (no `go.mod`, `go.sum`, or `bin/` at the git root), and `server/` and `client/` are self-contained Go components with their own `go.mod`, `Makefile`, `.make/` scripts, and `bin/` directories.

| Directory / File | Role |
| --- | --- |
| `Makefile` | Root orchestrator delegating `build` (`build-linux` + `build-windows`), `build-linux`, `build-windows`, `test`, `fmt`, `lint`, `quality`, and `clean` to components (`002`) |
| `.gitignore` | Root ignores (`SECRETS` including `dev/`, `EDITORS`, `OS`) (`001`) |
| `denali-settings.example.json` | Example server configuration template copied into local `dev/data/` on `make run-server` |
| `LICENSE` | MIT project license (required from `001` first commit) |
| `README.md` | English project overview (stub in `001`; full depth in `013`) |
| `README-PT.md` | Brazilian Portuguese overview (stub in `001`; full depth in `013`) |
| `demo.json` | Sample school configuration, accounts, and jobs for `--demo` mode (`001`) |
| `specs/` | Architectural specifications governing the project |
| `docs/` | Bilingual operator and architecture guides (created in `013`) |
| `server/` | Print-release server Go module (`github.com/carlosrabelo/denali/server`) (`001`) |
| `server/Makefile` | Server build, test, cross-compile, quality, and install targets (`002`) |
| `server/.make/` | Server helper scripts (`build-linux.sh`, `build-windows.sh`, `test.sh`, `install.sh`, `uninstall.sh`) (`002`) |
| `server/bin/` | Compiled server binaries (`denali`, `denali.exe`), git-ignored (`002`) |
| `server/deploy/denali.service` | Linux systemd service unit (`006`) |
| `server/server/cmd/denali/` | Server CLI/service entry point (`main.go`, `run_other.go`, `run_windows.go`) (`001`, `003`, `006`) |
| `server/server/internal/account/` | Windows/UPN logon normalization (`DOMAIN\user`, `user@domain` -> `user`) and case-insensitive matching (`007`) |
| `server/server/internal/admin/` | Administration HTTP server, templates, auth, CSV export, and archive downloads (`005`, `008`, `009`, `010`) |
| `server/server/internal/agent/` | Queue polling loop, pause/forward orchestration, and held-job notifications (`003`, `004`, `007`) |
| `server/server/internal/api/` | Teacher workstation JSON HTTP API (`/api/*`) (`010`) |
| `server/server/internal/config/` | Server CLI flag parsing and validation (`--demo` hidden) (`001`) |
| `server/server/internal/console/` | Windows interactive console runner (`//go:build windows`) (`006`) |
| `server/server/internal/cups/` | Linux CUPS CLI wrapper and `lpstat` job parser (`003`, `004`) |
| `server/server/internal/demo/` | `demo.json` discovery and loader (`001`, `003`) |
| `server/server/internal/desk/` | In-memory held-job board and 20-entry action history (`004`, `007`) |
| `server/server/internal/directory/` | Directory interface, synced `Book`, `Current`, `Memory`, and `LDAP` client (`007`) |
| `server/server/internal/forward/` | Virtual-to-real job forwarding, print logging, and spool byte capture (`004`, `009`) |
| `server/server/internal/gate/` | Print release policy gate (blocks, quotas, machine sessions, directory book, live LDAP) (`007`, `009`, `010`) |
| `server/server/internal/hold/` | Poll-to-poll held job tracker preventing duplicate notifications (`003`) |
| `server/server/internal/i18n/` | Embedded `en.json` and `pt.json` localization catalogs (`004`, `005`, `008`, `009`) |
| `server/server/internal/job/` | Core `Job` struct and Win32 `JOB_STATUS_*` / `JOB_CONTROL_*` constants (`003`) |
| `server/server/internal/logging/` | Standard log output setup (stderr and optional append file) (`001`) |
| `server/server/internal/notify/` | `Notifier` interface and log notifier for held jobs (`003`) |
| `server/server/internal/pass/` | Single-use 90-second browser handoff tickets (`010`) |
| `server/server/internal/paths/` | Platform configuration and data file path resolution (`001`) |
| `server/server/internal/printers/` | Printer catalog interface and Memory, CUPS, and Windows implementations (`004`, `006`) |
| `server/server/internal/record/` | Persistent JSON/JSONL stores (`accounts`, `blocks`, `quotas`, `prints`, `archive`) (`007`, `009`) |
| `server/server/internal/service/` | Windows Service Control Manager handler (`//go:build windows`) (`006`) |
| `server/server/internal/session/` | Authenticated workstation session store and UNC machine normalization (`010`) |
| `server/server/internal/settings/` | `denali-settings.json` persistence, defaults, URL normalization, and `Live` wrapper (`003`) |
| `server/server/internal/spool/` | Queue interface, `Memory`, `Idle`, `Follow`, CUPS opener, and Win32 spooler (`003`, `006`) |
| `server/server/internal/stamp/` | Configurable timestamp formatting (`iso`, `dmy`, `mdy`) (`003`) |
| `server/server/internal/station/` | Top-level server orchestrator (`station.Run`) (`003`..`010`) |
| `server/server/internal/ui/` | Shared embedded stylesheet (`theme.css`) (`004`) |
| `server/server/internal/web/` | Release station HTTP server, templates, CSRF, and cookie sessions (`004`, `008`, `009`, `010`) |
| `client/` | Teacher workstation client Go module (`github.com/carlosrabelo/denali/client`) (`001`) |
| `client/Makefile` | Client build, test, cross-compile, quality, and install targets (`002`) |
| `client/.make/` | Client helper scripts (`build-linux.sh`, `build-windows.sh`, `test.sh`, `install.sh`, `uninstall.sh`) (`002`) |
| `client/bin/` | Compiled client binaries (`denali-client`, `denali-client.exe`), git-ignored (`002`) |
| `client/client/cmd/denali/` | Client entry point (`main.go`) (`001`, `012`) |
| `client/client/internal/config/` | Client CLI argument validation (no public flags; hidden `--demo`) (`001`, `011`) |
| `client/client/internal/form/` | Native connect/status/alert dialogs (GTK3/zenity on Linux, Win32 DLGTEMPLATE on Windows) (`012`) |
| `client/client/internal/identity/` | Signed-in user and Active Directory domain-join detection (`011`) |
| `client/client/internal/instance/` | Single-instance lock and raise signal (D-Bus on Linux, Mutex+HWND on Windows) (`012`) |
| `client/client/internal/panel/` | Tray orchestration, preference persistence, localized text, and loopback HTTP panel (`012`) |
| `client/client/internal/register/` | HTTP client for `/api/*` registration, heartbeat, held jobs, usage, and handoff (`011`) |
| `client/client/internal/run/` | Registration, 1-minute online renewal, 401 re-auth, and held-job notice loop (`011`) |
| `client/client/internal/tray/` | System tray integration (`StatusNotifierItem` D-Bus on Linux, `Shell_NotifyIconW` on Windows) (`012`) |

## Target environment & Go standards

- **Toolchain & Compatibility**: Both `server/go.mod` and `client/go.mod` declare `go 1.20`. Windows binaries target **Windows Server 2008 R2** and **Windows 7** (Windows version 6.1), where Go 1.20.14 is the last toolchain whose binaries start. Therefore:
  - Cross-compilation uses `GOTOOLCHAIN=go1.20.14 GOOS=windows GOARCH=amd64 CGO_ENABLED=0` (with `GOARCH` overridable).
  - Source files MUST NOT import standard-library packages or APIs introduced after Go 1.20 (such as `slices`, `maps`, `log/slog`, `cmp`, or range-over-func/int).
  - Host Go (1.20+) compiles Linux binaries and runs tests.
- **External Dependencies**:
  - `server`: `github.com/go-ldap/ldap/v3` and `golang.org/x/sys` (plus their transitive dependencies); standard library for HTTP, HTML templates, JSON, CSV, crypto, and OS processes.
  - `client`: `golang.org/x/sys` and `github.com/godbus/dbus/v5`; standard library for HTTP, HTML templates, JSON, and OS calls (no CGO; native Windows UI uses `user32.dll`/`shell32.dll`/`gdi32.dll`/`kernel32.dll`/`netapi32.dll` lazy DLL procs; Linux native UI invokes embedded Python 3 GTK3 scripts or `zenity`).
- **Platform Isolation**: Build tags (`//go:build windows`, `//go:build !windows`, `//go:build linux`, `//go:build !linux && !windows`) are permitted only for queue drivers (`spool`, `cups`, `printers`), service/console/runner entry points (`service`, `console`, `cmd/denali/run_*.go`), file paths (`paths`), and client desktop OS adapters (`identity`, `instance`, `form`, `tray`, `panel/open_*.go`, `panel/console_*.go`). All business logic, web UIs, HTTP API, LDAP, quotas, and print logs remain OS-independent.
- **Formatting & Quality**: Every change must leave `make quality` (`go fmt ./...` and `go vet ./...` in both components) and `make test` green.
- **Entry Points & Exit Codes**: `cmd/denali/main.go` stays thin (parse flags, set up logging on server, install signal context, delegate to `run` or `panel.Run`). Exit codes: `0` for clean stop or `--help`, `1` for runtime failure, `2` for invalid CLI flags/arguments.

## Data Model, File Storage & Limits

### File Locations & Permissions

- **Windows**: Configuration and data files live next to the `denali.exe` executable (`os.Executable()` directory).
- **Linux**: Configuration lives in `/etc/denali`; data lives in `/var/lib/denali`.
- **`--settings <path>` override**: Both `Config` and `Data` directories resolve to `filepath.Dir(settingsPath)`.
- **`--demo` override**: Unless `--settings` or `--log` is explicitly passed, `denali-settings.json` lives in `<dir-of-demo.json>/dev/data/`, `denali.log` lives in `<dir-of-demo.json>/dev/logs/` (created `0700`), and released demo jobs emit PDFs into `<dir-of-demo.json>/dev/pdf/`.
- **Directories**: Created with mode `0700`.
- **Atomic JSON Writes**: `denali-accounts.json`, `denali-blocks.json`, and `denali-quotas.json` write to `<path>.tmp` with mode `0600` and rename into place.

| File / Directory | Role | Mode |
| --- | --- | --- |
| `denali-settings.json` | Virtual/real printers, listen addresses, passwords, LDAP config, language, date format, print-log flags | `0600` |
| `denali-accounts.json` | Snapshot of last successful directory sync (`at`, `accounts[]`) | `0600` |
| `denali-blocks.json` | Locally blocked account names (`names[]`) | `0600` |
| `denali-quotas.json` | Page limits (`all`, `groups{}`, `accounts{}`) | `0600` |
| `denali-prints.jsonl` | Append-only JSON Lines print log (one forwarded job per line) | `0600` |
| `denali-archives/` | Directory of retained spool byte files (`<jobID>-<unix>.bin`) | `0700` / `0600` |
| `denali.log` | Server log file (or `-` for stderr only) | `0644` |
| `<UserConfigDir>/denali/denali-client.json` | Client remembered `server` and `user` (never password) | `0600` |

### Limits, Defaults & Timeouts

| Parameter | Value | Rule |
| --- | --- | --- |
| Initial station & owner password | `"denali"` | Applied only when stored password is empty; empty password never leaves login open |
| Default poll interval | `1s` | Must be `> 0` |
| Win32 `EnumJobsW` page size / cap | `100` / `1000` | Must fail with explicit error if `>= 1000` jobs; never truncate silently |
| Win32 spool copy buffer | `64 KiB` (`65536` bytes) | Streaming `ReadPrinter` -> `WritePrinter` |
| LDAP `Ping` timeout | `2s` | Admin Directory badge check |
| LDAP `Enabled` / admin `Authenticate` timeout | `5s` | Live directory call |
| LDAP `Sync` timeout / page size | `15s` (outer `20s`) / `200` | Paged search; failures preserve previous `Book` |
| Default directory sync interval | `15` minutes | Used when `sync_minutes <= 0` |
| Default archive retention | `7` days | Used when `keep_days <= 0` and `keep_files` is off; `0` disables retention |
| Station, admin, and client session TTL | `12h` | Stored in memory |
| One-time handoff ticket TTL | `90s` | Single-use (`pass.Store`), 16 random bytes (32 hex chars) |
| Desk recent actions cap | `20` events | Kept in memory, newest first |
| HTTP form body limit | `64 KiB` (`1<<16`) | Enforced via `http.MaxBytesReader` |
| Client API JSON body limit | `4096` bytes | Enforced via `http.MaxBytesReader` |
| HTTP server timeouts | `5s` / `15s` / `30s` / `3s` | `ReadHeaderTimeout` / `ReadTimeout` / `WriteTimeout` / graceful `Shutdown` |
| Client heartbeat / HTTP / probe / logout | `1m` / `10s` / `3s` / `3s` | Renewal ticker, POST timeout, `Reachable`, shutdown logout |
| Default language / date format | `"en"` / `"iso"` | `"iso"` = `2006-01-02 15:04`, `"dmy"` = `02/01/2006 15:04`, `"mdy"` = `01/02/2006 15:04` |

### Domain Invariants

1. **Spooling jobs are untouched**: While `job.Spooling()` is true (`StatusSpooling = 0x00000008`), the agent never pauses or forwards the job; it waits for spooling to complete on a future poll while still showing it as receiving on the station board.
2. **Held jobs are re-evaluated on every poll**: A job already paused on the virtual queue is checked again on each poll so a directory sync, unblock, or new workstation session forwards it automatically.
3. **Policy gate precedence**: For every job evaluation, checks run in strict order:
   1. Account blocked (`denali-blocks.json`) -> deny (`"blocked"`).
   2. Page quota exceeded (`used + job.TotalPages > rule.Pages`, where `rule` resolves Account > Group > Everyone) -> deny (`"quota"`).
   3. Active workstation session matching **both** normalized user and normalized machine -> allow.
   4. Synced directory book (when present): allowed only if synced, present, and not disabled (`"unsynced"`, `"missing"`, `"disabled"`).
   5. Live directory `Enabled` (only when `Book` is nil and `Dir` is configured).
4. **Normalization**:
   - `account.Name`: strips `DOMAIN\` prefix (after last `\`), strips `@domain` suffix (before `@`), trims whitespace. Comparisons are case-insensitive.
   - `session.Machine`: trims whitespace, strips leading `\`, lowercases.
5. **Credential hygiene**: Passwords are never written to logs, never persisted on the client, and never echoed in administration HTML responses. On non-domain clients, the password is requested and sent only after `Reachable` confirms the server answers.
6. **Listener isolation**: The release station + `/api/*` listener and the administration listener run on separate ports/listeners and never share session cookies or passwords.

## Command, Route & API Vocabulary

### CLI Flags

| Binary | Public Flags (`--name` in help) | Hidden Flag (omitted from help) |
| --- | --- | --- |
| `denali` | `--listen`, `--admin`, `--settings`, `--interval`, `--log`, `--service` | `--demo` (also `-demo`) |
| `denali-client` | None (rejects all flags) | `--demo` (also `-demo`) |

### HTTP Endpoints

| Surface | Endpoints | Specs |
| --- | --- | --- |
| Release Station | `GET /`, `GET/POST /login`, `POST /release`, `POST /cancel`, `POST /logout` (`004`); directory login (`008`); `GET /usage` (`009`); `GET /enter` (`010`) | `004`, `008`, `009`, `010` |
| Administration | `GET /`, `GET/POST /login`, `POST /printers`, `GET/POST /access` (`005`); `GET/POST /directory`, `POST /directory/sync`, `GET/POST /users`, `POST /administrators` (`008`); `POST /quota`, `GET /record`, `GET /record.csv`, `GET /record/file` (`009`); `POST /sessions/end` (`010`) | `005`, `008`, `009`, `010` |
| Client JSON API | `POST /api/domain`, `POST /api/login`, `POST /api/online`, `POST /api/logout`, `POST /api/usage`, `POST /api/held`, `POST /api/open` | `010` |

## Specs are the definition

Behavior is whatever the spec text says. A spec never points to an external repository, prior prototype, or unstated implementation. All interfaces, package boundaries, file schemas, limits, and exact error messages live within these files.

## Tests & validation

- Unit tests (`go test -v ./...` in `server/` and `client/`) run without requiring external LDAP, CUPS, or Win32 spooler services by using in-memory `Queue`, `Directory`, `Catalog`, and mock `cups.Runner` implementations.
- Root `make test` runs both `server/.make/test.sh` and `client/.make/test.sh`.
- Root `make quality` runs `go fmt ./...` and `go vet ./...` on both `server/` and `client/`.
- `make build` runs `build-linux` (`server/.make/build-linux.sh` and `client/.make/build-linux.sh`) and `build-windows` (`server/.make/build-windows.sh` and `client/.make/build-windows.sh`) to verify compilation for both Linux and Windows Server 2008 R2 / Windows 7 (`GOTOOLCHAIN=go1.20.14 GOOS=windows GOARCH=amd64 CGO_ENABLED=0`).

## Work order

Specs follow numerical order: `000` through `013`. When extending or implementing:
- Specs begin as `draft` or `specified`.
- Exactly one spec is `implementing` at a time.
- Tasks are checked off one by one, with `make test` and `make quality` passing before marking a spec `done`.
- Code and tests (`001`..`012`) complete before the public documentation spec (`013`). Root `LICENSE` and `README.md` / `README-PT.md` stubs are created in `001`; full bilingual README depth and `docs/` guides run last in `013`.

## Out of scope

This constitution does not implement executable code or package files. Across the entire Denali product, the following enterprise print-management features are explicitly out of scope unless added in future specifications: print job scripting/content filters, Find-Me multi-printer routing, watermarking, Web Print, Mobility Print, Print Deploy, and embedded MFP device applications.

## Tasks

None. This constitution is inherited by all subsequent specifications.
