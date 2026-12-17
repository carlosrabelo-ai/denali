# 013 — Documentation

- Status: `implementing`
- Depends on: `001, 002, 003, 004, 005, 006, 007, 008, 009, 010, 011, 012`

## Goal

Publish full bilingual project documentation (`README.md`, `README-PT.md`) and operator/architecture guides under `docs/` reflecting the implemented and tested Denali system.

## Invariants

From [000-constitution.md](000-constitution.md):
- `README.md` (English) and `README-PT.md` (Brazilian Portuguese) follow **skeleton-readme** section ordering (`Highlights`, `Overview`, `Prerequisites`, `Installation`, `Usage`, `Project Layout`, `Development`, `License`) and stay synchronized in structure and facts.
- Every guide under `docs/` has a mirrored `*-PT.md` Brazilian Portuguese counterpart.
- Public flag tables and help examples document `--listen`, `--admin`, `--settings`, `--interval`, `--log`, and `--service` ONLY — `--demo` is NOT listed in public usage tables.
- Data filenames in all documentation match the English filenames in `000-constitution.md` (`denali-settings.json`, `denali-accounts.json`, `denali-blocks.json`, `denali-quotas.json`, `denali-prints.jsonl`, `denali-archives/`, `denali.log`, `denali-client.json`).
- All documented commands, routes, file paths, and toolchain requirements (including Go 1.20.14 for Windows 6.1 / Server 2008 R2 & Windows 7) match the verified implementation.

## Behavior

### 1. Expanded Bilingual Root READMEs (`README.md`, `README-PT.md`)

- Expand the `001` bootstrap stubs to full product documentation covering:
  - **Highlights**: virtual queue forwarding, AD sync + session release, non-domain credential prompt after server probe, web release station, account blocks + hierarchical day/week/month page quotas, append-only print log + spool retention, Windows + Linux support, EN/PT UI.
  - **Overview**: server + client interaction, synced account book vs live `Authenticate` bind, quota summation, localization model, Go 1.20.14 Windows 6.1 constraint.
  - **Prerequisites**: Go 1.20.14 for Windows builds, Windows print server queues / `NUL:` virtual queue, Linux CUPS requirement, LDAP URL + search base + read-only service account.
  - **Installation**: `make test`, `make build` (or `make build-linux` / `make build-windows`), Windows `sc create PrintControlAgent ...` / `sc start`, Linux `make build-linux` + `server/deploy/denali.service` systemd install, `/etc/denali` and `/var/lib/denali` layout, data files table, initial `owner` / `denali` onboarding, client tray usage.
  - **Usage**: runtime log examples, station vs administration isolation, public CLI flag table (omitting `--demo`), release/cancel/forward/quota/block behavior.
  - **Project Layout**, **Development** (`make build`, `make build-linux`, `make build-windows`, `make test`, `make quality`), and **License** (MIT linking [LICENSE](../LICENSE)).

### 2. Architecture Guide (`docs/architecture.md`, `docs/architecture-PT.md`)

- Documents the monorepo package boundaries (`server/server/internal/*`, `client/client/internal/*`), poll loop (`agent`, `hold`, `spool.Follow`), policy gate precedence (`block > quota > session > synced book > live LDAP`), storage files (`0600` atomic JSON and append-only JSONL), client HTTP API (`/api/*` + one-time `/enter?ticket=...`), and platform abstraction boundaries (`spool`, `printers`, `paths`, `service`, `console`, `identity`, `instance`, `form`, `tray`).

### 3. Deployment & Operations Guide (`docs/deployment.md`, `docs/deployment-PT.md`)

- Step-by-step setup and troubleshooting for:
  - **Windows Server 2008 R2** (`winver` 6.1 check, `denali.exe`, `NUL:` shared virtual queue creation, `PrintControlAgent` service) and **Windows 7** teacher PCs (`denali-client.exe`, domain vs Wi-Fi flow).
  - **Linux** (CUPS queue setup, `lpmove`, `/etc/denali`, `/var/lib/denali`, `denali.service`, GNOME AppIndicator / GTK3 / zenity client dependencies).
  - **Active Directory & Quotas** (read-only LDAP service account, UPN suffix, group filter, initial `owner` password rotation, hierarchical quotas, print log retention & CSV export).

## Acceptance

- `README.md`, `README-PT.md`, `docs/architecture.md`, `docs/architecture-PT.md`, `docs/deployment.md`, and `docs/deployment-PT.md` exist and are non-empty.
- `README.md` and `README-PT.md` have matching section headings, reference the MIT `LICENSE`, document the English data filenames, and omit `--demo` from the public CLI flags table.
- All relative links across `README.md`, `README-PT.md`, and `docs/*.md` resolve to existing files.
- `make test && make quality` remains green.

## Out of scope

- Product features deferred beyond this specification cycle (print scripting/filters, Find-Me multi-printer routing, watermarking, Web Print, Mobility Print, Print Deploy, embedded MFP app).

## Tasks

Check a box only in the change that implements that task. One change implements one task and stops. Set this spec to `done` in [INDEX.md](INDEX.md) only when every box is checked. Prefer one git commit per task. Keep each task atomic — do not join independent deliverables with "and".

- [x] 013.1 Expand `README.md` — write full English `README.md` covering Highlights, Overview, Prerequisites, Installation, Usage, Project Layout, Development, and MIT License, verified by link and section checks.
- [x] 013.2 Sync `README-PT.md` — write full Brazilian Portuguese `README-PT.md` mirroring `README.md` section for section, verified by heading parity and link checks.
- [ ] 013.3 Architecture guide (`docs/architecture*.md`) — write `docs/architecture.md` and `docs/architecture-PT.md` documenting packages, gate precedence, storage formats, and client API, verified by non-empty bilingual pair and link checks.
- [ ] 013.4 Deployment guide (`docs/deployment*.md`) — write `docs/deployment.md` and `docs/deployment-PT.md` covering Windows Server 2008 R2, Linux CUPS/systemd, and Active Directory setup, verified by `make test && make quality` and link checks.
