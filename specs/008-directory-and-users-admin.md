# 008 — Directory and users administration

- Status: `implementing`
- Depends on: `002, 005, 007`

## Goal

Expose Active Directory configuration, manual sync, synced accounts, local blocks, and directory administrators in the administration UI, and enable directory-account authentication on both the release station and administration.

## Invariants

From [000-constitution.md](000-constitution.md):
- The LDAP service account password (`ldap_password`) is NEVER echoed back in rendered HTML; leaving it blank keeps the stored password and displays `"Service account password is already stored."`.
- Once `ldap_url` (or `--demo` directory) is active, the release station asks for a directory username and password and ignores the shared station password.
- A non-administrator directory account on the release station sees and acts ONLY on their own held jobs and recent events; a directory administrator (`Settings.Administrators`) or station-password session sees the whole queue and the administration link.
- `owner` cannot be added to `Settings.Administrators`; directory administrators sign into `--admin` with their directory password (`dir.Authenticate`, `5s` timeout).
- Blocking an account locally takes precedence even when the account is enabled in the synced directory book.

## Behavior

### 1. Administration Directory Tab (`admin`)

- `GET /directory`:
  - Runs `dir.Ping` (`2s` timeout) to render status badge: `ok` (`"LDAP reachable"`), `down` (`"LDAP did not answer"`), `demo` (`"Demo directory"`), or `missing` (`"LDAP is not configured"`).
  - Displays `Book.Status()` sync badge (`Synced`, `Sync failed`, or `Not synced yet`), formatted timestamp, enabled account count, and failure message.
  - Form fields: `ldap_url`, `ldap_base`, `ldap_bind`, `ldap_password`, `ldap_domain`, `sync_minutes` (default `15`), `ldap_group`.
- `POST /directory`: saves LDAP configuration (keeping `LDAPPassword` when blank) -> `/directory?ok=directory`.
- `POST /directory/sync`: runs `syncFn(ctx)` immediately -> `/directory?ok=sync` (or `/directory?ok=failed`).

### 2. Administration Users & Administrators Tab (`admin`)

- `GET /users`:
  - Synced accounts table (sorted by `User`): `User`, `Display name`, `State` (`Enabled`/`Disabled`), and **Block** / **Remove block** action. Empty state: `"No accounts synced."`.
  - Manual **Block account** form (`POST /users` `action=block|unblock` -> `/users?ok=blocked|unblocked`).
  - **Administrators** section (`POST /administrators` `action=add|remove`, rejecting `""` or `"owner"` case-insensitively -> `/users?ok=admin|admin_removed`).
  - **Blocked accounts** table with **Remove block**.
- Update `admin/auth.go`: allow `account.Listed(live.Get().Administrators, user)` to authenticate via `dir.Authenticate(ctx, user, password)` (`5s` timeout).

### 3. Release Station Directory Login & Ownership Filtering (`web`)

- Wire `page.UseDirectory(...)` and `page.UseStaff(...)` in `station.Run`:
  - When `s.ldap() != nil`, `web.Server` switches `/login` to username + password via `dir.Authenticate`, storing `user` in `seat{until, user}` (empty `user` indicates station-password operator).
  - Non-operator directory users (`!s.operator(user)`) see `station.own`, filtered `ownJobs` / `ownEvents`, and no Administration link; `/release` and `/cancel` enforce `s.owns(r, item)`.
  - Directory administrators (`s.staff(user) == true`) and station-password sessions see the entire queue.

### 4. Localization Extensions (`i18n`)

- Add `page.directory`, `page.users`, `directory.*`, `users.*`, `state.*`, `col.display`, `col.state`, `station.own`, `login.user`, `login.admin_lead`, `login.bad_directory`, and `notice.{directory,blocked,unblocked,sync,administrator,administrator_removed}` to both `en.json` and `pt.json`.

## Acceptance

- `server/server/internal/admin/admin_test.go`:
  - `TestBlockUser` — blocks and unblocks a user via `POST /users` and verifies `denali-blocks.json`.
  - `TestDirectoryAdministrator` — adds a directory admin, verifies login on `--admin` via `dir.Authenticate`, and verifies `owner` is rejected from the admin list.
  - `TestSyncAndPingBadges` — verifies `POST /directory` keeps existing `LDAPPassword` when blank and `POST /directory/sync` updates `Book`.
- `server/server/internal/web/web_test.go`:
  - `TestLDAPReplacesStationPassword` — verifies station password fails once directory is configured.
  - `TestDirectoryUserSeesOnlyTheirJobs` — verifies non-admin directory account sees/acts only on own jobs while directory admin sees all jobs.
- Human checkpoint: start `./server/bin/denali --demo --log -`, add `maria` as a directory administrator in `http://127.0.0.1:8081/users`, sign into `http://127.0.0.1:8080` as `joao.souza` / `joao` (seeing only own view), and sign into `:8081` as `maria` / `maria`.
- `make test && make quality` pass.

## Out of scope

- Print log (`denali-prints.jsonl`), spool archive (`denali-archives/`), CSV export, and page quotas (`009`).
- Workstation sessions and client HTTP API (`010`).

## Tasks

Check a box only in the change that implements that task. One change implements one task and stops. Set this spec to `done` in [INDEX.md](INDEX.md) only when every box is checked. Prefer one git commit per task. Keep each task atomic — do not join independent deliverables with "and".

- [x] 008.1 Localization keys for Directory and Users (`i18n`) — add directory, users, state, and directory-login keys to `en.json` and `pt.json`, verified by `go test -v ./server/internal/i18n`.
- [x] 008.2 Admin Directory tab and manual sync (`admin`) — implement `/directory`, `/directory/sync`, Ping badge, and sync status UI in `admin.go`, `extra.go`, and `admin.html`, verified by `go test -v ./server/internal/admin`.
- [ ] 008.3 Admin Users, Blocks, and Directory Administrators (`admin`) — implement `/users`, `/administrators`, and directory-admin auth in `admin/{admin,auth}.go` and `admin.html`, verified by `TestBlockUser` and `TestDirectoryAdministrator`.
- [ ] 008.4 Release station directory login and per-user filtering (`web`) — wire `UseDirectory` / `UseStaff` and `ownJobs`/`ownEvents`/`owns` in `web/` and `station.go`, verified by `TestLDAPReplacesStationPassword`, `TestDirectoryUserSeesOnlyTheirJobs`, and `make test && make quality`.
