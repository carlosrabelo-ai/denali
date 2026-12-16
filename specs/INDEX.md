# Spec index

Denali (a Go 1.20+ monorepo print-release system with a print server `denali` and a teacher workstation client `denali-client` that holds documents on a school print server and forwards allowed jobs to the physical printer) is defined by the specs in this directory. There is no checklist beside them.

Specs start as `draft`. Refine the text until it is stable. No source or test is added while a spec is `draft`.

When implementation opens, follow numeric order. One spec is `implementing` at a time. Inside it, implement the first unchecked task and stop. The next task starts only when work on it is opened. Prefer one git commit per task.

Task boxes live in the spec file, not here.

| Status | Meaning |
| --- | --- |
| `draft` | Text is in the tree and still being refined. Do not implement. |
| `specified` | Text is accepted. Still do not implement until it moves to `implementing`. |
| `implementing` | The one open spec. Its first unchecked task is the only work in progress. |
| `done` | Every task in that file is checked and its tests pass. |

## Order

`000` → `001` → `002` → `003` → `004` → `005` → `006` → `007` → `008` → `009` → `010` → `011` → `012` → `013`.

Gates:

- `001` establishes the monorepo directory layout, root `LICENSE` (MIT), root `README.md` and `README-PT.md` stubs, `demo.json`, and compilable `denali` and `denali-client` CLI skeletons before feature specs.
- `002` provides the root and component `Makefile`s, `.make/` helper scripts, and baseline test/quality harness (`make build`, `make test`, `make quality`) before feature specs (`003`..`012`).
- `003`..`006` deliver a complete, cross-platform working print-release server early: queue polling and holding on real Linux CUPS and `--demo` (`003`), Release Station web release/cancel to real printers (`004`), Administration Printers/Access tabs with virtual queue creation and live port rebinding (`005`), and Windows Win32 spooler/service + Linux systemd (`006`).
- `007`..`010` add Active Directory / LDAP sync and automatic release (`007`), browser Directory/Users/Administrators management (`008`), append-only print logs, spool archiving, and hierarchical page quotas (`009`), and workstation sessions plus the `/api/*` client HTTP API (`010`).
- `011` and `012` implement the teacher workstation client (identity detection and `/api/*` session renewal loop, then single-instance coordination, native dialogs, system tray, and local panel) against the API locked in `010`.
- `013` is the final documentation spec; full bilingual `README.md` / `README-PT.md` depth and `docs/` guides wait until all code and tests (`001`..`012`) are complete. The bootstrap `README*` stubs and `LICENSE` are already present from `001`.

## Specs

| Id | Status | Depends on | Spec |
| --- | --- | --- | --- |
| 000 | `done` | none | [Constitution](000-constitution.md) |
| 001 | `implementing` | 000 | [Foundation](001-foundation.md) |
| 002 | `draft` | 001 | [Test infrastructure](002-test-infrastructure.md) |
| 003 | `draft` | 001, 002 | [Print queue and hold server](003-print-queue-and-hold-server.md) |
| 004 | `draft` | 002, 003 | [Release station and forwarding](004-release-station-and-forwarding.md) |
| 005 | `draft` | 002, 003, 004 | [Printer administration and live settings](005-printer-admin-and-live-settings.md) |
| 006 | `draft` | 002, 003, 004, 005 | [Windows spooler and service](006-windows-spooler-and-service.md) |
| 007 | `draft` | 002, 003, 004, 005 | [Directory sync and automatic release](007-directory-sync-and-auto-release.md) |
| 008 | `draft` | 002, 005, 007 | [Directory and users administration](008-directory-and-users-admin.md) |
| 009 | `draft` | 002, 004, 007, 008 | [Print log, archive, and quotas](009-print-log-archive-and-quotas.md) |
| 010 | `draft` | 002, 007, 008, 009 | [Workstation sessions and client API](010-workstation-sessions-and-client-api.md) |
| 011 | `draft` | 002, 010 | [Client registration and session loop](011-client-registration-and-session.md) |
| 012 | `draft` | 002, 011 | [Client desktop UI and tray](012-client-desktop-ui-and-tray.md) |
| 013 | `draft` | 001, 002, 003, 004, 005, 006, 007, 008, 009, 010, 011, 012 | [Documentation](013-documentation.md) |
