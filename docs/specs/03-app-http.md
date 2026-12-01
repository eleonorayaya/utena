# 03: Server app and HTTP

Adds `utena-server`'s wiring, the start and stop order, logging and an HTTP server on a Unix socket with no routes yet. Read `docs/code-standards.md` first, especially Wiring and lifecycle, HTTP routing, Controllers, Responses, Errors and Logging. Needs spec 02.

## Scope

- `internal/lifecycle`:
  - `Run(ctx context.Context, modules ...Module) error` starts the modules in order, waits for `ctx` to end, then stops them in reverse. If a start fails, it stops the ones already started, in reverse, and returns the error.
  - `Module` is a module that runs something: `Start(ctx context.Context) error` and `Stop(ctx context.Context) error`.
- `cmd/utena-server` holds the wiring. It loads config, constructs everything in dependency order, and calls `lifecycle.Run` with a context cancelled on SIGINT or SIGTERM. It exits 0 after a clean stop and 1 on an error.
- `internal/logging`:
  - `New(cfg Config) *slog.Logger`, a text handler on stderr.
  - `Config{Level}`, with file key `level`, `UTENA_LOG_LEVEL` and `--log-level`, one of `debug`, `info`, `warn` or `error`, default `info`. It's added to the top-level config as `Log`.
  - The log keys, as constants: `session_id`, `host`, `repo_id`, `agent_id`, `method`, `path`, `status`, `duration`, `error`.
- `internal/apperr`: the app error type, with a code (`not_found`, `invalid`, `conflict`, `unavailable`) and a message. Constructors for each code wrap an underlying error with `%w`, so `errors.Is` and `errors.As` work through it.
- `internal/httpx`, the HTTP server and its helpers:
  - `Render(w, status, v)` writes JSON. `RenderError(w, r, err)` maps an app error to its status and body, `{"error": {"code", "message"}}`. Any other error becomes a 500 with code `internal` and message `internal error`, and the real error is logged.
  - Helpers to read a path parameter and to decode a JSON body. A body that isn't valid JSON, or has unknown fields, is `invalid`.
  - `Server`, a lifecycle module:
  - `Config{Socket, ShutdownTimeout}`, the `server` section of the config file:
    - `socket` / `UTENA_SOCKET` / `--socket`, default `$XDG_RUNTIME_DIR/utena-next/server.sock`, or `~/.local/state/utena-next/server.sock` when `XDG_RUNTIME_DIR` is unset;
    - `shutdown_timeout` / `UTENA_SERVER_SHUTDOWN_TIMEOUT` / `--server-shutdown-timeout`, default `10s`.
  - The default socket path is worked out by `config.DefaultSocket(env)`, which the CLI will also use, so both find the socket the same way.
  - It serves HTTP on that Unix socket, not on a TCP port. It creates the socket's directory with mode `0700` and the socket with mode `0600`. A stale socket file left by a server that's no longer running is removed. A socket some other running server is listening on is an error. `Start` returns once it's listening. `Stop` shuts down gracefully within the timeout and removes the socket.
  - Every config section in this PR follows spec 02: `Defaults`, `RegisterFlags`, `ApplyEnv` and `Validate`.
  - Middleware: request logging (method, path, status and duration, at info) and panic recovery, which logs the panic and renders a 500.
  - The constructor takes the routes to mount, so modules add theirs in later PRs. For now there are none, and every path is a 404 in the standard error shape.

## Not in scope

- Tracing, the worker system and the database.
- Any routes.

## Tests

- `lifecycle.Run` starts in order, stops in reverse and unwinds when a start fails, using fake modules.
- `RenderError` for every app error code, for a wrapped app error and for an unknown error.
- The server's 404 shape, panic recovery and request logging, using `httptest`.
- The server against a real socket in a temp directory: it serves requests, refuses to start over a live socket, replaces a stale one and removes it on stop.
- Body decoding rejects bad JSON and unknown fields.

## Done when

- `task build`, `task test`, `task fmt` and `task lint` pass, and `task fmt` changes nothing.
- `task run` starts `utena-server`, `curl -i --unix-socket <socket path> http://utena/anything` returns the 404 error body, and Ctrl-C stops it with exit 0 and removes the socket.
- CI passes on the PR.
