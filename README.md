# Denali

Holds documents on a school print server and forwards allowed jobs to the physical printer.

> English | [Português](README-PT.md)

## Highlights

- Watches a shared virtual queue and pauses incoming jobs while spooling completes
- Forwards approved documents to the physical printer on Windows Server and Linux CUPS
- Synchronizes Active Directory accounts on a schedule and releases domain-joined or registered workstation sessions automatically
- Verifies server reachability before prompting for explicit credentials on non-domain workstations
- Serves a browser Release Station where teachers inspect, release, or cancel held jobs and view print usage
- Enforces local account blocks alongside hierarchical day, week, and month page quotas
- Records an append-only print log with optional spool archiving, CSV export, and browser downloads
- Ships localized English and Brazilian Portuguese web and desktop client interfaces

## Overview

Denali separates a central print-release server (`denali`) from an optional workstation tray client (`denali-client`). Teachers print to a shared virtual queue on the server instead of directly to the physical printer. While each job is evaluated, the server checks blocked accounts, page quotas (`account > group > everyone`), active workstation sessions, synced Active Directory accounts (`denali-accounts.json`), and live directory lookups.

When a workstation is outside Active Directory, the tray client validates explicit credentials against LDAP once over the workstation API without storing passwords on disk, and uses `X-Denali-Token` heartbeats afterward. When a job is held, the teacher sees the localized reason in a desktop notice or opens the Release Station directly via a single-use handoff ticket. All server and client binaries targeting Windows are cross-compiled with Go 1.20.14 so they run on Windows Server 2008 R2 and Windows 7.

For component internals and step-by-step setup instructions, see the [Architecture Guide](docs/architecture.md) and [Deployment Guide](docs/deployment.md).

## Prerequisites

- **Go 1.20.14+** — required for Linux builds (`1.20+`) and Windows 6.1 (`Server 2008 R2` / `Windows 7`) cross-compilation (`GOTOOLCHAIN=go1.20.14`)
- **Windows Print Server** — one physical printer installed locally and a shared virtual queue on `NUL:` (created automatically or via Print Management)
- **Linux CUPS** — `cupsd`, `lpstat`, `lp`, `lpmove`, and `lpadmin` when running the server on Linux
- **Active Directory / LDAP** — reachable LDAP URL, search base DN, and a read-only service account for directory sync and user binds
- **Linux Desktop Client** (optional) — D-Bus session bus with Python 3 GTK3 (`PyGObject`) or `zenity` for tray dialogs

## Installation

### Build from Source

```bash
git clone https://github.com/carlosrabelo/denali.git
cd denali
make test
make build
```

You can also compile per target platform:

```bash
make build-linux     # Linux server/bin/denali and client/bin/denali-client
make build-windows   # Windows server/bin/denali.exe and client/bin/denali-client.exe
```

### Windows Server Installation

Copy `server/bin/denali.exe` into its service folder (for example `C:\Program Files\Denali\denali.exe`), then register and start the Windows Service:

```bat
sc create PrintControlAgent binPath= "\"C:\Program Files\Denali\denali.exe\" --service" start= auto DisplayName= "Denali Print Control"
sc start PrintControlAgent
```

On Windows, all configuration, logs, and history files reside next to `denali.exe`.

### Linux Server Installation

Build the Linux binary and install the systemd unit from [server/deploy/denali.service](server/deploy/denali.service):

```bash
make build-linux
sudo install -m 0755 server/bin/denali /usr/local/bin/denali
sudo mkdir -p /etc/denali /var/lib/denali
sudo install -m 0644 server/deploy/denali.service /etc/systemd/system/denali.service
sudo systemctl daemon-reload
sudo systemctl enable --now denali
```

An initial configuration template is available in [denali-settings.example.json](denali-settings.example.json).

### Data Files

| File / Directory | Purpose | Mode |
| --- | --- | --- |
| `denali-settings.json` | Printers, listener addresses, passwords, LDAP config, language, date format, retention | `0600` |
| `denali-accounts.json` | Snapshot of the last successful directory sync | `0600` |
| `denali-blocks.json` | Locally blocked account names | `0600` |
| `denali-quotas.json` | Page quota rules for everyone, groups, and accounts | `0600` |
| `denali-prints.jsonl` | Append-only JSON Lines print history | `0600` |
| `denali-archives/` | Retained spool byte files (`<jobID>-<unix>.bin`) | `0700` / `0600` |
| `denali.log` | Server runtime log file (or `-` for stderr) | `0644` |
| `denali-client.json` | Client remembered `server` and `user` (never passwords) | `0600` |

### Initial Onboarding

1. Open the Administration web UI on `:8081` (`http://<server>:8081`) and sign in with `owner` and initial password `denali`.
2. Change both the administration and release station passwords under **Access** immediately.
3. Select the physical printer and create or select the shared virtual queue under **Printers**.
4. Configure the LDAP URL, bind DN, password, and search base under **Directory**, then trigger a manual sync.

### Workstation Client

Copy `client/bin/denali-client.exe` (Windows) or `client/bin/denali-client` (Linux) to teacher workstations. `denali-client` accepts no public CLI flags: it coordinates one instance per user session, exposes a system tray icon (`Denali`), automatically authenticates domain-joined Windows accounts, prompts for explicit credentials only after verifying server reachability on non-domain machines, and saves only `server` and `user` under `<UserConfigDir>/denali/denali-client.json`.

## Usage

### Start the Server

```bash
denali --listen 0.0.0.0:8080 --admin 0.0.0.0:8081
```

Override the configuration path or log destination when needed:

```bash
denali --settings /etc/denali/denali-settings.json --log /var/lib/denali/denali.log --interval 1s
```

### Public CLI Flags (`denali`)

| Flag | Default | Description |
| --- | --- | --- |
| `--listen` | `127.0.0.1:8080` | HTTP listen address for the Release Station and `/api/*` |
| `--admin` | `127.0.0.1:8081` | Isolated HTTP listen address for the Administration web UI |
| `--settings` | Platform config path | Path to `denali-settings.json` (sets config and data directories) |
| `--interval` | `1s` | Virtual queue poll interval (`> 0`) |
| `--log` | Platform log path | Log file path or `-` to write to stderr only |
| `--service` | `false` | Run under the Windows Service Control Manager |

### Runtime Log Output

```text
watching queue Denali
release station at http://0.0.0.0:8080
administration at http://0.0.0.0:8081
[HELD] JobID: 1042 | User: maria | Host: \\LAB-01 | Doc: exam.pdf | Reason: quota
[FORWARDED] JobID: 1043 | User: joao.souza | Host: \\SEC-14 | Doc: attendance.xlsx
```

### Listener Isolation and Policy Order

- `--listen` serves only the teacher **Release Station** (`/`, `/login`, `/usage`, `/enter`, `/release`, `/cancel`, `/logout`) and the **Workstation API** (`POST /api/domain`, `/api/login`, `/api/online`, `/api/logout`, `/api/usage`, `/api/held`, `/api/open`).
- `--admin` serves only **Administration** (`/`, `/printers`, `/directory`, `/directory/sync`, `/users`, `/administrators`, `/sessions/end`, `/quota`, `/record`, `/record.csv`, `/record/file`, `/access`) with its own `owner` password and separate cookies.
- Each completed print job is evaluated in strict order: **Blocked account** → **Page quota** → **Active workstation session** → **Synced directory account** → **Live directory check**.

## Project Layout

```text
Makefile                       # Root orchestrator for Linux, Windows, and test targets
denali-settings.example.json   # Sample server configuration file
server/
  go.mod                       # Server Go module (Go 1.20)
  Makefile                     # Server build, test, quality, and install targets
  .make/                       # Server Linux/Windows build and test scripts
  deploy/denali.service        # Systemd service unit
  server/cmd/denali/           # Server CLI and Windows service entry point
  server/internal/             # Queue polling, policy gate, web UIs, LDAP, quotas, logs
client/
  go.mod                       # Client Go module (Go 1.20)
  Makefile                     # Client build, test, quality, and install targets
  .make/                       # Client Linux/Windows build and test scripts
  client/cmd/denali/           # Client tray entry point
  client/internal/             # Identity, API client, single-instance, tray, and dialogs
```

## Development

```bash
make build           # Build server and client for Linux and Windows
make build-linux     # Build Linux binaries into server/bin and client/bin
make build-windows   # Cross-compile Windows binaries (Go 1.20.14)
make test            # Run all Go unit tests in server and client
make quality         # Format and vet both server and client
make clean           # Remove build artifacts
make run-server      # Run the Linux server with local dev/ directories
make run-client      # Run the Linux tray client
```

## License

This project is licensed under the MIT License — see [LICENSE](LICENSE) for details.
