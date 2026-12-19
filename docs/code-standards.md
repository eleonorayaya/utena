# Code Standards

## Repo layout

- One `cmd/<name>/` per program.
- `internal/` is flat, with one directory per module.
- Each program's wiring lives in its own `cmd/<name>/`, and only `cmd/` packages import concrete implementations.
- Clients, such as the CLI or a UI, talk to the server only through its API, using the shared API client. They may share general packages, such as config helpers, logging, the command runner and the API types, but never import the server's modules or its wiring.
- Host-side code (`utena op`) never imports a server module or the database, and server code never imports host-side code. depguard enforces both.
- A separate product, such as a browser extension, gets its own top-level directory.

## Package structure

- One file per layer (model, store, service, controller, types), and only the layers the module needs. No empty layers.
- Before adding anything, look for the pattern the repo already has (child processes and their state, API endpoints and client code, config, helpers, tests and fakes) and extend it. Every new file, type, field, option or layer justifies itself against what exists. A parallel mechanism beside an existing one is wrong.
- Request and response types live in `internal/api`, shared by the controllers and the API client.
- Exported fakes live in `testing.go`, next to the interface they fake.
- A type owns its own behaviour: callers compose types and call them, and do not absorb their building, validation or result handling. Why: callers stay small, and each type can be tested and reused on its own.
- A large type's methods are split into files by feature within the package.

## Naming

- Names read well with the package name, so files and types aren't prefixed with it: `service.go` and `host.Service`, not `host.HostService`.
- Constructors are `NewX` and return a concrete pointer.
- Receivers are one letter, used consistently.
- HTTP handlers are verb plus noun: `ListSessions`.
- Fakes are `FakeX`.

## Wiring and lifecycle

- One function builds everything in dependency order.
- Every dependency, including stores and config, is passed to the constructor. No setters after construction, no functional options, no package-level variables used as test hooks.
- A constructor takes a few required arguments. Needing more than about four means the module does too much.
- Constructors never build their own collaborators.
- Modules pass each other concrete services. Interfaces exist only where there are real alternatives behind them.
- The wiring chooses implementations from config, and that's the only place the choice is made.
- One ordered list of modules sets the start order. Stop runs in reverse.
- Only a module that runs something has `Start` and `Stop`.

## Configuration

- One typed top-level config struct, loaded once at start and passed down. Nothing else reads config.
- Each module has its own config struct, embedded in the top-level struct as needed, and receives only its own.
- Every setting follows one precedence order: defaults, then the config file, then environment variables, then flags.
- Config is plain code, with no reflection. Each config struct has `Defaults`, `RegisterFlags`, `ApplyEnv` and `Validate`, and the loader calls them explicitly at load time.
- The config file is JSON, decoded with the standard library, rejecting unknown fields.
- One config file per install. Each program reads only its own sections of it.

## HTTP routing

- chi. Paths follow the client's view, so anything scoped to a session lives under `/sessions/{id}/`. The module that owns a resource serves its routes with its own controller and service, wherever they're mounted.
- Global middleware handles request logging and panic recovery.
- Every route belongs to a module. None are defined in the wiring.
- Each resource has its own controller with its own `Routes()`, and the module mounts its controllers. There are no separate router types.
- Routes are plain resources, plus named actions for anything beyond create, read, update and delete: `POST /sessions/{id}/start`.
- Anything that streams uses server-sent events, which need only the standard library.

## Controllers

- HTTP handlers are thin: parse the request, authorize it, call the service, render the result.
- Controllers enforce authorization. Middleware identifies the caller and handles shared checks. Services trust their callers.
- Validation lives in the service, so the rules are the same over HTTP and from code. Controllers only check that a request is well formed.
- Path and query parameters are parsed with shared helpers.
- A controller calls only its own module's service and contains no business logic.

## Responses

- Responses have their own types, separate from database models, so a schema change doesn't change the API.
- One helper renders success and one renders errors.
- Lists are wrapped in a named key: `{"sessions": [...]}`.
- JSON keys are snake_case. Optional fields are pointers with `omitempty`.
- 201 for creates, 202 for work that continues in the background, 204 when there's nothing to return.
- Error bodies have one shape.

## Errors

- One app error type with categories (not found, invalid, conflict, unavailable), mapped to HTTP status in one place.
- Unexpected errors return a generic message. The details go to the log.
- Every not-found sentinel is an app error, so it always renders as a 404.
- Sentinel errors by default. A custom error type only when the error carries data.
- Messages are lowercase, with no "failed to", and always wrap with `%w`.
- Errors are returned, not logged and dropped. Only explicitly best-effort work logs and continues.

## Interfaces

- An interface exists only where there are real alternatives. It's defined in the package that owns the concept, and each implementation lives in its own package.
- A store a service depends on is the one case with its interface and both implementations in one package: the service takes a small interface defined by what it calls, and the SQL store and its in-memory fake in `testing.go` implement it. Why: a service test on the fake needs no database, and a database per test was the suite's cost.
- No adapter structs bridging one module's service to another module's interface.
- A capability only some implementations have is its own small interface, checked by type assertion. It's never used to grow an interface.
- Each implementation has a compile-time check: `var _ command.Runner = (*Exec)(nil)`.

## Communication between modules

- Modules call the modules below them directly. That's the default.
- Events are only for a lower module to tell an upper module that something changed, since the lower one can't call the upper one.
- Each event has a typed payload, defined in the package that publishes it.
- Event subscriptions are set up in the wiring, so every flow is visible in one place.
- Event handlers run on the publisher's goroutine and must return quickly. Slow work is handed off to the worker system.
- Publishing an event never fails the publisher. The event bus logs event handler errors.

## Database models

- Every model has a generated string ID and created and updated timestamps. Deletes are hard deletes.
- Statuses are string types with constants. Every status column has a default.
- No JSON columns without explicit approval for the specific case. Use columns or child tables instead.
- A model holds only stored fields. Computed values go in service or response types.
- Composite unique indexes are named. Child rows cascade-delete with their parent.
- A reference to another module's record is a plain ID field, with no GORM association across modules.
- Fields are required (`NOT NULL` with a default) unless "not set" means something different from zero. Nullable columns use `sql.Null[T]`.
- Updates don't depend on telling "not sent" apart from "set to null". Use named actions instead.

## Stores

- A store is a struct holding the database directly, built with `NewStore`, for one model.
- Store methods return an error. A lookup that finds nothing returns the module's not-found sentinel.
- Updates write only the columns they change.
- Upserts are a single `ON CONFLICT` statement.
- State changes are compare-and-set: update only when the row is in an expected status, then check whether a row changed.
- A store returns only its own model. There are no queries against another module's tables. Services compose across modules with batch lookups by ID.
- Unique violations are detected with GORM's translated errors.
- Stores use only portable SQL. Anything specific to one database lives in the database package.

## Transactions and migrations

- A write that spans several rows in one module runs in a transaction.
- Writes that span modules are made of steps that are safe to re-run, ordered so a partial failure is finished by running it again. There's no hand-written undo.
- Schema and data changes are versioned migrations, each applied once and recorded in a table. There's no AutoMigrate and no backfilling at startup.
- A migration is portable SQL or one list per database.

## Files on disk

- A module that touches the filesystem takes a filesystem interface at construction. Tests use an in-memory one.
- A write that must not be left half-done writes to a temp file, syncs it, and renames it into place.
- Each file has one owning module, and everything else goes through that owner. There are no global locks around files.

## Domain logic and state

- Model methods may derive state from the model's own fields, with no I/O.
- Each status type has one transition table of allowed changes. Every status change goes through it.
- Status sets used as guards are named package-level values next to their status type.
- A rollup across statuses is one function with an explicit priority order.

## Services

- A long operation saves its record, returns, and finishes in the background. The record's status shows progress.
- On start, unfinished operations resume from their saved records. Every step is safe to re-run.
- Per-key locking uses one shared helper.
- In-memory service state is behind a mutex and only for what's fine to lose on restart. Anything that must survive goes in the database.
- "Already exists" and "already gone" count as success wherever retries are expected.

## Concurrency and background work

- Request-scoped work uses the request's context.
- All background work, one-off and periodic, goes through one central worker system. Periodic work is a named job. The worker system gives each job its own context, which is cancelled on shutdown and can carry a timeout, and shutdown waits for running jobs. Nothing else starts goroutines for background work.
- A job receives only an ID and loads what it needs.
- A job can be queued under a key. Queuing a key that's already waiting does nothing.
- Work that must stay in order for the same thing runs through a queue drained by a single worker.
- Each module's timeouts are in its config, with defaults.
- One clock interface is passed in at construction and faked in tests.
- Generation counters are used to ignore stale goroutines or connections after a reconnect.
- A slow streaming client is disconnected and re-syncs when it reconnects.

## External processes and systems

- External commands run through one shared command runner, which tests fake. Errors include the command's stderr, trimmed.
- Each client for an outside system lives in its own package, implementing the interface its domain owns. Only that package knows the wire protocol.
- Reconnects and retries use one shared helper with exponential backoff and a cap.
- After reconnecting to a stream, re-sync the full state. Don't assume no events were missed.
- Every call to an outside system has a timeout from config, applied by cancelling its context.
- List calls paginate until done, or stop at a stated limit.

## Rex

- Every call to Rex goes through the `rex` package, with `--autostart=false`. No other product code runs `rex`.
- Lua in a host's Rex config stays tiny: check the arguments, start a pane, return. All logic lives in Go. Actions check every argument themselves, because Rex doesn't reject missing ones.
- Host-side code trusts nothing it's given. It derives every path from its own config and IDs, rejects anything that could escape its root, and passes `--` before every git source.
- Program Status messages are one line, at most 2048 bytes after encoding, with control characters removed. A report that breaks those rules is dropped by Rex without a word.
- A Program Status record counts only from the pane that owns it.
- Rex event payloads are never logged. They can hold clipboard contents and notification text from sessions that aren't utena's.
- A claim about how Rex behaves is checked on a throwaway Rex server, with its own socket, state directory and config, before code relies on it. Tests never run Rex. They use the fake (`rex.FakeRunner`), and the suite fails any test that tries the real one. Checking a claim on a throwaway server is design-time work done by a person, not a test.

## CLI

- The CLI mirrors Rex's: command names, arguments, flags, target rules, `--json` output and exit codes. It only differs where mirroring would cause a problem.
- Every noun that lists with `ls` gets `show ID` for one item, and `ls` never takes an ID (bad usage, exit 2). A noun gets `show` when it is built, not before.
- Every `ls` prints a table with an upper-case header row and space-padded columns, and prints nothing when the list is empty. `ls` and `show` take `--json`, which prints one compact line with the list under a named key. A command that returns a result rather than a list, such as `work take`, keeps plain rows with no header.

## Logging

- `slog`, with structured key/value fields.
- Every log call that has a context passes it (`slog.InfoContext`), so request and job IDs come along automatically.
- One key per concept, defined as constants in one place: `session_id`, `host`.
- Levels:
  - error: something failed and nothing else will report it;
  - warn: something degraded but worked;
  - info: a state change;
  - debug: everything else.
- The worker system and the HTTP middleware log start, finish and duration for every job and request. Services don't.
- Log levels come from config. The database library's logging has its own level in config, like everything else.

## Tracing

- OpenTelemetry tracing throughout, even before anything collects it.
- HTTP requests, jobs, calls to outside systems and database queries each get a span, through standard instrumentation where it exists.
- The exporter comes from config. The default exports nothing.
- Log lines include the trace and span IDs.

## Tests

- testify everywhere: `require` for setup and preconditions, `assert` for checks.
- Tests are in the same package but use only what a caller would: constructors and exported methods.
- Names are `TestType_Behaviour`.
- A table test whenever cases differ only in inputs and outputs.
- Tests run in parallel by default (`t.Parallel()`).
- A test gets a database only when it tests SQL: a store, a migration, a query. It gets its own fresh database from one shared test-database helper, and per-package setup returns a harness struct. Why: a migrated database per test is the suite's cost, and logic that does not depend on SQL does not need one.
- `task test` is the fast suite and needs no database: a test that asks for a database skips when `UTENA_TEST_DATABASE` is unset. The db suite (`task test:db`) runs on SQLite. Postgres (`task test:db:postgres`) runs only the dialect surface: everything in `internal/database` and the store tests of the other packages, picked by the name prefix `TestStore_` (`go test -run ^TestStore_`). A test gets that prefix only when it tests SQL or a migration: a constraint, a transaction, concurrency in SQL, ordering or a dialect difference. The integration suite (`internal/e2e`, `internal/sidecare2e` and `cmd/utena`, `task test:integration`) runs once, on SQLite. Why: running the tests of 13 packages on both databases proved the same logic twice; only SQL can differ between them. A prefix by name keeps a store test next to its package's other tests, where moving them into store-only files would have split every package's helpers.
- Put a test in the cheapest suite that can prove it: fast, then db, then integration.
- TUI page, dialog and frame tests assert on behaviour, not on a golden file of the drawn screen: drive the model with teatest (send keys, `WaitFor` text) or call `Update`/`View` directly, and assert on the stripped text (what is shown, in what order, what is visible at a given size) and on the messages a key sends. There are no golden files for pages. A shared component keeps at most one small golden, and only when its look cannot be asserted simply; prefer assertions on its stripped text plus one that it uses the right theme role (`tuitest.RoleTheme`, `RequireFg`, `RequireBold`). Why: a change to one shared component (the field look, the key bar, a glyph) rewrote every page golden that draws it, and two PRs that each regenerated the same golden against a different `main` broke when combined; an assertion fails only for the behaviour it names.
- A test script that must run (a bd shim, a stub of rex) is written with `execfile.Write` and finds its state from its own path (`${0%/*}`), not from text baked into it. Why: macOS checks a new executable the first time it runs, about 4 s each, so a script per test cost minutes; `execfile.Write` links one copy per content, which is checked once.
- Every interface has a hand-written fake that can inject errors and record calls, in the `testing.go` of the package that owns the interface. A fake of a store has a contract test: one set of cases in the package's tests that runs against the fake and against the real store (the real one as a `TestStore_` test), so the fake cannot drift from the SQL. `internal/assignment` (`FakeStore`, `store_contract_test.go`) is the pattern to copy. The same holds for a fake of another service a service calls: `assignment.FakeProjects` and `FakePeople` (`collaborators_contract_test.go`) run the same cases as `project.Service` and `person.Service` over their real stores. Why: a fake that nothing checks passes tests the real store would fail.
- Async work is awaited with `Eventually`, or driven directly through the fake clock and worker system. Never bare sleeps.
- Shared test helpers live in one test-support package, not copied between packages.
- HTTP tests use `httptest` against the module's routes. A fake of another process's HTTP API (bd serve) is one exported fake in `testing.go` (`bd.FakeServe`), used by every package that needs it.
- `norex` stubs rex and bd in every test package. A package that must run the real bd, in a rig of its own (`internal/bdcontract`), calls `norex.RunAllowing(m, "bd")` and skips unless `task test:contract` set `UTENA_CONTRACT`. Run that task whenever the pinned bd changes, with `TMPDIR` under `/tmp` (bd refuses a project under macOS's `/var/folders` as unsafe).
- End-to-end cases (`internal/e2e`) run the real `utena` binary, built once by the test, against an in-process server with the bd shim, with an explicit child environment. They check exit codes, output and the exact bd calls a command caused. They never start rex, a real bd or a server outside the test. A case registers itself with `add` from its own file and needs no edit of a shared one; `go test -run 'TestE2E/work_new'` runs one.

## Code style

- No code comments unless they're explicitly asked for.
- golangci-lint is the one tool for formatting and linting, configured in one `.golangci.yml`. It formats with gofumpt and goimports, and enforces rules it can check (allowed imports, banned calls) with built-in linters before any custom ones.
- Generics only for small, clearly reusable helpers, never for domain types.
- Anything that does I/O or can block takes a context as its first argument.

## Tooling

- Task is the only way to build, run, test, format and lint. Nobody runs `go` directly.
- `task test` runs without the race detector; `task test:race` is the same suite with it. CI runs `task test` on every PR and `task test:race` on the merge queue and on `main`, so a race is caught before it lands on `main`, not on every push to a PR. Why: the race detector needs cgo and a C compiler, which the self-hosted runners that run `task test` do not have, and it slows the run (30 s with it against 24.5 s without on a 12-core Mac). The other suites (`test:db`, `test:integration`) still run with it.
- `task fmt` and `task lint` both run through golangci-lint.
- CI runs on PRs into `main`: `task lint` (which also checks formatting), `task test` (fast, no race detector), `task test:race` (on the merge queue and `main` only), `task test:db` on SQLite, `task test:db:postgres` (the dialect surface only), `task test:integration`, and, when the change touches more than `internal/tui`, `server.yml`, which builds the image and runs it on each database (start, health, clean stop on SIGTERM, sidecar) and, on a push to `main`, pushes it. Run by hand only what CI can't: checks specific to a task (such as greps), the private-name scan, and anything needing a real Rex, agent or OIDC provider.
- `task install` builds and installs `utena-server` and `utena`.
- Dependency versions are pinned. Tools such as golangci-lint are pinned with `go tool` in a separate `tools/go.mod`, so their dependencies stay out of the main module, and are never installed globally.
- No per-package `CLAUDE.md` files. The root `CLAUDE.md` and this doc are the guidance.
