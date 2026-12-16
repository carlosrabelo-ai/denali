# 003 — Print queue and hold server

- Status: `implementing`
- Depends on: `001, 002`

## Goal

Run a real print-hold server (`denali`) on Linux CUPS or `--demo` that loads persisted settings, polls the configured virtual queue on an interval, pauses incoming non-spooling jobs, and logs each held job once.

## Invariants

From [000-constitution.md](000-constitution.md):
- Jobs where `Spooling()` is true (`StatusSpooling = 0x00000008`) MUST NOT be paused or forwarded while spooling is in progress.
- Jobs already paused before process startup are logged once on first observation without issuing a redundant `Pause` command; if `Pause` fails, the job is NOT marked notified and retries on the next poll.
- Jobs that leave the queue are forgotten by `hold.Tracker`, so a reused job ID is handled fresh.
- `spool.Follow` holds `Pin()` during each poll pass so a live queue switch waits until the active pass finishes.
- Non-Windows CUPS queue code lives under `//go:build !windows` (`spool/open_other.go`, `cmd/denali/run_other.go`).
- `denali-settings.json` is written with mode `0600`; `InitialPassword` (`"denali"`) fills empty passwords.

## Behavior

### 1. Print Job Model (`server/server/internal/job`) & Demo Conversion

```go
const (
	StatusPaused   uint32 = 0x00000001
	StatusSpooling uint32 = 0x00000008
)

const (
	ControlPause  uint32 = 1
	ControlResume uint32 = 2
	ControlCancel uint32 = 3
	ControlDelete uint32 = 5
)

type Job struct {
	ID           uint32
	Printer      string
	User         string
	Machine      string
	Document     string
	TotalPages   uint32
	PagesPrinted uint32
	Status       uint32
}

func (j Job) Paused() bool   { return j.Status&StatusPaused != 0 }
func (j Job) Spooling() bool { return j.Status&StatusSpooling != 0 }
```

- Extend `server/server/internal/demo` with `func (f File) QueueJobs() []job.Job`: converts each `demo.Job` into `job.Job` with `Status = job.StatusSpooling` when `item.Spooling` is true and `Status = job.StatusPaused` otherwise.

### 2. Linux CUPS Wrapper & Parser (`server/server/internal/cups`)

```go
type Runner interface {
	Output(ctx context.Context, name string, args ...string) ([]byte, error)
}

type Exec struct{}

type Queue struct {
	Name   string
	Runner Runner
}

type Printer struct {
	Name   string
	Shared bool
}
```

- `Look() error`: runs `exec.LookPath("lpstat")`; on failure returns `fmt.Errorf("CUPS is not available: %w", err)`.
- `Queue` methods (using `Exec{}` when `Runner == nil`; formatting non-empty output failures as `fmt.Errorf("%s: %s", name, text)`):
  - `Jobs(ctx) ([]job.Job, error)`: runs `lpstat -l -W not-completed -o <q.Name>`; treats errors containing `"no entries"` or `"exit status 1"` (case-insensitive) as `nil, nil`; parses via `ParseJobs`.
  - `Hold(ctx, id) error`: runs `lp -i <id> -H hold`.
  - `Remove(ctx, id) error`: runs `cancel <id>`.
  - `Move(ctx, id, dest) error`: runs `lpmove <id> <dest>`.
- `List(ctx, runner) ([]Printer, error)`: runs `lpstat -p`, parsing lines starting with `"printer <name> ..."` into `Printer{Name: fields[1], Shared: true}`.
- `Ensure(ctx, runner, name) error`: runs `lpadmin -p <name> -E -v file:///dev/null -o printer-is-shared=true`, then `cupsdisable <name>`.
- `ParseJobs(printer, text string) []job.Job` (`cups/parse.go`):
  - Non-indented lines start a job block by extracting `<id>` after the last `"-"` in the first whitespace token (`<printer>-<id>`), defaulting `Status: job.StatusPaused`.
  - Indented `key=value` lines strip surrounding `"` and map `job-name` -> `Document`, `job-originating-user-name` -> `User`, `job-originating-host-name` -> `Machine`, `job-media-sheets`/`job-impressions` -> `TotalPages` (when still `0`), and `job-state` -> sets `Status = job.StatusSpooling` when `value == "5"` or contains `"processing"` (case-insensitive).

### 3. Spool Queues (`server/server/internal/spool`)

```go
type Queue interface {
	Jobs(ctx context.Context) ([]job.Job, error)
	Pause(ctx context.Context, id uint32) error
	Resume(ctx context.Context, id uint32) error
	Delete(ctx context.Context, id uint32) error
	Close() error
}
```

- **`Memory`** (`memory.go`): Thread-safe in-memory queue (`NewMemory`, `Demo`); missing job returns `fmt.Errorf("job %d was not found", id)`.
- **`Idle`** (`idle.go`): No-op queue returning `nil, nil` on `Jobs` and `nil` on all other methods when no virtual queue is configured.
- **`Follow`** (`follow.go`): Live-switchable queue wrapper (`NewFollow(name, current, demo, want, open, onSwitch)`, `Pin`, `Use`, `Name`, `Jobs`/`Pause`/`Resume`/`Delete`/`Close`); switches via `open(name)` (defaulting to `spool.Open`) when `!demo`, closes previous queue, logs `"watching queue %s"`, and triggers `onSwitch(name)`.
- **`open_other.go`** (`//go:build !windows`): `Open(name)` checks `cups.Look()` and returns a `cupsQueue` wrapping `cups.Queue` (also exposing `Move(ctx, id, dest) error`).
- **`open_windows.go`** (`//go:build windows`): minimal placeholder `Open(name)` returning an explicit `"Windows spooler backend is implemented in a later phase"` error until `006` replaces it with the Win32 spooler, keeping `make build` (`build-linux` + `build-windows`) green.

### 4. Hold Tracker, Notifier & Polling Agent (`hold`, `notify`, `agent`)

- **`hold.Tracker`** (`server/server/internal/hold`): `New()`, `Classify(jobs) (pause, report []job.Job)`, `Mark(id)`, `Reset()`, `Known(id) bool`, `Retain(present map[uint32]struct{})`.
- **`notify.Notifier`** (`server/server/internal/notify`): `Held(ctx, item) error`; `Log` writes `"[HELD] JobID: %d | User: %s | Host: %s | Doc: %s | Pages: %d | Spooling: %t"`.
- **`agent.Agent`** (`server/server/internal/agent`):
  - Interfaces: `Syncer` (`Sync(held []job.Job)`), `Decider` (`Allow(item job.Job) (bool, string)`), `Sender` (`Send(ctx context.Context, item job.Job) error`).
  - `New`, `Watch`, `Route`, `Reset`, `Run(ctx)` (`"poll interval must be greater than zero"` if `interval <= 0`).
  - `poll(ctx)` pass: pins queue if supported; fetches `Jobs`; skips `item.Spooling()`; attempts `forward` if `decider != nil && sender != nil` (logging `"[FORWARDED] JobID: %d | User: %s | Host: %s | Doc: %s"` on success or `"forward job %d: %v"` on failure and falling through); calls `Pause` if `!Paused()` (skipping `Mark` on error); records non-empty reason in `notes[item.ID]`; notifies once via `Tracker.Known`/`Mark`; prunes via `Tracker.Retain(present)`; updates `Syncer.Sync` (including `Paused() || Spooling()` jobs) and optional `SetNotes(notes)`.

### 5. Stamp, Settings & Initial Server Runner (`stamp`, `settings`, `station`, `run_other`)

- **`stamp`** (`server/server/internal/stamp`): `Key` (`"iso"`, `"dmy"`, `"mdy"`), `Layout` (`"2006-01-02 15:04"`, `"02/01/2006 15:04"`, `"01/02/2006 15:04"`), `Format(key, t)`.
- **`settings`** (`server/server/internal/settings`): `InitialPassword = "denali"`, full `Settings` struct, `ApplyInitial`, `PageURL`, `Load`, `Save` (`0600`), `Live` (`Open`, `Get`, `Save`).
- **`station.Run(ctx, cfg)`** (`server/server/internal/station`) + **`cmd/denali/run_other.go`** (`//go:build !windows`) + **`cmd/denali/run_windows.go`** (`//go:build windows` placeholder calling `station.Run` on `os.Interrupt` until `006` adds Windows console/SCM):
  - Loads `demo.json` (in `--demo`), resolves `paths.Roots`, opens `settings.Live` + `ApplyInitial`, opens virtual queue (`Memory` in `--demo`, `Idle` when `Virtual == ""`, else `spool.Open(Virtual)`), logs `"no queue selected"` or `"watching queue %s"`, and runs `agent.Agent` until `os.Interrupt`.

## Acceptance

- `server/server/internal/job/job_test.go`: `TestPausedAndSpooling`, `TestControlCommands`.
- `server/server/internal/cups/parse_test.go`: `TestParseJobs` plus mock `Runner` tests for `Jobs`, `Hold`, `Remove`, `Move`, `List`, `Ensure`.
- `server/server/internal/spool/follow_test.go`: `TestFollowSwitchesQueue`, `TestFollowDemoKeepsQueue`.
- `server/server/internal/hold/hold_test.go`: `TestClassify`, `TestClassifyForgetsJobsThatLeaveTheQueue`.
- `server/server/internal/agent/agent_test.go`: `TestPollPausesAndNotifiesOnce`, `TestPollReportsJobAlreadyPaused`, `TestPollRetriesWhenPauseFails`, `TestPollPublishesHeldJobs`, `TestPollSkipsSpoolingJobs`, `TestPollForwardsAllowedJob`, `TestPollHoldsWhenForwardFails`, `TestResetHandlesTheSameJobAgain`, `TestRunRejectsZeroInterval`.
- `server/server/internal/stamp/stamp_test.go` (`TestFormat`) and `server/server/internal/settings/settings_test.go` (`TestRoundTrip`, `TestApplyInitial`, `TestPageURL`, `TestLoadMissing`).
- Human checkpoint: `make build && ./server/bin/denali --demo --log -` starts the hold server, writes `demo-data/denali-settings.json` (`0600`), logs `[HELD]` lines for `demo.json`, and stops cleanly on Ctrl+C; when given a CUPS queue in `denali-settings.json`, `denali` polls real CUPS jobs and holds them.
- `make test && make quality` pass.

## Out of scope

- Web release station, `desk.Board`, `printers.Catalog`, and job forwarding (`004`).
- Administration web UI and live listener rebind (`005`).
- Windows Win32 spooler and service (`006`).
- LDAP directory, print log, quotas, and client API (`007`..`010`).

## Tasks

Check a box only in the change that implements that task. One change implements one task and stops. Set this spec to `done` in [INDEX.md](INDEX.md) only when every box is checked. Prefer one git commit per task. Keep each task atomic — do not join independent deliverables with "and".

- [x] 003.1 Job model and demo queue conversion — implement `server/server/internal/job/job.go` (`job_test.go`) and `demo.File.QueueJobs`, verified by `go test -v ./server/internal/job`.
- [x] 003.2 Linux CUPS wrapper and parser — implement `server/server/internal/cups/{cups,parse}.go` and `parse_test.go` with mock `Runner` coverage, verified by `go test -v ./server/internal/cups`.
- [ ] 003.3 Spool queues and Linux CUPS opener — implement `server/server/internal/spool/{queue,memory,idle,follow,open_other}.go` and `follow_test.go`, verified by `go test -v ./server/internal/spool`.
- [ ] 003.4 Hold tracker, log notifier, and polling agent — implement `hold/hold.go`, `notify/notify.go`, `agent/agent.go`, and their unit tests (`hold_test.go`, `agent_test.go`), verified by `go test -v ./server/internal/hold ./server/internal/agent`.
- [ ] 003.5 Date formatting and settings store — implement `stamp/stamp.go`, `settings/settings.go`, `stamp_test.go`, and `settings_test.go`, verified by `go test -v ./server/internal/stamp ./server/internal/settings`.
- [ ] 003.6 Wire live CUPS and demo hold server — implement initial `station.Run` and `cmd/denali/run_other.go` updating `cmd/denali/main.go`, verified by running `./server/bin/denali --demo --log -` and `make test && make quality`.
