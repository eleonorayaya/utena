# 05: Command runner

Adds the one shared way to run external commands, such as `git` and `rex`. Read `docs/code-standards.md` first, especially Interfaces, External processes and systems, and Tests.

## Scope

- `internal/command`:
  - `Runner` interface: `Run(ctx context.Context, cmd Cmd) (Result, error)`.
  - `Cmd{Name, Args, Dir, Env, Stdin}`. `Env` adds to the calling program's environment rather than replacing it.
  - `Result{Stdout, Stderr []byte, ExitCode int}`.
  - `Exec`, the real runner, built with `NewExec()`. It never runs through a shell.
  - A command that exits non-zero returns an error that includes the command name and its trimmed stderr, and the result is still returned. `errors.As` finds an `*ExitError` carrying the exit code.
  - A cancelled or timed-out context kills the command and returns the context's error.
- `testing.go`: `FakeRunner`, which:
  - answers commands from rules that match the name and arguments, returning set output, exit codes or errors;
  - records every call;
  - fails the test on a call no rule matches.

## Not in scope

- Any caller. Later PRs use it for `git` and `rex`.
- Retries.

## Tests

- `Exec` against real commands available everywhere, such as `sh -c`: output, a non-zero exit with stderr in the error, `Env`, `Dir`, `Stdin` and a cancelled context.
- `FakeRunner` matching, recording and the failure on an unmatched call.

## Done when

- `task build`, `task test`, `task fmt` and `task lint` pass, and `task fmt` changes nothing.
- CI passes on the PR.
