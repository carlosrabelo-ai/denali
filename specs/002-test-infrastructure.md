# 002 — Test infrastructure

- Status: `done`
- Depends on: `001`

## Goal

Provide the root and component build, test, cross-compile, and quality harness (`Makefile`, `.make/` scripts) along with baseline unit tests for the foundation configuration and logging packages.

## Invariants

From [000-constitution.md](000-constitution.md):
- The root `Makefile` is an orchestrator only; it contains no `go build`, `go test`, or `go fmt` invocations directly, delegating to `server/` and `client/` `.make/` scripts or component `Makefile`s.
- Each component's `.make/*.sh` resolves `ROOT_DIR="$(cd "$(dirname "$0")/.." && pwd)"` relative to its component root (`server/` or `client/`).
- Windows cross-compilation scripts pin `GOTOOLCHAIN=go1.20.14`, `GOOS=windows`, `GOARCH=${GOARCH:-amd64}`, `CGO_ENABLED=0`.
- `make quality` runs `go fmt ./...` and `go vet ./...` on both components; `make test` runs `go test -v ./...` on both components.

## Behavior

### 1. Root Orchestrator (`Makefile`)

- Sets `MAKEFLAGS += --no-print-directory` and `.DEFAULT_GOAL := help`.
- `.PHONY: build build-linux build-windows clean fmt help lint quality run-client run-server run-server-demo test`
- Targets with `## ` self-documenting help:
  - `help`: prints `"denali - Available targets"` and sorted `target  description` lines.
  - `build`: depends on `build-linux build-windows` and builds both Linux and Windows binaries.
  - `build-linux`: runs `./server/.make/build-linux.sh` then `./client/.make/build-linux.sh`.
  - `build-windows`: runs `./server/.make/build-windows.sh` then `./client/.make/build-windows.sh`.
  - `test`: runs `./server/.make/test.sh` then `./client/.make/test.sh`.
  - `fmt`: runs `$(MAKE) -C server fmt` and `$(MAKE) -C client fmt`.
  - `lint`: runs `$(MAKE) -C server lint` and `$(MAKE) -C client lint`.
  - `quality`: depends on `fmt lint`.
  - `clean`: runs `$(MAKE) -C server clean` and `$(MAKE) -C client clean`.
  - `run-client`: runs `ARGS="$(ARGS)" ./client/.make/run.sh`.
  - `run-server`: runs `ARGS="$(ARGS)" ./server/.make/run.sh` (using `dev/`).
  - `run-server-demo`: runs `ARGS="--demo $(ARGS)" ./server/.make/run.sh` (using `dev/`).

### 2. Component Makefiles and `.make/` Scripts

- `server/Makefile` (`BINARY_NAME := denali`) and `client/Makefile` (`BINARY_NAME := denali-client`):
  - `.PHONY`: `build build-linux build-windows clean fmt help install install-system lint quality run test uninstall uninstall-system` (plus `run-demo` in `server/Makefile`)
  - `build` -> depends on `build-linux build-windows`
  - `build-linux` -> `./.make/build-linux.sh`
  - `build-windows` -> `./.make/build-windows.sh`
  - `test` -> `./.make/test.sh`
  - `run` -> `./.make/run.sh` (server defaults `--settings` to `<repo>/dev/data/denali-settings.json` seeded from `denali-settings.example.json` (`0600`) and `--log` to `<repo>/dev/logs/denali.log` unless passed)
  - `run-demo` (`server/Makefile`) -> `ARGS="--demo $(ARGS)" ./.make/run.sh` (uses `dev/data/` and `dev/logs/`)
  - `lint` -> `go vet ./...`
  - `fmt` -> `go fmt ./...`
  - `quality` -> `fmt lint`
  - `clean` -> `go clean` and `rm -rf bin/`
  - `install` / `install-system` -> `./.make/install.sh` (`SYSTEM=1` for system-wide)
  - `uninstall` / `uninstall-system` -> `./.make/uninstall.sh` (`SYSTEM=1` for system-wide)
- `.make/build-linux.sh` (`set -euo pipefail`): exports `GOOS=linux`, `GOARCH=${GOARCH:-<host>}` and builds `./server/cmd/denali` -> `server/bin/denali` and `./client/cmd/denali` -> `client/bin/denali-client` (or `bin/<binary>-<GOARCH>` when `GOARCH` differs from the host architecture).
- `.make/build-windows.sh` (`set -euo pipefail`): exports `GOTOOLCHAIN=go1.20.14`, `GOOS=windows`, `GOARCH=${GOARCH:-amd64}`, `CGO_ENABLED=0` and builds `bin/<binary>.exe` (or `bin/<binary>-<GOARCH>.exe` when `GOARCH != amd64`).
- `.make/test.sh` (`set -euo pipefail`): runs `go test -v ./...` in `ROOT_DIR`.
- `.make/install.sh` and `.make/uninstall.sh`: install to `$PREFIX/bin`, `/usr/local/bin` (`SYSTEM=1`), or `~/.local/bin` (respecting `SUDO_USER` home when elevated), mode `755`, failing with `"error: missing binary: <path>"` if not built first.

### 3. Baseline Unit Tests

- `server/server/internal/config/config_test.go`:
  - `TestParseStartsWithoutAPrinter` — default `Parse(nil)` succeeds with expected default `Interval` (`1s`), `Service` (`"PrintControlAgent"`), `Listen` (`"127.0.0.1:8080"`), `Admin` (`"127.0.0.1:8081"`).
  - `TestParseRejectsPrinterFlags` — `--virtual`, `--real`, `--printer` return errors.
  - `TestParse` — explicit `--listen`, `--admin`, `--settings`, `--interval`, `--log`, `--service` flags override defaults; equal `--listen` and `--admin` fails; `--interval 0s` fails; empty `--service` fails.
  - `TestParseDemoAlone` — `--demo` walks parent directories to locate `demo.json` and defaults settings/log to `<demo-dir>/dev/data/` and `<demo-dir>/dev/logs/`.
  - `TestHelpOmitsDemoAndPrinters` — `writeUsage` output contains `--listen`, `--admin`, `--settings`, `--interval`, `--log`, `--service` and omits `demo`, `virtual`, `real`.
  - `TestParseHelpIsFlagError` — `--help` returns `flag.ErrHelp`.
- `server/server/internal/logging/logging_test.go`:
  - `TestSetupAppendsToFile` — creates/appends log lines to a temp file and restores stderr after closing.
  - `TestSetupStderrOnly` — `Setup("-")` and `Setup("")` return a non-nil closer and no error without creating a file.
- `client/client/internal/config/config_test.go`:
  - `TestParseStartsTheTray` — `Parse(nil)` succeeds with non-empty `Machine`, `Interval == time.Minute`, `Demo == false`.
  - `TestParseRejectsOptions` — `--help`, `--server`, `foo` return errors.
  - `TestParseDemo` — `--demo` locates `demo.json`, picks the first enabled account, sets `Server = "http://127.0.0.1:8080"`, `WiFi = true`.

## Acceptance

- Running `make build-linux`, `make build-windows`, `make build`, `make test`, and `make quality` from the repository root all exit `0`.
- `server/bin/denali`, `server/bin/denali.exe`, `client/bin/denali-client`, and `client/bin/denali-client.exe` binaries exist.
- `server/server/internal/config/config_test.go`, `server/server/internal/logging/logging_test.go`, and `client/client/internal/config/config_test.go` tests all pass in `go test -v ./...`.

## Out of scope

- Print queue polling, CUPS integration, and settings persistence (`003`).
- Windows cross-compilation verification against Win32 drivers (`006`, `012`).
- Public user documentation (`013`).

## Tasks

Check a box only in the change that implements that task. One change implements one task and stops. Set this spec to `done` in [INDEX.md](INDEX.md) only when every box is checked. Prefer one git commit per task. Keep each task atomic — do not join independent deliverables with "and".

- [x] 002.1 Root and component Makefiles — create root `Makefile`, `server/Makefile`, and `client/Makefile`, verified by `make help` in root, `server/`, and `client/`.
- [x] 002.2 Build and test shell scripts — create executable `.make/{build-linux,build-windows,test,install,uninstall}.sh` scripts in `server/` and `client/`, verified by `make build` (`build-linux` + `build-windows`) and `make quality`.
- [x] 002.3 Server config unit tests — add `server/server/internal/config/config_test.go` covering all 6 `Test*` cases, verified by `go test -v ./server/internal/config`.
- [x] 002.4 Server logging unit tests — add `server/server/internal/logging/logging_test.go` (`TestSetupAppendsToFile`, `TestSetupStderrOnly`), verified by `go test -v ./server/internal/logging`.
- [x] 002.5 Client config unit tests — add `client/client/internal/config/config_test.go` (`TestParseStartsTheTray`, `TestParseRejectsOptions`, `TestParseDemo`), verified by `make test` from repository root.
