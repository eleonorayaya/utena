# 02: Config

Adds the daemon's configuration: one typed struct, loaded once at start and passed down. Read `docs/code-standards.md` first, especially Configuration and Tests.

## Scope

- `internal/config`:
  - `Config` is the top-level struct. For now it holds `DataDir`, where the daemon keeps its database and files. Later PRs add each module's own config struct to it.
  - `Load(args []string, env func(string) (string, bool), readFile func(string) ([]byte, error)) (Config, error)` is the only place config is read. It never touches the process environment, flags or disk except through its arguments.
- Precedence, lowest first: defaults, the config file, environment variables, flags.
- The config file is JSON, decoded with the standard library's `encoding/json` straight into the config struct, rejecting unknown fields. No packages outside the standard library.
  - Default path: `$XDG_CONFIG_HOME/utena/utenad.json`, or `~/.config/utena/utenad.json` when `XDG_CONFIG_HOME` is unset.
  - `--config PATH` or `UTENA_CONFIG` names another file.
  - A missing file at the default path is fine. A missing file that was named explicitly is an error.
- Each setting declares its file key, environment variable and flag with struct tags, for example `json:"data_dir" env:"UTENA_DATA_DIR" flag:"data-dir"`. Environment variables and flags are applied by a small walk over the struct, including nested module structs, so a later PR adds a setting by adding a field. Settings are `string`, `int`, `bool` or `config.Duration`, a `time.Duration` that reads and writes strings like `30s` in JSON.
- Defaults: `DataDir` is `$XDG_DATA_HOME/utena`, or `~/.local/share/utena` when `XDG_DATA_HOME` is unset.
- Validation: a config struct may have `Validate() error`. The loader calls it on every struct that has it, after all layers are applied. `DataDir` must be an absolute path.
- Errors name the setting and where its value came from, such as `data_dir from UTENA_DATA_DIR: must be an absolute path`.
- Unknown keys in the file, values of the wrong type and unknown flags are errors.
- `cmd/utenad` calls `Load` with the real arguments, environment and file reader. On an error it prints the message to stderr and exits 1. On success it exits 0 for now.

## Not in scope

- Any setting besides `DataDir`, the config file path and their defaults.
- Logging, the HTTP server and the database.

## Tests

- Table tests for precedence, covering each layer overriding the one below.
- A missing default file, a missing explicit file, an unknown key, an unknown flag, a bad duration and a failed `Validate`.
- A nested struct with its own tags and `Validate`, defined in the test, to show a later module config works without changing the loader.

## Done when

- `task build`, `task test`, `task fmt` and `task lint` pass, and `task fmt` changes nothing.
- `utenad --data-dir relative` exits 1 with an error naming `data_dir` and the flag.
- CI passes on the PR.
