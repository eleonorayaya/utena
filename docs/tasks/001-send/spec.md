# Task 001: `utena-next send --wait`

Built from proposals 001 and 002, as accepted and simplified by their reviews.

## Need

The orchestrator gives a worker agent in a Rex pane a task, and has to learn when it has finished, is blocked, or has failed, without watching its screen. So far that's been a hand-written `rex events` pipeline in every session, which has broken twice. See `docs/proposals/001-drive-agents.md`.

## What to build

1. **Build setup**, from proposal 002:
   - `go.mod`, with module `github.com/eleonorayaya/utena`, no dependencies, and this machine's Go version.
   - A Taskfile with `build`, `test` (with `-race`), `install`, `fmt` and `lint`.
   - golangci-lint pinned with `go tool` in `tools/go.mod`, and a minimal `.golangci.yml`: gofumpt and goimports for `fmt`, default linters for `lint`.
   - `install` installs one binary, `utena-next`, into `$GOBIN`.
   - No CI.
2. **`utena-next send [-s SESSION] [-b PANE] [-S SERVER] [--for DURATION] TEXT`**
   - `-s`, `-b` and `-S` are passed to `rex` unchanged, so labels, `REX_BLOCK` and `REX_SERVER` work as they do for `rex`.
   - Steps:
     1. Start `rex events -s <session> --json` before sending anything.
     2. Note the time, then type `TEXT` with `rex send` and press Enter with `rex send-key`.
     3. Wait for the pane's root Program Status record to reach `state=working` with an `updated_at` later than the send. Then wait for the next root record from that pane whose state isn't `working`.
     4. Print the state. For `blocked`, also print its `kind` and `msg`. For `error`, also print its `msg`.
   - Exit codes. `rex wait` returns a child's exit code, which doesn't exist here, so these are utena's own:

     | Code | Means |
     | --- | --- |
     | 0 | `done` or `idle` |
     | 6 | `blocked` |
     | 7 | `error` |
     | 3 | pane not found, or it closes during the wait |
     | 4 | Rex unreachable |
     | 5 | `--for` ran out |
     | 2 | bad command line, including an invalid value `rex` rejects |
   - Every `rex` call goes through `internal/rex` and passes `--autostart=false`.
   - Standard library only.

## Not in it

- A standalone `wait` command, other output formats, `--json`, retries, state files, or support for agents other than Claude Code.
- A fix for this known gap: `send` to an agent that's already working can return when its earlier task ends.

## Done when

- **Repo checks:** `task build`, `task test`, `task lint` and `task fmt` pass, and `fmt` changes nothing. Paste the output.
- **Unit tests,** with a fake `rex` behind an interface in `internal/rex`, cover:
  - the startup `idle` from before the send doesn't end the wait;
  - `working` and then `done` from the pane gives exit 0 and prints `done`;
  - `working` and then `blocked` gives exit 6, and prints the `kind` and the `msg`;
  - `working` and then `error` gives exit 7;
  - records from other panes, and child records, are ignored;
  - the pane closing gives exit 3;
  - `--for` gives exit 5;
  - Rex's exit codes 2, 3 and 4 are passed through.

  Each test must fail if the behaviour it covers is removed. Say how you checked that.
- **By hand, with a real Claude Code agent** started in a Rex pane with `claude --model sonnet --settings '{"tui":"default"}'`:
  - `utena-next send -b <label> 'reply with just the word ok'` prints `done` and exits 0, only after Claude has answered;
  - a prompt that makes Claude ask for permission (for example, asking it to create a file) gives exit 6 with `permission`. If Claude doesn't report `blocked` that way, stop and say so rather than working around it.

  Paste both transcripts.

## Doesn't count

- Polling on a timer instead of following `rex events`.
- Reading the status before the event stream has started.
- Counting the state from before the send.
- Running `go` directly instead of a `task` target.
