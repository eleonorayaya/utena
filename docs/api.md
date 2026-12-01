# API differences from Rex

utena-next's CLI mirrors Rex's where it can. This file lists only the differences, each with why; `send` is compared with `rex send` (and `rex wait` for `--for`), `status` with `rex block ls`.
Checked against `next` at 8b439d4 and `rex 0.1.0-preview.25` (commit b070aae645f5cbfac65d65d031a8b712b2ebca36).

## send

| # | Difference | Why |
|---|---|---|
| D1 | Options offered: `-b`, `-s`, `-S`, `--for`. Refused with exit 2: `--block`, `--session`, `--server`, `-w`, `-C`, `--timeout`, `-v`, `--color`, `--autostart`. | Left out as not needed yet. `docs/rules.md`: "For each part, ask whether utena would still do something useful without it. If so, leave it out for now; it can come back when a real issue calls for it." `--autostart`: `docs/requirements.md`: "which always passes `--autostart=false`". |
| D2 | `-S` goes after `send`, and flags go before TEXT. `rex` takes `-S` before or after its command, and flags after TEXT (`rex send hi -b x` works; `utena-next send -b x hi --for 3s` is exit 2). | As D1: not needed yet, same `docs/rules.md` line. |
| D3 | `-b` is required; `REX_BLOCK` isn't the default pane. | `docs/requirements.md`: "Agents are addressed by pane label." That this is why `-b` is required is the author's reading; no document says so. |
| D4 | Exactly one non-empty TEXT. `rex send` with none reads stdin. | No reason recorded; left out per `docs/rules.md`. |
| D5 | `send` types TEXT, presses Enter, waits for the agent to stop, and prints its state, then `kind:` (blocked only) and `msg:` lines when there are any. `rex send` types and prints nothing. `--for DURATION` bounds the wait and has no default, as `rex wait --for` has none. | `docs/requirements.md`: "give an agent work, and know when it has finished, is blocked or has failed". |
| D6 | Exit codes: 0 `done` or `idle`, 6 `blocked`, 7 `error`, 5 `--for` ran out, 3 pane or session not found or the pane closes or exits during the wait, 4 any other `rex` failure, 2 bad command line. `rex wait` returns 1 for a timeout and for a block that closed. A `rex` 2 or 3 passes through unchanged, so "2" also covers `rex`'s own refusal. | `docs/proposals/001-drive-agents.md`: "`rex wait` returns a child process's exit code. There's no process to take one from here, so these codes are utena's own." So an orchestrator can tell a stopped agent's state from a `rex` failure. |
| D7 | For `rex` failures, errors print as `utena-next: STEP: rex's message`, e.g. `utena-next: resolve pane: Error: block target "nosuch" not found`. Other errors have no STEP: `utena-next: --for 2s ran out`, `utena-next: the pane closed or its program exited`. | The step says which `rex` call failed. The author's reading of the code, not a recorded decision. |
| D8 | `utena-next --help` prints the usage lines and exits 2; `rex --help` exits 0. (`utena-next send --help` and `status --help` exit 0.) | Unintended, not a choice: `run` falls through to the usage for any first argument but `send` and `status`. |

## status

| # | Difference | Why |
|---|---|---|
| S1 | `status` shows each pane's agent state. `rex` has no command for that: by hand it is `rex block ls --json` plus `rex block call -b ID program_status` per pane. | `rex` has no equivalent command (`rex --help` lists no `status`). The by-hand recipe is the author's reading, not a recorded decision. |
| S2 | Output is one line per pane, fields separated by tabs: LABEL, STATE, then the detail if there is one. No `--json`. `rex block ls` prints a table or JSON. STATE is `idle`, `working`, `done`, `blocked` or `error`, or `-` for a pane with no program status (no report yet, or one `rex` ignored). The detail is `kind: msg` when the agent reported both, only the `kind` when it reported no `msg`, and only the `msg` when it reported no `kind`. With neither, the line has two fields. A state utena doesn't know would show as `idle`; that is read from the code, not run (E4). | `--json` is not built, and `rex` has no `status` command, so there is no `--json` shape to copy. |
| S3 | Options offered: `-s`, `-S`. Refused with exit 2: `-A`, `-w`, `-q`, `--short`, `--json`, `-C`, `--timeout`, `-v`, `--color`, `--autostart`. | As D1: not needed yet, same `docs/rules.md` line; `-A` because `status` is about one session. |
| S4 | Only terminal panes are listed. `rex block ls` lists every block. | Unchecked: the code skips other kinds, on the belief that `program_status` on another kind of block fails and would stop `status` for every agent. |
| S5 | Exit 0 whatever the states. Exit 3 also when every pane it called had closed (unchecked). On a `rex` failure it prints `rex`'s stderr alone, with no `utena-next:` prefix. | The author's reading, not a recorded decision: `status` reports other agents' state, not its own outcome. |
| S6 | With `REX_SESSION` set and no `-s`, `status` exits 2 with `rex`'s "rex block ls --json requires one session. Pass -s SESSION". With `REX_BLOCK` set it uses that pane's session, as `rex block ls` does. | `status` always runs `rex block ls --json`, which needs one session. No reason recorded; left out per `docs/rules.md`. |
