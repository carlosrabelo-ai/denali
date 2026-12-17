# 012 — Client desktop UI and tray

- Status: `implementing`
- Depends on: `002, 011`

## Goal

Complete the `denali-client` tray application with single-instance coordination, native Linux and Windows connect/status/alert windows, remembered server/account preferences, and one-time release station browser launch.

## Invariants

From [000-constitution.md](000-constitution.md):
- `denali-client` has no public CLI flags; only hidden `--demo` (and `-demo`) is accepted.
- Only one `denali-client` instance runs per user session; a second launch asks the running instance to open its window and exits cleanly.
- Remembered preferences at `<UserConfigDir>/denali/denali-client.json` (mode `0600`, dir `0700`) store ONLY `server` and `user`, NEVER the password.
- On non-domain PCs, the client verifies `register.Reachable` before accepting/sending credentials.
- Localized UI strings follow `LANG` (`pt` prefix uses Portuguese, everything else falls back to English) with identical key sets in both catalogs (`TestPhrasesMatch`).
- Windows cross-compilation (`make build-windows` with Go 1.20.14, `CGO_ENABLED=0`) MUST succeed for `client/bin/denali-client.exe`.

## Behavior

### 1. Single-Instance Coordination (`client/client/internal/instance`)

- `Acquire(open func()) (release func(), already bool, err error)`, `PublishWindow(hwnd uintptr)`, `ClearWindow()`:
  - `instance_linux.go` (`//go:build linux`): acquires D-Bus session name `org.denali.Client` (path `/org/denali/Client`, interface `org.denali.Client`) via `github.com/godbus/dbus/v5`. If already owned, calls `.Open` on the existing owner and returns `already = true`.
  - `instance_windows.go` (`//go:build windows`): creates mutex `Local\DenaliClient`. On `ERROR_ALREADY_EXISTS`, reads `<UserConfigDir>/denali/tray-window` (polling up to 20 x 50ms) and sends `PostMessageW(hwnd, wmTray, 0, wmLButtonUp)` to open the existing window, returning `already = true`.
  - `instance_other.go` (`//go:build !linux && !windows`): returns `nil, false, nil`.

### 2. Native Dialogs (`client/client/internal/form`)

```go
const (
	ActionStation = "station"
	ActionLeave   = "leave"
)

type Values struct { Server, User, Password string }
type Fields struct { Title, Text, Server, User, Password, OK, Cancel string; Values Values }
type Line struct { When, Document, Printer, Pages string }
type Status struct {
	Title, Text, Online, User, PagesLabel, Pages, LimitLabel, Limit string
	PrintsLabel, Empty                                              string
	Prints                                                          []Line
	Station, Leave, Close                                           string
}
```

- `Show(Fields)`, `ShowStatus(Status)`, `Alert(title, text)`, `Notice(title, text, ok)`:
  - `form_linux.go` (`//go:build linux`): embeds `dialog.py` and `status.py` (Python 3 GTK3 windows styled with the Denali palette `#f3f0e8` / `#1a2c3a` / `#0f6e56`), falling back to `zenity` (`--forms`, `--info`, `--error`). Uses `\x1f` field separator (`parseValues`, `parseAction`).
  - `form_windows.go` (`//go:build windows`): constructs in-memory Win32 `DLGTEMPLATE` byte buffers for `DialogBoxIndirectParamW` (connect form with `ES_PASSWORD`, and status dialog with usage summary and `Open release station` / `Sign out` / `Close` buttons) plus `MessageBoxW` for alerts/notices.
  - `form_other.go` (`//go:build !linux && !windows`): returns explicit unsupported-platform errors.

### 3. System Tray (`client/client/internal/tray`)

```go
type Menu struct {
	OpenLabel  func() string
	ExtraLabel func() string
	QuitLabel  string
	OnOpen     func()
	OnExtra    func()
	OnQuit     func()
	Bind       func(update func())
}
```

- `Run(ctx context.Context, menu Menu) error`: returns `ctx.Err()` immediately if already canceled.
  - `tray_linux.go` (`//go:build linux`): checks `instance.Acquire`; registers `org.kde.StatusNotifierItem` (`/StatusNotifierItem`, icon `printer-symbolic`) and `com.canonical.dbusmenu` (`/Menu`, `GetLayout`, `Event`, `AboutToShow`, `GetGroupProperties`, emitting `LayoutUpdated` when `Bind` callback runs) with `org.kde.StatusNotifierWatcher`.
  - `tray_windows.go` (`//go:build windows`): checks `instance.Acquire`; creates hidden `DenaliTray` message window (`PublishWindow`), draws a 16x16 DIB tray icon, registers via `Shell_NotifyIconW`, opens `OnOpen` on left-click/double-click, and displays `TrackPopupMenu` (`Open`, optional `Extra`, `Quit`) on right-click.
  - `tray_other.go` (`//go:build !linux && !windows`): returns `"the tray is available on Windows and Linux"`.

### 4. Client Panel, Preferences & Orchestration (`client/client/internal/panel`)

- `prefs.go`: `Prefs{Server, User string}`, `DefaultPath()` (`<UserConfigDir>/denali/denali-client.json`), `loadPrefs`, `savePrefs` (`0600`).
- `text.go`: Complete `english` and `portuguese` phrase maps (`lead`, `server`, `user`, `password`, `password_note`, `connect`, `cancel`, `status`, `close`, `online`, `signed_in`, `station`, `leave`, `quit`, `missing`, `failed`, `server_down`, `held.blocked`, `held.quota`, `held.disabled`, `held.missing`, `held.unsynced`, `held.other`, `prints`, `pages`, `limit`, `none`, `empty`, `period.day`, `period.week`, `period.month`); `phrase(key)`, `heldPhrase(reason)`, `periodName(period)`.
- `status.go`: `formatStatus` and `statusView` formatting up to `8` recent prints.
- `open_linux.go` (`xdg-open`), `open_windows.go` (`rundll32 url.dll,FileProtocolHandler`), `open_other.go`, `console_windows.go` (`FreeConsole`), `console_other.go`.
- `panel.go`:
  - `Page` (`New(ctx, quit, path)` + loopback-only `ServeHTTP` with CSRF-protected `/`, `/connect`, `/leave`, `/quit` backed by embedded `page.html` + `theme.css`).
  - `Run(ctx, cfg)`: detaches Windows console, runs `tray.Run`, falls back to native window if tray fails; in `--demo` auto-signs in using `cfg.Server`, `cfg.User`, `cfg.Password`; on tray open (`open()`), shows connect form (when signed out) or status dialog (when signed in); `ActionStation` calls `client.Open(ctx)` and `openURL(url)` to open the browser authenticated via one-time ticket; `ActionLeave` signs out; held-job `Notice` triggers `form.Alert("Denali", doc + "\n" + heldPhrase(reason))`; quitting signs out cleanly.
- Wire `client/client/cmd/denali/main.go` to invoke `panel.Run(ctx, cfg)`.

## Acceptance

- `client/client/internal/form/form_linux_test.go`: `TestParseValues`, `TestParseAction`.
- `client/client/internal/instance/instance_linux_test.go`: `TestSecondLaunchOpensTheRunningClient`.
- `client/client/internal/tray/tray_test.go`: `TestRunReturnsWhenCanceledFirst`.
- `client/client/internal/panel/panel_test.go`: `TestFormatStatus`, `TestPhrasesMatch`, `TestWindowSignsInAndRemembersTheAccount`, `TestConnectRequiresTheAccount`.
- `make build`, `make test`, `make quality`, and `make build-windows` all pass from repo root, producing `server/bin/denali`, `client/bin/denali-client`, `server/bin/denali.exe`, and `client/bin/denali-client.exe`.
- Human checkpoint: start `./server/bin/denali --demo --log -` in one terminal and `./client/bin/denali-client --demo` in another; verify `maria` registers a session visible in administration (`http://127.0.0.1:8081/users`) and that quitting logs the machine out.

## Out of scope

- Full bilingual `README.md` / `README-PT.md` expansion and `docs/` guides (`013`).

## Tasks

Check a box only in the change that implements that task. One change implements one task and stops. Set this spec to `done` in [INDEX.md](INDEX.md) only when every box is checked. Prefer one git commit per task. Keep each task atomic — do not join independent deliverables with "and".

- [x] 012.1 Single-instance coordination (`instance`) — implement `client/client/internal/instance/{instance_linux,instance_windows,instance_other}.go` and `instance_linux_test.go`, verified by `go test -v ./client/internal/instance`.
- [x] 012.2 Native connect and status dialogs (`form`) — implement `client/client/internal/form/{form,form_linux,form_windows,form_other}.go`, `dialog.py`, `status.py`, and `form_linux_test.go`, verified by `go test -v ./client/internal/form`.
- [ ] 012.3 System tray (`tray`) — implement `client/client/internal/tray/{tray,tray_linux,tray_windows,tray_other}.go` and `tray_test.go`, verified by `go test -v ./client/internal/tray`.
- [ ] 012.4 Client prefs, localization, and OS helpers (`panel`) — implement `client/client/internal/panel/{prefs,text,status,open_linux,open_windows,open_other,console_windows,console_other}.go`, verified by `go vet ./client/...`.
- [ ] 012.5 Client panel orchestration and loopback UI (`panel`) — implement `client/client/internal/panel/{panel.go,page.html,theme.css}` and `panel_test.go`, verified by `go test -v ./client/internal/panel`.
- [ ] 012.6 Wire `panel.Run` and verify full cross-build — update `client/client/cmd/denali/main.go` to run `panel.Run`, then verify `./client/bin/denali-client --demo` against `./server/bin/denali --demo`, `make test`, `make quality`, and `make build-windows`.
