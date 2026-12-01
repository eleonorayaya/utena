# 02: `utena wait`, `send` and `status`

## What

A `utena` CLI with three commands that add what Rex can't do: wait until an agent stops working, send it text and wait for it to finish, and list a session's agents with their activity.

An agent's **activity** is the `state` of its pane's root Program Status record:
- `working`, `blocked`, `idle`, `done` or `error`;
- `unknown` when the pane has no record;
- `exited` when the pane is gone.

**Stopped working** means anything except `working`.

## Commands

- `utena wait [-s SESSION] [-b PANE] [--for DURATION] [--json]`
  1. Starts `rex events -s <session> --json`.
  2. Then reads the pane's current Program Status.
  3. Returns as soon as the agent has stopped working, and prints its activity. For `blocked`, it also prints the record's `kind` and `msg`.
- `utena send [-s SESSION] [-b PANE] [--wait] [TEXT]`
  - Types the text with `rex send`, then presses Enter with `rex send-key`. With no `TEXT`, it reads stdin.
  - With `--wait`, it starts watching before sending, waits until it has seen `working` from that pane, then waits like `utena wait`.
- `utena status [-s SESSION] [--json]` lists every pane in the session: its ID, its label, its activity and the record's `msg`.

**Shared behaviour:**
- `-s`, `-b`, `-S` and `--timeout` are passed straight to `rex`, so `REX_SERVER` and `REX_BLOCK` work as they do for `rex`. With no `-b`, the pane is `REX_BLOCK`'s, as for `rex send`.
- **Exit status:**

  | Status | Means |
  | --- | --- |
  | 0 | success |
  | 1 | failure |
  | 2 | invalid command line |
  | 3 | session or pane not found, or the pane went away during a wait |
  | 4 | Rex unreachable |
  | 5 | a wait that hit `--for` |
- `--json` prints one JSON object (`status` prints an array), indented in a terminal and on one line when piped.

## Layout

- `cmd/utena/main.go`, which replaces `cmd/utenad`, and updates the Taskfile to match.
- `internal/rex`: the only product code that runs `rex`, through an interface that tests fake. Test setup that needs a throwaway Rex server may run `rex` directly.
- Standard library only.

## Done when

- `task build`, `task test`, `task lint` and `task fmt` are clean, with `fmt` changing nothing, and CI passes.
- **Unit tests with a fake `rex` cover:**
  - a wait on an agent already stopped returns at once;
  - a wait on an agent that's `working` returns on the first change that isn't `working`, and ignores other panes' events;
  - `send --wait` isn't satisfied by the `idle` state from before the send, only by stopping after a `working` it has seen;
  - `--for` gives exit 5;
  - the pane going away gives exit 3;
  - exit codes 3 and 4 from `rex` are passed through;
  - `status` output, in text and `--json`.
- **`task test:rex`** runs these checks against a throwaway Rex server: its own socket, state directory and empty config, under a temporary directory, stopped and cleaned up by the test. It's never part of `task test`. The checks:
  - a pane runs a stand-in agent, a small `sh` script reporting Program Status `idle`, then `working` when a line arrives, then `idle`;
  - `utena send --wait hello` returns `idle` only after the `working` in between;
  - `utena status` shows the pane;
  - `utena wait` on an `idle` pane returns at once.

  Paste the output in the PR.
- **By hand, on this machine:**
  1. Run a real Claude Code agent in a Rex pane.
  2. `utena send --wait 'reply with just the word ok'` returns after Claude answers, with whatever state Claude reports at the end of a turn (`done` in practice).
  3. `utena status` shows that agent.

  Paste the transcript in the PR.

## Doesn't count

- Polling Rex on a timer, in place of following `rex events`.
- Reading the current status before starting the event stream.
- A wait that the state from before the send can satisfy.
- Any state kept by utena, or any package outside the standard library.
