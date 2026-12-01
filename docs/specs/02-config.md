# 02: Config

Adds utena's configuration: one typed struct, loaded once when a program starts and passed down. `utena-server` and `utena` read the same file, each only its own sections. Read `docs/code-standards.md` first, especially Configuration and Tests.

## Scope

- `internal/config`:
  - `Config` is the top-level struct. Each module's config is a section of it, a struct of its own. For now it has one section, `Host`, with `Root`: the directory a host keeps its sessions in. Later PRs add their sections.
  - `Load(args []string, env func(string) (string, bool), readFile func(string) ([]byte, error)) (Config, error)` is the only place config is read. It never touches the process environment, flags or disk except through its arguments.
- Precedence, lowest first: defaults, the config file, environment variables, flags.
- The config file is JSON, decoded with the standard library's `encoding/json` straight into the config struct, rejecting unknown fields. No packages outside the standard library.
  - Default path: `$XDG_CONFIG_HOME/utena-next/config.json`, or `~/.config/utena-next/config.json` when `XDG_CONFIG_HOME` is unset.
  - While the old utena is still installed, `next` uses `utena-next` wherever the old one uses `utena`, so the two never share a file. That name is one constant in `internal/config`, used for every default path, so switching back later is a one-line change.
  - `--config PATH` or `UTENA_CONFIG` names another file.
  - A missing file at the default path is fine. A missing file that was named explicitly is an error.
- Config is plain code, with no reflection and no struct tags other than `json`. Each config struct, the top-level one and every module's, has these methods, and `Load` calls them explicitly, one module after another:
  - `Defaults(env func(string) (string, bool))` fills in its defaults. It takes the environment because some defaults depend on it, such as `HOME`.
  - `RegisterFlags(fs *flag.FlagSet)` binds its own flags.
  - `ApplyEnv(env func(string) (string, bool)) error` reads its own environment variables by name.
  - `Validate() error` checks it.
- `Load` runs: defaults, then the file, then the environment, then the flags, then validation. There's no `LoadInto` or other generic loader.
- Durations use `config.Duration`, a `time.Duration` that reads and writes strings like `30s` in JSON.
- `Host.Root`: file key `host.root`, `UTENA_HOST_ROOT`, `--host-root`. Default `$HOME/utena-next-sessions`. It must be an absolute path.
- Errors name the setting. Errors from reading the environment or flags also name the variable or flag, such as `host.root from UTENA_HOST_ROOT: ...`. Validation errors name only the setting, such as `host.root: must be an absolute path`.
- Unknown keys in the file, values of the wrong type and unknown flags are errors.
- `cmd/utena-server` calls `Load` with the real arguments, environment and file reader. On an error it prints the message to stderr and exits 1. On success it exits 0 for now.

## Not in scope

- Any setting besides `host.root`, the config file path and their defaults.
- Logging, the HTTP server and the database.

## Tests

- Table tests for precedence, covering each layer overriding the one below.
- A missing default file, a missing explicit file, an unknown key, an unknown flag, a bad duration and a failed `Validate`.
- `config.Duration` reading a good and a bad duration from JSON.

## Done when

- `task build`, `task test`, `task fmt` and `task lint` pass, and `task fmt` changes nothing.
- `utena-server --host-root relative` exits 1 with an error naming `host.root`.
- CI passes on the PR.
