# 007 — Directory sync and automatic release

- Status: `implementing`
- Depends on: `002, 003, 004, 005`

## Goal

Normalize user accounts, sync Active Directory / LDAP accounts on startup and on an interval, store local account blocks, and automatically forward permitted jobs via `gate.Gate` while keeping held jobs annotated with reason tags.

## Invariants

From [000-constitution.md](000-constitution.md):
- `account.Name` normalizes `DOMAIN\user` and `user@domain` to `sAMAccountName` (`user`) with case-insensitive matching.
- Policy gate precedence is strictly: blocked account (`"blocked"`) > page quota (`"quota"`) > workstation session > synced directory `Book` (`"unsynced"`, `"missing"`, `"disabled"`) > live `Dir.Enabled` (`5s` timeout) when `Book == nil`.
- Held jobs are re-evaluated on every poll so a directory sync or unblock automatically forwards a previously paused job.
- A failed LDAP `Sync` MUST preserve the previous `Book` contents and record the failure message; passwords are NEVER written to `Book`, `denali-accounts.json`, or logs.
- `denali-accounts.json` and `denali-blocks.json` use atomic temp-file writes (`.tmp` + mode `0600` + `os.Rename`).

## Behavior

### 1. Account Normalization (`server/server/internal/account`)

- `Name(user string) string`: trims whitespace, takes substring after last `\`, takes substring before `@`, trims whitespace again.
- `Listed(names []string, user string) bool`: compares `Name(user)` against `Name(item)` via `strings.EqualFold`; empty normalized name returns `false`.

### 2. Persistent Account & Block Stores (`server/server/internal/record`)

- `jsonfile.go`: `writeJSON(path, value)` ensures parent dir `0o700`, writes indented JSON + `\n` to `path + ".tmp"` (`0o600`), and renames atomically; `readJSON(path, dest)` ignores `os.ErrNotExist` and empty files.
- `accounts.go`: `Account{User, Display string; Disabled bool; Groups []string}`, `AccountFile{At time.Time; Accounts []Account}`, `LoadAccounts(path)`, `SaveAccounts(path, file)` (`denali-accounts.json`).
- `blocks.go`: `Blocks` (`OpenBlocks(path)` on `denali-blocks.json`, `List`, `Has`, `Add`, `Remove` case-insensitively).

### 3. Directory Interface, Synced Book, Memory & LDAP (`server/server/internal/directory`)

```go
type Directory interface {
	Enabled(ctx context.Context, user string) (bool, error)
	Authenticate(ctx context.Context, user, password string) error
	Ping(ctx context.Context) error
	Sync(ctx context.Context, group string) ([]Account, error)
}
```

- **`Book`** (`book.go`): `NewBook()`, `Replace(items, at)` (normalizes via `account.Name`, counts enabled, sets `synced = true`, clears `failure`), `Fail(err)` (records `failure` keeping prior `byUser`), `Allow(user) (bool, string)` (`"unsynced"`, `"missing"`, `"disabled"`, `""`), `Groups(user)`, `Status()`.
- **`Current`** (`current.go`): delegates to dynamic `Lookup() Directory` (`"directory unavailable"`, `"ldap is not configured"`).
- **`Memory`** (`memory.go`): `Demo()`, `FromAccounts(items, passwords)`, `Accounts(enabled, passwords)`.
- **`LDAP`** (`ldap.go`, `sync.go` using `github.com/go-ldap/ldap/v3`):
  - `accountDisabled = 0x0002` (`userAccountControl`).
  - `Enabled`: searches `(sAMAccountName=<escaped>)` requesting `dn`, `userAccountControl`.
  - `Authenticate`: rejects blank password (`"credentials refused"`); checks `find` and `!disabled`; falls back to `account.Name(user) + "@" + d.Domain` if entry absent and `Domain != ""`; dials and binds as user DN (`"credentials refused"` on error).
  - `Ping`: dials and binds with `BindDN` / `BindPassword`.
  - `Sync(ctx, group)` (`syncTimeout = 15s`, `NewControlPaging(200)`): empty `group` uses `(&(objectCategory=person)(objectClass=user)(sAMAccountName=*))`; non-empty `group` resolves CN to DN when no `"="` is present (`"group %s not found"`) and filters `memberOf=<dn>`; reads `sAMAccountName`, `displayName`, `userAccountControl`, `memberOf` (extracting CN labels); `WithGroup` appends the synced group CN to each account.

### 4. Policy Gate & Background Sync (`gate`, `station`, `web`, `i18n`)

- **`gate.Gate`** (`server/server/internal/gate`): `Gate{Dir, Book, Sessions, Denied, Quota}`, `Allow(item job.Job) (bool, string)`.
- Add `reason.*` keys (`blocked`, `unsynced`, `missing`, `disabled`, `quota`) to `i18n` (`en.json` and `pt.json`) and render `Entry.Note` tags on the release station table (`web/page.html`).
- Wire `Blocks` (migrating legacy `Settings.Blocked` on startup), `Book` (populated from `demo.json` or `denali-accounts.json`), `openDirectory`, `Gate`, `agent.Route(decision, sender)`, and background `syncDirectory` goroutine (`20s` per sync, repeating every `SyncMinutes`) into `station.Run`.

## Acceptance

- `server/server/internal/account/account_test.go`: `TestName`, `TestListed`.
- `server/server/internal/record/record_test.go`: round-trip tests for `LoadAccounts`/`SaveAccounts` and `Blocks` (`Add`, `Has`, `Remove`).
- `server/server/internal/directory/ldap_test.go`: `TestDisabledBit`, `TestBookAllowAndFailPreservesPrevious`.
- `server/server/internal/gate/gate_test.go`: `TestAllow` (precedence of blocked > book > live directory).
- Human checkpoint: start `./server/bin/denali --demo --log -`; `maria` (1042) and `joao.souza` (1043) are automatically `[FORWARDED]` on the first poll, while `direcao` (1044) stays held with reason badge after spooling finishes.
- `make test && make quality` pass.

## Out of scope

- Browser Directory tab, Users/Synced Accounts table, Administrators management, and directory-account login (`008`).
- Print log, spool archive retention, and page quotas (`009`).
- Workstation sessions and client API (`010`).

## Tasks

Check a box only in the change that implements that task. One change implements one task and stops. Set this spec to `done` in [INDEX.md](INDEX.md) only when every box is checked. Prefer one git commit per task. Keep each task atomic — do not join independent deliverables with "and".

- [x] 007.1 Account normalization (`account`) — implement `server/server/internal/account/account.go` and `account_test.go` (`TestName`, `TestListed`), verified by `go test -v ./server/internal/account`.
- [x] 007.2 Persistent accounts and blocks stores (`record`) — implement `server/server/internal/record/{jsonfile,accounts,blocks}.go` and tests in `record_test.go`, verified by `go test -v ./server/internal/record`.
- [x] 007.3 Directory book, memory, and LDAP client (`directory`) — implement `server/server/internal/directory/{directory,book,current,memory,ldap,sync}.go` and `ldap_test.go`, verified by `go test -v ./server/internal/directory`.
- [x] 007.4 Policy gate (`gate`) — implement `server/server/internal/gate/gate.go` and `gate_test.go` (`TestAllow`), verified by `go test -v ./server/internal/gate`.
- [ ] 007.5 Reason tags on release station (`i18n`, `web`) — add `reason.*` keys to `en.json`/`pt.json` and render `Entry.Note` tag in `web/page.html`, verified by `go test -v ./server/internal/i18n ./server/internal/web`.
- [ ] 007.6 Wire gate and background sync into `station.Run` — connect `Blocks`, `Book`, `openDirectory`, `Gate`, `agent.Route`, and `syncDirectory`, verified by `./server/bin/denali --demo --log -` auto-forwarding `maria`/`joao.souza` and `make test && make quality`.
