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

## workspace new

`workspace new` has no `rex` command to copy: `rex` has no `workspace`. The comparison is with the CLI spec's `utena workspace new NAME [-S HOST]` (`docs/utena-cli-spec.md`). Checked on a throwaway Rex server, `rex 0.1.0-preview.25`.

| # | Difference | Why |
|---|---|---|
| W1 | The binary is `utena-next`, not `utena`. | `docs/requirements.md`: "`next` uses `utena-next` in every default path". |
| W2 | Flags go before NAME: `workspace new [-s SESSION] [-S HOST] NAME`. The CLI spec's `NAME [-S HOST]` order is refused with exit 2. | As D2: not needed yet. |
| W3 | `-s SESSION` is offered, and the call needs a session on the host. With none, or several and no `-s`, it exits 3. | The directory is made by `rex run --wait`, which needs a session to hold its block. No `rex` command makes a directory (`rex block new` is not implemented, the fs block has no mkdir, `rex cp` needs a session and never creates parents). |
| W4 | The workspace is `~/utena/workspaces/NAME/docs` on the host, and the directory is the record. There is no record, host list or config. | Owner choices 2 and 4 in the spec. |
| W5 | The path printed is the home-relative `~/utena/workspaces/NAME/docs`, built from the root and NAME and not read from the host. Quote it, or use it only as a `rex cp` host path: an unquoted `~` in a local shell is the local home. | No `rex` call returns the host's home directory, and the command's stdout isn't returned by `rex run`. `rex cp` accepts `~` as the host's home. |
| W6 | NAME must match `[a-z0-9][a-z0-9-]{0,62}`; otherwise exit 2, `utena-next: NAME ...`, and `rex` isn't called. | `docs/code-standards.md`: host-side code "rejects anything that could escape its root". |
| W7 | Exit codes: 0 created, 1 the workspace exists (script exit 9), 2 bad command line or a `rex` 2, 3 a `rex` 3, 4 any other `rex` failure, including the script's own exit 1 and Rex unreachable. Errors print `utena-next: create: rex's message`, and the exists case `utena-next: create: workspace NAME already exists`. | The mapping in `internal/rex` is unchanged; the service reads `ExitError.Status` first. 9 is not a Rex exit code. Status 9 from a `rex` that isn't running the script is unchecked. |
| W8 | If the final `mkdir` of `docs` fails after NAME was made, NAME exists without `docs`, and every retry exits 1. | Create and check are one `mkdir` of NAME, so there is no race. Cleaning up is left out per `docs/rules.md`: "leave it out for now". |
| W9 | A failed attempt (exit 1 or 9 of the script) leaves an exited block in the host's session. | `Runner.Run` returns no stdout on failure, so the block's ID can't be read to close it. Owner choice 6 in the spec. |
| W10 | Refused with exit 2: `--json`, `-b`, `-C`, `--timeout`, `-v`, `--color`, `--autostart`, `-w`. | As D1: not needed yet. |

## workspace checkout

`workspace checkout` has no `rex` command to copy. The comparison is with the CLI spec's `utena workspace checkout -w WS REPO [--branch B] [--base B]` (`docs/utena-cli-spec.md`). Layout on the host: one bare clone per repo at `~/utena/repos/NAME.git`, shared by every workspace, and the checkout as a worktree at `~/utena/workspaces/WS/NAME` on a new branch cut from `origin/BASE`.

| # | Difference | Why |
|---|---|---|
| C1 | The binary is `utena-next`, and flags go before REPO: `workspace checkout -w WS [-s SESSION] [-S HOST] [--branch B] [--base B] REPO`. | As W1 and W2. |
| C2 | REPO is a git URL (contains `://`, `user@host:path`, or an absolute path), not the name of a known repo. The checkout name is the last segment of the URL's path, without a trailing `/` or one `.git`, and must match `[A-Za-z0-9][A-Za-z0-9._-]{0,62}`, with no `..` and not `docs`. | There is no `repo add` or repo record yet. Two URLs with the same last segment collide (exit 4). The name rules keep the path inside the root (`docs/code-standards.md`). |
| C3 | `-s SESSION` is offered, and the call needs a session on the host, as W3. | As W3. |
| C4 | WS must match the `workspace new` pattern. `--branch` (default WS) and `--base` (default the repo's default branch) must match `[A-Za-z0-9][A-Za-z0-9._/-]{0,127}` with no `..`, `//`, `/.`, trailing `/` or `.`, and no component ending in `.lock`. A bad value exits 2 and `rex` isn't called. | Host-side code rejects anything that could escape its root; the rules mirror git's ref-name rules. |
| C5 | Exit codes: 0 checked out; 1 the checkout already exists in the workspace (script 9) or the branch already exists in the repo (script 14); 2 bad command line or value, or a `rex` 2; 3 a `rex` 3, or the workspace doesn't exist (script 8); 4 clone or fetch failed (11), base missing (12), the repo name is used for another URL (10), `worktree add` failed (13), any other script exit including the script's own 1, or Rex unreachable. Messages are fixed text per script code. | `rex run` returns no output on failure, so git's own message can't be shown. Exit 1 and 3 match `workspace new` and Rex. |
| C6 | The path printed is `~/utena/workspaces/WS/NAME`, built from WS and NAME and not read from the host. Quote it, or use it only as a `rex cp` host path. | As W5. |
| C7 | Refused with exit 2: `--json`, `-b`, `-C`, `--timeout`, `-v`, `--color`, `--autostart`. | As D1: not needed yet. |

Leftover cases:

- A failed clone leaves nothing behind. A failed `worktree add` (exit 13) leaves the bare clone in place.
- Exit 10 compares URL strings exactly. The same source written another way (`./Src`, a symlink, `file://...`, or `https://h/x/r` against `.../r.git`) exits 4 with "already used for another URL". Reuse the string byte for byte.
- The default base is the bare clone's `HEAD` as of its first clone. It does not follow a later change of the remote's default branch.
- The worktree's branch tracks `origin/BASE` under a different name, so a plain `git push` there fails: "The upstream branch of your current branch does not match the name of your current branch".
- A failed attempt leaves an exited block in the host's session, as W9.

## workspace start

`workspace start` has no `rex` command to copy. The comparison is with the CLI spec's `utena workspace start WS` ("open its session and resume its agents", `docs/utena-cli-spec.md`). Checked on a throwaway Rex server, `rex 0.1.0-preview.25`. The session is opened on the host `-S` names, with one shell in `~/utena/workspaces/WS`.

| # | Difference | Why |
|---|---|---|
| T1 | The binary is `utena-next`, and `-S` goes before WS: `workspace start [-S HOST] WS`. | As W1 and W2. |
| T2 | Agents are not resumed; `start` opens the session and nothing else. | There is no record of an agent's conversation ID and launch settings, and no `agent` command, so there is nothing to resume. Deferred until `agent run` records them. |
| T3 | There is no `-s`: the command makes the session. It runs three `rex` calls: `ls --json`, `new WS --json -- sh -c SCRIPT sh WS`, and a `run --wait` check in the new session. | No `rex` call lists, creates or kills a session for utena yet. `rex new` accepts a missing directory (the shell starts in the home directory), so the check is needed. |
| T4 | The session's label is WS, which is what `-s` takes in `workspace checkout`, `send` and `status`. WS is passed as `$1` and as the `new` label, never spliced into a script. The printed line is WS, not read back from the host. | The CLI spec doesn't name the label (Owner decision 2: label WS; undo by changing the label in one place and here). Duplicate labels are allowed by `rex new`, and a duplicate makes `rex kill WS` ambiguous. |
| T5 | If a session labelled WS already exists, exit 1, `utena-next: list: workspace WS is already running`. Nothing is attached or changed. | Owner decision 1: matches `new` and `checkout` (1 for "exists"). The idempotent alternative is left out per `docs/rules.md`: "leave it out for now". |
| T6 | WS must match `[a-z0-9][a-z0-9-]{0,62}`; otherwise exit 2, `utena-next: WS ...`, and `rex` isn't called. | As W6. |
| T7 | Exit codes: 0 started, prints WS; 1 a session labelled WS exists; 2 bad command line or WS, or a `rex` 2; 3 the workspace doesn't exist (check script 8, the new session is killed) or a `rex` 3; 4 any other `rex` failure, including an undecodable `ls` reply, a `new` reply without `session_id`, a failed `kill` and Rex unreachable. Messages are `utena-next: STEP: rex's message`, STEP being `list`, `start` or `check`; the not-found case is `utena-next: check: workspace WS not found`. | The mapping in `internal/rex` is unchanged; the service reads `ExitError.Status` of the check call first. 8 is the script's, not Rex's. That `rex` itself never exits 8 is unchecked. |
| T8 | Refused with exit 2: `-s`, `--json`, `-b`, `-C`, `--timeout`, `-v`, `--color`, `--autostart`, `-w`. | As D1: not needed yet. |

Leftover cases:

- Two `start` calls for the same WS at the same instant can both pass `ls`, and the second leaves a duplicate label. Unchecked; deferred until it happens.
- Agents are not resumed (T2), and plain panes are not re-run (the CLI spec's own open question).
- A session can be left labelled WS when `kill` itself fails (the message says so), or when utena-next is interrupted or its context cancelled between `new` and the check or `kill`. Then `start WS` exits 1 until `rex kill WS` is run by hand, which works while WS is the only session with that label.
- A host with no session at all still can't run `workspace new` or `checkout`; `start` doesn't change that.
