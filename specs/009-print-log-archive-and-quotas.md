# 009 — Print log, archive, and quotas

- Status: `implementing`
- Depends on: `002, 004, 007, 008`

## Goal

Record forwarded jobs in an append-only JSONL print log, optionally archive spool bytes with age-based cleanup, enforce hierarchical page quotas, and expose personal Usage and admin Record/Quota views.

## Invariants

From [000-constitution.md](000-constitution.md):
- `denali-prints.jsonl` is append-only (mode `0600`) and queried from memory after startup load; cancelling a job MUST NOT record a print or count toward quotas.
- `denali-quotas.json` stores only quota rules (`all`, `groups{}`, `accounts{}`); quota resolution precedence is strictly Account > Group > Everyone.
- `OpenFile` in `denali-archives/` rejects any path traversal (`filepath.Base(name) != name`); expired spool files are swept without deleting lines in `denali-prints.jsonl`.
- Blocked accounts still take precedence over remaining quota pages; manual **Release** on the station MUST enforce quotas and report remaining pages (`?ok=quota&left=N`) or exhaustion (`?ok=quota`).

## Behavior

### 1. Print Log, Spool Archive & Quotas (`server/server/internal/record`)

- `prints.go`: `Print{At, User, Machine, Document, Pages, Printer, File}`, `OpenPrints(path)` (`denali-prints.jsonl`), `Add(item)` (mode `0600`), `List(user, from, to)` (newest first), `Used(user, start)` (sum for normalized user since `start`).
- `archive.go`: `SaveFile(dir, name, data)` (`0600`), `Sweep(dir, days, now)` (removes regular files older than `now.AddDate(0, 0, -days)`; no-op if `days <= 0`), `OpenFile(dir, name)` (rejects `filepath.Base(name) != name`).
- `quota.go`: `Rule{Pages uint32, Period string}`, `QuotaFile{All, Groups, Accounts}`, `OpenQuotas(path)` (`denali-quotas.json`), `Get`, `RuleFor(user, groups...)`, `SaveAll`, `SaveAccount`, `SaveGroup` (`Pages == 0` clears rule), `Start(now, period)` (`"day"`, `"week"` Monday 00:00, default `"month"` 1st of month 00:00).

### 2. Forwarder Recording & Gate Quota Enforcement (`forward`, `gate`, `station`)

- Complete `Forwarder.keepFile` (runs `record.Sweep`, captures bytes via `Catalog.Capture`, writes `<jobID>-<unix>.bin` under `denali-archives/`) and `Forwarder.record` (appends `record.Print` when `Record()` is true).
- Wire `Prints`, `Quotas`, `Gate.Quota` (`used + item.TotalPages > rule.Pages` -> `(false, "quota")`), `page.UsePermit`, `page.UseRemain`, and `page.UseSpend` into `station.Run`.

### 3. Release Station Usage & Quota Notices (`web`)

- `GET /usage`: displays `SpendPages`, `SpendLimit` (or `"No limit"`), localized period label, and print table for signed-in directory accounts (or `usage.shared` notice for station-password sessions).
- `POST /release`: checks `s.permit(item)`; if denied with `"quota"`, redirects `/?ok=quota` or `/?ok=quota&left=<remain>` without forwarding.

### 4. Administration Record, CSV, Archive Download, Quota Form & Access Options (`admin`, `i18n`)

- Admin **Users**: add `Used / Limit` column (`syncedRow`) and **Page quota** form (`POST /quota` -> `/users?ok=quota`).
- Admin **Record** (`GET /record`, `GET /record.csv`, `GET /record/file?name=...`): filters by `user`, `from`, `to` (`YYYY-MM-DD`); newest-first print table with Download link or `"File expired"`; CSV export (`when,user,computer,document,pages,printer`, RFC3339, `filename=denali-prints.csv`); safe file download (`application/octet-stream`).
- Admin **Access**: add `record_prints`, `keep_files`, and `keep_days` inputs to `saveAccess`.
- Add `nav.usage`, `page.record`, `period.*`, `usage.*`, `users.quota_*`, `users.used`, `record.*`, `col.{when,printer,file}`, `access.{record,keep,days}`, and `notice.{quota,quota_left,quota_saved}` keys to `i18n` (`en.json` and `pt.json`).

## Acceptance

- `server/server/internal/record/record_test.go`: `TestPrintLogAndQuota`, `TestSweepKeepsFreshFiles`, `TestOpenFileRejectsTraversal`.
- `server/server/internal/forward/forward_test.go`: verifies print log append and archive file creation on `Send`.
- `server/server/internal/web/web_test.go`: `TestUsageShowsTheSignedInAccount`, `TestReleaseEnforcesQuotaAndReportsRemainingPages`.
- `server/server/internal/admin/admin_test.go`: `TestQuotaSaveAndRecordCSVDownload`.
- Human checkpoint: start `./server/bin/denali --demo --log -`, enable **Record what was printed** in Access, set a quota of `3` pages for `maria` in Users, observe `maria`'s 2-page job forwarding while a subsequent job stays held and shows quota feedback, and download `denali-prints.csv` from Record.
- `make test && make quality` pass.

## Out of scope

- Workstation sessions, one-time handoff tickets, and client HTTP API (`/api/*`) (`010`).
- Teacher workstation client (`011`, `012`).

## Tasks

Check a box only in the change that implements that task. One change implements one task and stops. Set this spec to `done` in [INDEX.md](INDEX.md) only when every box is checked. Prefer one git commit per task. Keep each task atomic — do not join independent deliverables with "and".

- [x] 009.1 Print log, spool archive, and quota stores (`record`) — implement `record/{prints,archive,quota}.go` and `record_test.go`, verified by `go test -v ./server/internal/record`.
- [x] 009.2 Forwarder print recording and spool capture (`forward`) — implement `keepFile` and `record` in `forward/forward.go` and update `forward_test.go`, verified by `go test -v ./server/internal/forward`.
- [ ] 009.3 Localization and Release Station `/usage` + quota enforcement (`i18n`, `web`) — add usage/record/quota keys to `i18n`, add `/usage` and quota check in `web/`, and test with `web_test.go`, verified by `go test -v ./server/internal/web`.
- [ ] 009.4 Admin Record tab, Quota form, Access toggles, and `station.Run` wiring — implement `/record`, `/record.csv`, `/record/file`, `/quota`, `record_prints`/`keep_files`/`keep_days` in `admin/` and wire `Prints`/`Quotas`/`Gate.Quota` in `station.go`, verified by `make test && make quality`.
