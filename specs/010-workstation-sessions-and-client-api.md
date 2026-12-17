# 010 — Workstation sessions and client API

- Status: `implementing`
- Depends on: `002, 007, 008, 009`

## Goal

Track authenticated teacher workstation sessions, expose the JSON HTTP API (`/api/*`) on the release station listener, issue single-use browser handoff tickets (`/enter`), and allow administrators to end machine sessions.

## Invariants

From [000-constitution.md](000-constitution.md):
- `/api/*` routes are served ONLY on `--listen` (release station), NEVER on `--admin`.
- A workstation session allows a print job ONLY when BOTH normalized user (`account.Name`) AND normalized machine (`session.Machine`) match (`session.Store.Allows`).
- `session.Store.Put` replaces any existing session for the same computer; `End` / `EndMachine` / `POST /api/logout` remove every session for that computer.
- Every `/api/*` response sets `Content-Type: application/json; charset=utf-8`, `X-Content-Type-Options: nosniff`, and `Cache-Control: no-store`, accepts `POST` only, and bounds login JSON bodies to `4096` bytes.
- `pass.Store` tickets are `16` random bytes (`32` hex chars), single-use, and expire after `90s`.
- All API JSON keys and error strings are English; `OriginDomain = "domain"` and `OriginWiFi = "wifi"`.

## Behavior

### 1. Workstation Session Store (`server/server/internal/session`)

```go
type Origin string

const (
	OriginDomain Origin = "domain"
	OriginWiFi   Origin = "wifi"
)

type Session struct {
	ID      string
	User    string
	Machine string
	Origin  Origin
	Until   time.Time
}
```

- `Store` (`New()`): `Put`, `Get`, `Touch`, `End` (ends all sessions for `item.Machine`), `EndMachine`, `List` (prunes expired), `Allows(user, machine)` (both non-empty and matching).
- `Machine(name)`: trims whitespace and leading `\`, lowercases.

### 2. Single-Use Handoff Tickets & `/enter` (`pass`, `web`)

- `server/server/internal/pass`: `Ticket{User string}`, `Store` (`New()`, `Issue(ticket)` -> 32-hex ID valid `90s`, `Take(id)` single-use + expiry).
- Release Station `GET /enter?ticket=<id>`: redeems ticket via `passes.Take`, creates `12h` session for `got.User`, sets `denali_session`, redirects `303` to `/` (or `/login` if invalid/expired).

### 3. Client JSON HTTP API (`server/server/internal/api`)

- `Server{Dir, Sessions, Usage, Held, Passes, Page}`, `HeldJob`, `Report`, `Line`; `sessionLength = 12 * time.Hour`.
- Validation: non-`POST` -> `405 {"ok":false,"error":"method not allowed"}`; invalid JSON -> `400 {"ok":false,"error":"invalid request"}`; empty `user` or `machine` -> `400 {"ok":false,"error":"user and machine are required"}`.
- Endpoints:
  - `POST /api/domain`: `Dir.Enabled` -> `OriginDomain` session -> `200 {"ok":true,"token":"..."}` (or `401 {"ok":false,"error":"account not allowed"}`, `503 {"ok":false,"error":"directory unavailable"}`).
  - `POST /api/login`: `Dir.Authenticate` (password never stored/logged) -> `OriginWiFi` session -> `200 {"ok":true,"token":"..."}`.
  - `POST /api/online`: `X-Denali-Token` -> `Sessions.Touch(..., +12h)` -> `200 {"ok":true}` or `401 {"ok":false,"error":"unauthorized"}`.
  - `POST /api/logout`: `X-Denali-Token` -> `Sessions.EndMachine(item.Machine)` -> `200 {"ok":true}`.
  - `POST /api/usage`: `X-Denali-Token` -> `200 Report`.
  - `POST /api/held`: `X-Denali-Token` -> `200 {"ok":true,"jobs":[...]}` (filtered by session user AND machine; empty array `[]`, never `null`).
  - `POST /api/open`: `X-Denali-Token` -> `pass.Ticket{User: item.User}` -> `200 {"ok":true,"url":"<base>/enter?ticket=<id>"}`.

### 4. Admin Sessions Table & `station.Run` Wiring (`admin`, `i18n`, `station`)

- Admin **Users**: add **Sessions** table (`Machine`, `User`, localized `Domain`/`Wi-Fi` origin, **End** button posting to `POST /sessions/end` -> `sessions.End(id)` -> `/users?ok=session`) and `users.sessions*`, `col.{machine,origin}`, `origin.{domain,wifi}`, `notice.session` keys to `i18n`.
- `station.Run`: instantiate `session.New()`, `pass.New()`, `api.Server`, pass `Sessions` to `admin.New` and `gate.Gate`, and dispatch `/api/*` on `stationHost` via `stationRoutes`.

## Acceptance

- `server/server/internal/session/session_test.go`: `TestAllowsUserAndMachine`, `TestPutReplacesTheMachine`, `TestEndMachine`.
- `server/server/internal/pass/pass_test.go`: `TestTicketIsSingleUse`.
- `server/server/internal/web/web_test.go`: `TestEnterOpensTheAccountWithoutAPassword`.
- `server/server/internal/api/api_test.go`: `TestDomainAndWiFi`, `TestOnlineAndUsageUseTheSessionToken`, `TestEachLoginGetsANewToken`, `TestOpenUsesTheSignedInAccount`, `TestHeldFiltersUserAndMachine`.
- `server/server/internal/admin/admin_test.go`: `TestSavePrintersAndEndSession`.
- Human checkpoint: start `./server/bin/denali --demo --log -`, run `curl -s -X POST http://127.0.0.1:8080/api/login -d '{"user":"maria","password":"maria","machine":"LAB-01"}'`, verify the returned token works with `/api/online`, `/api/usage`, `/api/held`, `/api/open`, and `/api/logout`, and confirm `/api/login` on `:8081` returns `404`.
- `make test && make quality` pass.

## Out of scope

- Teacher workstation client (`011`, `012`).
- Public bilingual documentation (`013`).

## Tasks

Check a box only in the change that implements that task. One change implements one task and stops. Set this spec to `done` in [INDEX.md](INDEX.md) only when every box is checked. Prefer one git commit per task. Keep each task atomic — do not join independent deliverables with "and".

- [x] 010.1 Workstation session store (`session`) — implement `server/server/internal/session/session.go` and `session_test.go`, verified by `go test -v ./server/internal/session`.
- [ ] 010.2 Handoff tickets and `/enter` (`pass`, `web`) — implement `server/server/internal/pass/pass.go` (`pass_test.go`) and `GET /enter` in `web/`, verified by `go test -v ./server/internal/pass ./server/internal/web`.
- [ ] 010.3 Client JSON HTTP API (`api`) — implement `server/server/internal/api/api.go` and `api_test.go` covering all 7 endpoints, verified by `go test -v ./server/internal/api`.
- [ ] 010.4 Admin Sessions UI and `station.Run` wiring — add Sessions table (`POST /sessions/end`) + `i18n` keys to `admin/`, wire `session.Store`, `pass.Store`, and `/api/*` dispatch in `station.go`, verified by `curl` against `denali --demo` and `make test && make quality`.
