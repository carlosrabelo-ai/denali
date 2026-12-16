# 006 — Windows spooler and service

- Status: `implementing`
- Depends on: `002, 003, 004, 005`

## Goal

Add the Windows Win32 print spooler, `NUL:` virtual queue creation, RAW job forwarding, Windows Service Control Manager integration, Go 1.20.14 cross-compilation for Windows Server 2008 R2, and the Linux systemd unit so the core print server runs natively on both operating systems.

## Invariants

From [000-constitution.md](000-constitution.md):
- Every Windows-only file uses `//go:build windows` (except `spool/jobinfo.go` and `spool/jobinfo_test.go` which verify `JOB_INFO_2W` layout on the test host).
- All Win32 API calls use `golang.org/x/sys/windows` lazy DLL procs (`winspool.drv`) with `CGO_ENABLED=0` and MUST compile cleanly with `GOTOOLCHAIN=go1.20.14` (`GOOS=windows`, Windows 6.1 / Server 2008 R2).
- `Printer.Jobs` pages in batches of `100` (`enumPageSize`) and fails explicitly if a queue reaches `1000` (`maxListed`) jobs — it NEVER truncates silently.
- `EnsureShared` creates missing virtual queues on `NUL:` (`WinPrint` / `RAW` / `attrShared | attrLocal`) copying the driver name from the first installed printer.
- All error strings remain English (`"open job: %w"`, `"open destination: %w"`).

## Behavior

### 1. Win32 `JOB_INFO_2W` Layout (`server/server/internal/spool/jobinfo.go`)

- Declares `systemTime` (`8 * uint16`) and `jobInfo2` matching Win32 `JOB_INFO_2W` using `*uint16`, `uintptr`, and `uint32`.
- `layoutOK() bool` verifies:
  - 64-bit (`unsafe.Sizeof(uintptr(0)) == 8`): `Sizeof(info) == 160`, `Offsetof(PrinterName) == 8`, `Offsetof(Status) == 104`, `Offsetof(Submitted) == 132`, `Offsetof(PagesPrinted) == 152`.
  - 32-bit (`unsafe.Sizeof(uintptr(0)) == 4`): `Sizeof(info) == 104`, `Offsetof(PrinterName) == 4`, `Offsetof(Status) == 52`, `Offsetof(Submitted) == 80`, `Offsetof(PagesPrinted) == 100`.

### 2. Win32 Spooler Queue (`server/server/internal/spool/{spool_windows,enum_windows}.go`, `//go:build windows`)

- Loads `winspool.drv` procs: `OpenPrinterW`, `ClosePrinter`, `EnumJobsW`, `SetJobW`.
- `Open(name string) (Queue, error)`: rejects empty name (`"printer name is empty"`), checks `layoutOK()`, calls `OpenPrinterW`, returns `*Printer`.
- `Close() error`: calls `ClosePrinter` once and zeroes handle.
- `Jobs(ctx context.Context) ([]job.Job, error)`:
  - Pages `EnumJobsW` level `2` (`jobInfoLevel2 = 2`) with `enumPageSize = 100` (`probe` expecting `ERROR_INSUFFICIENT_BUFFER = 122`, then `fill` into `buf`).
  - Stops when `len(batch) < 100`.
  - Returns `fmt.Errorf("queue %s has more than %d jobs", p.name, maxListed)` if `len(all) >= 1000`.
- `Pause`, `Resume`, `Delete`: call `SetJobW` with `job.ControlPause` (`1`), `job.ControlResume` (`2`), `job.ControlDelete` (`5`).

### 3. Windows Printer Catalog (`server/server/internal/printers/{system_windows,windows}.go`, `//go:build windows`)

- `System() Catalog` returns `Windows{}`.
- `List(ctx)`: calls `EnumPrintersW` (`PRINTER_ENUM_LOCAL = 2`, level `4` `printerInfo4`) and checks `Attributes & 0x00000008` (`attrShared`).
- `EnsureShared(ctx, name)`:
  - Rejects empty name (`"set the virtual queue name"`).
  - If `name` already exists, calls `GetPrinterW` / `SetPrinterW` level `2` (`printerInfo2`) to set `attrShared` and `ShareName` (defaulting to `PrinterName`).
  - Otherwise finds the first existing printer's `DriverName` (error `"install a printer driver before creating the virtual queue"` if none) and calls `AddPrinterW` level `2` with `PortName: "NUL:"`, `PrintProcessor: "WinPrint"`, `Datatype: "RAW"`, `Attributes: attrShared | attrLocal` (`0x00000008 | 0x00000040`).
- `Send(ctx, item, dest)`:
  - Validates `dest != ""` (`"real printer is not configured"`) and `item.Printer != ""` (`"job has no source queue"`).
  - Opens `"<item.Printer>, Job <item.ID>"` (`fmt.Errorf("open job: %w", err)`) and `dest` (`fmt.Errorf("open destination: %w", err)`).
  - Calls `StartDocPrinterW` level `1` (`docInfo1{DocName: item.Document, Datatype: "RAW"}`) and `EndDocPrinter` on exit.
  - Streams `64 KiB` (`64*1024`) chunks via `ReadPrinter` -> `WritePrinter` until `read == 0`.
- `Capture(ctx, item)`: reads `"<item.Printer>, Job <item.ID>"` via `ReadPrinter` into a `bytes.Buffer`.

### 4. Windows Console, Windows Service & Linux systemd Unit

- `server/server/internal/console/console_windows.go` (`//go:build windows`): `Run(cfg)` installs `signal.NotifyContext(context.Background(), os.Interrupt)`, logs `"console mode (Ctrl+C to stop)"`, and calls `station.Run(ctx, cfg)`.
- `server/server/internal/service/service_windows.go` (`//go:build windows`): `Run(cfg)` calls `svc.Run(cfg.Service, &handler{cfg: cfg})`. `Execute` reports `svc.StartPending`, runs `station.Run(ctx, cfg)`, reports `svc.Running` (`svc.AcceptStop | svc.AcceptShutdown`), handles `svc.Interrogate`, and on `svc.Stop`/`svc.Shutdown` reports `svc.StopPending`, cancels `ctx`, and awaits `done`.
- `server/server/cmd/denali/run_windows.go` (`//go:build windows`): checks `svc.IsWindowsService()`, calling `service.Run(cfg)` or `console.Run(cfg)`.
- `server/deploy/denali.service`: systemd unit (`Type=simple`, `After=network-online.target cups.service`, `ExecStart=/usr/local/bin/denali --listen 0.0.0.0:8080`, `Restart=on-failure`, `User=root`, `WantedBy=multi-user.target`).

## Acceptance

- `server/server/internal/spool/jobinfo_test.go`: `TestJobInfo2MatchesWin32` passes (`go test -v ./server/internal/spool`).
- `cd server && GOOS=windows GOARCH=amd64 go vet ./...` passes with zero warnings.
- `make -C server build-windows` succeeds using `GOTOOLCHAIN=go1.20.14` and produces `server/bin/denali.exe`.
- `server/deploy/denali.service` matches the systemd unit specification above.
- `make test && make quality` pass.

## Out of scope

- Active Directory / LDAP sync, account normalization, and automatic print gate (`007`, `008`).
- Append-only print log, spool archiving, and page quotas (`009`).
- Workstation sessions, `/api/*`, and desktop client (`010`..`012`).

## Tasks

Check a box only in the change that implements that task. One change implements one task and stops. Set this spec to `done` in [INDEX.md](INDEX.md) only when every box is checked. Prefer one git commit per task. Keep each task atomic — do not join independent deliverables with "and".

- [x] 006.1 Win32 `JOB_INFO_2W` layout check (`spool/jobinfo`) — implement `server/server/internal/spool/jobinfo.go` and `jobinfo_test.go` (`TestJobInfo2MatchesWin32`), verified by `go test -v ./server/internal/spool`.
- [x] 006.2 Windows spooler queue (`spool_windows`) — implement `server/server/internal/spool/{spool_windows,enum_windows}.go` (`Open`, `Close`, paged `Jobs` up to `1000`, `Pause`/`Resume`/`Delete`), verified by `GOOS=windows GOARCH=amd64 go vet ./...`.
- [ ] 006.3 Windows printer catalog (`printers/windows`) — implement `server/server/internal/printers/{system_windows,windows}.go` (`List`, `EnsureShared`, `Send`, `Capture`), verified by `GOOS=windows GOARCH=amd64 go vet ./...`.
- [ ] 006.4 Windows console and SCM service runners — implement `console/console_windows.go`, `service/service_windows.go`, and `cmd/denali/run_windows.go`, verified by `GOOS=windows GOARCH=amd64 go vet ./...`.
- [ ] 006.5 Linux systemd unit and Windows cross-build — create `server/deploy/denali.service` and verify `make -C server build-windows` (`GOTOOLCHAIN=go1.20.14`) produces `server/bin/denali.exe` with `make test && make quality` green.
