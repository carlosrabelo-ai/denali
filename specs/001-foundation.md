# 001 — Foundation

- Status: `done`
- Depends on: `000`

## Goal

Establish the Denali monorepo root bootstrap files and compilable `denali` server and `denali-client` CLI skeletons that parse flags, locate `demo.json`, resolve platform paths, and configure logging.

## Invariants

From [000-constitution.md](000-constitution.md):
- The git root contains no `go.mod`, `go.sum`, or `bin/` directory; `server/` and `client/` are independent Go 1.20 modules (`github.com/carlosrabelo/denali/server` and `github.com/carlosrabelo/denali/client`).
- No source file may import standard-library packages added after Go 1.20 (`slices`, `maps`, `log/slog`, `cmp`).
- Root `LICENSE` (MIT), root `README.md` stub, and root `README-PT.md` stub are mandatory from the earliest foundation tasks.
- All configuration and data filenames on disk are English (`denali-settings.json`, `denali-accounts.json`, `denali-blocks.json`, `denali-quotas.json`, `denali-prints.jsonl`, `denali-archives/`, `denali.log`).
- `--demo` (and `-demo`) is hidden from `--help` output on both `denali` and `denali-client`; public server flags appear with `--name`; the client rejects all flags except `--demo`.

## Behavior

### 1. Root Bootstrap Files & Demo Fixture

- **`LICENSE`**: Standard MIT license text.
- **`README.md`** and **`README-PT.md`**: Concise bilingual stubs containing only the project name (`Denali`), a one-line purpose statement, build/test commands (`make build`, `make test`, `make quality`), and a pointer to the MIT license. Full product narrative and `docs/` guides wait for `013`.
- **`.gitignore` (root)**: Contains `SECRETS` (`demo/`, `.env`, `.env.*`, `!.env.example`, `*.key`, `*.pem`, `credentials.json`), `EDITORS` (`.vscode/`, `.idea/`, `*.swp`, `*.swo`, `*~`), and `OS` (`.DS_Store`, `Thumbs.db`).
- **`server/.gitignore`** and **`client/.gitignore`**: Go-specific ignores (`bin/*`, `!bin/.gitkeep`, `/denali` or `/denali-client`, `*.exe`, `denali.log`, `denali-settings.json`, `coverage.out`, `coverage.html`).
- **`demo.json`**: Sample school fixture at the repository root:
  ```json
  {
    "virtual": "Denali",
    "real": "HP-Sala1",
    "accounts": [
      {"user": "maria", "password": "maria", "enabled": true, "display": "Maria"},
      {"user": "joao.souza", "password": "joao", "enabled": true, "display": "Joao Souza"},
      {"user": "direcao", "password": "", "enabled": false, "display": "Direcao"}
    ],
    "jobs": [
      {"id": 1042, "user": "maria", "machine": "\\\\LAB-01", "document": "oficio.pdf", "pages": 2, "spooling": false},
      {"id": 1043, "user": "joao.souza", "machine": "\\\\SEC-14", "document": "lista-chamada.xlsx", "pages": 6, "spooling": false},
      {"id": 1044, "user": "direcao", "machine": "\\\\DIR-02", "document": "comunicado.docx", "pages": 1, "spooling": true}
    ]
  }
  ```

### 2. Platform Paths (`server/server/internal/paths`)

```go
type Roots struct {
	Config string
	Data   string
}
```

- Methods on `Roots`:
  - `Settings() string` -> `filepath.Join(r.Config, "denali-settings.json")`
  - `Accounts() string` -> `filepath.Join(r.Data, "denali-accounts.json")`
  - `Blocks() string` -> `filepath.Join(r.Data, "denali-blocks.json")`
  - `Quotas() string` -> `filepath.Join(r.Data, "denali-quotas.json")`
  - `Prints() string` -> `filepath.Join(r.Data, "denali-prints.jsonl")`
  - `Files() string` -> `filepath.Join(r.Data, "denali-archives")`
  - `Log() string` -> `filepath.Join(r.Data, "denali.log")`
  - `Ensure() error` -> `os.MkdirAll` on `r.Config` and `r.Data` with mode `0o700`.
- `Default() Roots`:
  - `paths_other.go` (`//go:build !windows`): returns `Roots{Config: "/etc/denali", Data: "/var/lib/denali"}`.
  - `paths_windows.go` (`//go:build windows`): resolves `os.Executable()` directory (falling back to `"."` on error) and returns `Roots{Config: dir, Data: dir}`.

### 3. Server Logging (`server/server/internal/logging`)

- `Setup(path string) (io.Closer, error)`:
  - Calls `log.SetFlags(log.LstdFlags)`.
  - If `path == ""` or `path == "-"`, sets `log.SetOutput(os.Stderr)` and returns a no-op `io.Closer` and `nil`.
  - Otherwise ensures the parent directory exists (`0o700`) and opens `path` with `os.O_APPEND|os.O_CREATE|os.O_WRONLY` and mode `0o644`; on failure returns `fmt.Errorf("open log %s: %w", path, err)`.
  - Sets `log.SetOutput(io.MultiWriter(os.Stderr, file))` and returns `file, nil`.

### 4. Demo Fixture Discovery (`server/server/internal/demo`)

```go
type Account struct {
	User     string `json:"user"`
	Password string `json:"password"`
	Enabled  bool   `json:"enabled"`
	Display  string `json:"display"`
}

type Job struct {
	ID       uint32 `json:"id"`
	User     string `json:"user"`
	Machine  string `json:"machine"`
	Document string `json:"document"`
	Pages    uint32 `json:"pages"`
	Spooling bool   `json:"spooling"`
}

type File struct {
	Virtual  string    `json:"virtual"`
	Real     string    `json:"real"`
	Accounts []Account `json:"accounts"`
	Jobs     []Job     `json:"jobs"`
}
```

- `Find(dir string) (string, error)`: If `dir == ""`, uses `os.Getwd()`. Walks upward to filesystem root checking `<dir>/demo.json` (`!info.IsDir()`). If not found, returns `fmt.Errorf("demo.json not found; looked in %s", strings.Join(tried, ", "))`.
- `Load(path string) (File, error)`: Reads `path` and unmarshals JSON; wraps unmarshal errors with `fmt.Errorf("demo.json: %w", err)`.

### 5. Server CLI Configuration (`server/server/internal/config`)

```go
type Config struct {
	Interval     time.Duration
	Service      string
	LogPath      string
	Listen       string
	Admin        string
	SettingsPath string
	Demo         bool
	DemoPath     string
}
```

- `Parse(args []string) (Config, error)`:
  - Creates `flag.NewFlagSet("denali", flag.ContinueOnError)` writing usage to `os.Stderr` via `writeUsage`:
    - `--interval` (default `time.Second`, `"how often the queue is read"`)
    - `--service` (default `"PrintControlAgent"`, `"Windows service name"`)
    - `--log` (default `paths.Default().Log()`, `"log file, or - for stderr"`)
    - `--listen` (default `"127.0.0.1:8080"`, `"station and client address"`)
    - `--admin` (default `"127.0.0.1:8081"`, `"administration address"`)
    - `--settings` (default `paths.Default().Settings()`, `"configuration file"`)
  - Strips `--demo` and `-demo` from `args` before `fs.Parse`.
  - Rejects positional arguments with `fmt.Errorf("unexpected argument %q", fs.Arg(0))`.
  - Does NOT expose printer-selection flags (`--virtual`, `--real`, `--printer`) or `--demo` in `writeUsage`, which formats flags as `"  --%s\n        %s (default %q)\n"`.
  - When `Demo` is true: locates `demo.json` via `demo.Find("")`; sets `dataDir := filepath.Join(filepath.Dir(found), "demo", "data")` and `logsDir := filepath.Join(filepath.Dir(found), "demo", "logs")`; if `--settings` was not explicitly passed, creates `dataDir` (`0o700`) and sets `SettingsPath` to `<dataDir>/denali-settings.json`; if `--log` was not explicitly passed, creates `logsDir` (`0o700`) and sets `LogPath` to `<logsDir>/denali.log`.
  - Validation errors:
    - `*interval <= 0` -> `"the interval must be greater than zero"`
    - `*service == ""` -> `"set the service name with --service"`
    - invalid `net.SplitHostPort` on `listen` or `admin` -> `fmt.Errorf("invalid --%s address: %w", name, err)`
    - `*listen == *admin` -> `"the station and the administration use different addresses"`

### 6. Client CLI Configuration (`client/client/internal/config`)

```go
type Config struct {
	Server   string
	Machine  string
	WiFi     bool
	User     string
	Password string
	Interval time.Duration
	Report   bool
	Demo     bool
}
```

(In `011`, `Config` adds `Ready func(register.Client)` and `Notice func([]register.Hold)` callbacks.)

- `Parse(args []string) (Config, error)`:
  - Only accepts `"--demo"` or `"-demo"`. Any other argument returns `fmt.Errorf("unexpected argument %q", arg)`.
  - Reads `os.Hostname()`, failing with `fmt.Errorf("machine name: %w", err)` if empty or errored.
  - Defaults `Interval` to `time.Minute`.
  - When `Demo` is true: walks up from working directory looking for `demo.json` (`"demo.json not found; looked in %s"`), finds the first account where `Enabled && strings.TrimSpace(User) != "" && Password != ""` (else `"demo.json has no enabled account"`), and sets `Server = "http://127.0.0.1:8080"`, `User`, `Password`, `WiFi = true`.

### 7. Executable Skeleton Entry Points

- `server/server/cmd/denali/main.go`: Parses `os.Args[1:]`; exits `0` on `flag.ErrHelp`; writes `"denali: %v\n"` to stderr and exits `2` on parse error; sets up `logging.Setup(cfg.LogPath)` (exit `1` on failure); prints resolved startup info and exits `0` cleanly (live queue polling arrives in `003`).
- `client/client/cmd/denali/main.go`: Parses `os.Args[1:]`; writes `"denali-client: %v\n"` to stderr and exits `2` on parse error; prints resolved machine/demo summary and exits `0` cleanly (session loop and tray arrive in `011` and `012`).

## Acceptance

- Root files `LICENSE` (MIT), `README.md` stub, `README-PT.md` stub, `.gitignore`, `server/.gitignore`, `client/.gitignore`, and `demo.json` exist.
- `cd server && go build -o bin/denali ./server/cmd/denali && ./bin/denali --help` exits `0` and displays `--listen`, `--admin`, `--settings`, `--interval`, `--log`, `--service` without `--demo` or printer flags.
- `cd server && ./bin/denali --demo --log -` exits `0` after loading `demo.json`.
- `cd client && go build -o bin/denali-client ./client/cmd/denali && ./bin/denali-client --bad` exits `2` with `denali-client: unexpected argument "--bad"`.
- `cd client && ./bin/denali-client --demo` exits `0` after resolving `maria` from `demo.json`.

## Out of scope

- Root and component `Makefile`s, `.make/` scripts, and unit test suites (`002`).
- Real CUPS queue polling, settings persistence, and `demo.File.QueueJobs` (`003`).
- Web release station, forwarding, and administration (`004`, `005`).
- Windows spooler/service, LDAP, print logs/quotas, client API, and desktop client (`006`..`012`).
- Full bilingual `README*` and `docs/` (`013`).

## Tasks

Check a box only in the change that implements that task. One change implements one task and stops. Set this spec to `done` in [INDEX.md](INDEX.md) only when every box is checked. Prefer one git commit per task. Keep each task atomic — do not join independent deliverables with "and".

- [x] 001.1 Bootstrap root files — create `LICENSE`, `README.md` stub, `README-PT.md` stub, root `.gitignore`, component `.gitignore` files, and `demo.json`, verified by file presence and valid JSON in `demo.json`.
- [x] 001.2 Initialize Go modules — create `server/go.mod` and `client/go.mod` pinned to `go 1.20` with required module paths.
- [x] 001.3 Server platform paths — implement `server/server/internal/paths/{paths,paths_other,paths_windows}.go`, verified by `go vet ./server/internal/paths`.
- [x] 001.4 Server logging setup — implement `server/server/internal/logging/logging.go`, verified by `go vet ./server/internal/logging`.
- [x] 001.5 Demo loader and server CLI config — implement `server/server/internal/demo/demo.go` and `server/server/internal/config/config.go` with `--demo` discovery and flag validation, verified by `go build ./server/cmd/denali`.
- [x] 001.6 Server skeleton binary — create `server/server/cmd/denali/main.go` wiring flag parsing and logging setup, verified by `./bin/denali --help` and `./bin/denali --demo --log -`.
- [x] 001.7 Client config and skeleton binary — implement `client/client/internal/config/config.go` and `client/client/cmd/denali/main.go`, verified by `./bin/denali-client --demo` and `./bin/denali-client --bad`.
