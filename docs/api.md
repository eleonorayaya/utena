# API differences from Rex

utena's CLI mirrors Rex's where it can. This file lists only the differences, each with why, for the `workspace` and `agent` commands.
Checked against `next` at 059369b and `rex 0.1.0-preview.25` (commit b070aae645f5cbfac65d65d031a8b712b2ebca36).

## workspace new

`workspace new` has no `rex` command to copy: `rex` has no `workspace`. The comparison is with the CLI spec's `utena workspace new NAME [-S HOST]` (`docs/utena-cli-spec.md`). Checked on a throwaway Rex server, `rex 0.1.0-preview.25`.

| # | Difference | Why |
|---|---|---|
| W2 | Flags can go anywhere: `workspace new [-S HOST] NAME` and `workspace new NAME -S HOST` both work, as in the CLI spec. HOST is a host NAME from the record. | Cobra parses flags anywhere. |
| W3 | There is no `-s`. The call opens a short-lived Rex session labelled `UTENA-STEP-` and 8 random hex digits, runs the script in it by session ID, and closes it afterwards, even on an error, a Ctrl-C or SIGTERM. | The directory is made by `rex run --wait`, which needs a session to hold its block, and a new workspace has none. No `rex` command makes a directory (`rex block new` is not implemented, the fs block has no mkdir, `rex cp` needs a session and never creates parents). An interrupt now stops the script, so the script makes `docs` in one `mkdir -p` and treats a workspace as existing only when `docs` does; a rerun finishes a half-made one. |
| W4 | The workspace is `~/utena/workspaces/NAME/docs` on the host, and the directory is the record of the workspace. The host record (`host add/ls/rm`) and the `client` config exist, but nothing writes workspaces to the record yet. | Owner choices 2 and 4 in the spec. |
| W5 | The path printed is the home-relative `~/utena/workspaces/NAME/docs`, built from the root and NAME and not read from the host. Quote it, or use it only as a `rex cp` host path: an unquoted `~` in a local shell is the local home. | No `rex` call returns the host's home directory, and the command's stdout isn't returned by `rex run`. `rex cp` accepts `~` as the host's home. |
| W6 | NAME must match `[a-z0-9][a-z0-9-]{0,62}`; otherwise exit 2, `utena: NAME ...`, and `rex` isn't called. | `docs/code-standards.md`: host-side code "rejects anything that could escape its root". |
| W7 | Exit codes: 0 created, 1 the workspace exists (script exit 9), 2 bad command line or a `rex` 2, 3 a `rex` 3, 4 any other `rex` failure, including the script's own exit 1 and Rex unreachable. Errors print `utena: create: rex's message`, and the exists case `utena: create: workspace NAME already exists`. | The mapping in `internal/rex` is unchanged; the service reads `ExitError.Status` first. 9 is not a Rex exit code. Status 9 from a `rex` that isn't running the script is unchecked. With `-S NAME`, NAME is a host in the record, looked up before Rex is called: a name the record does not hold, or one that is not a valid NAME, exits 2 and `rex` is not called; `client.server` unset, or the record unreachable, failing or timed out, exits 4. Exit 1 is never used for `-S`. |
| W8 | If the final `mkdir` of `docs` fails after NAME was made, NAME exists without `docs`, and every retry exits 1. | Create and check are one `mkdir` of NAME, so there is no race. Cleaning up is left out per `docs/rules.md`: "leave it out for now". |
| W9 | A failed attempt (exit 1 or 9 of the script) leaves an exited block in the host's session. | `Runner.Run` returns no stdout on failure, so the block's ID can't be read to close it. Owner choice 6 in the spec. |
| W10 | Refused with exit 2: `--json`, `-b`, `-C`, `--timeout`, `-v`, `--color`, `--autostart`, `-w`. | Left out as not needed yet. `docs/rules.md`: "For each part, ask whether utena would still do something useful without it. If so, leave it out for now; it can come back when a real issue calls for it." |

## workspace checkout

`workspace checkout` has no `rex` command to copy. The comparison is with the CLI spec's `utena workspace checkout -w WS REPO [--branch B] [--base B]` (`docs/utena-cli-spec.md`). Layout on the host: one bare clone per repo at `~/utena/repos/NAME.git`, shared by every workspace, and the checkout as a worktree at `~/utena/workspaces/WS/NAME` on a new branch cut from `origin/BASE`.

| # | Difference | Why |
|---|---|---|
| C1 | Flags can go anywhere: `workspace checkout -w WS [-S HOST] [--branch B] [--base B] REPO`. | Flags can go anywhere, as in W2. |
| C2 | REPO is a known repo's name (`[A-Za-z0-9][A-Za-z0-9._-]{0,62}`, so no `:` or `/`) or a git URL (contains `://`, `user@host:path`, or an absolute path). Anything else exits 2: `REPO "X" must be a known repo's name or a git URL`. A name that no repo has exits 3: `checkout: repo X is not known`. The checkout name is the repo's name; for a URL no known repo has, it is the last segment of the URL's path, without a trailing `/` or one `.git`, with the same name rules, as before. | `repo add` makes the names, which also stop two URLs with the same last segment from colliding. A URL stays accepted ("instead of only a git URL"). The name rules keep the path inside the root (`docs/code-standards.md`). |
| C3 | There is no `-s`. The call runs in the session labelled WS if there is one, and in a short-lived session as W3 if there is none. Two sessions labelled WS exit 4 and run nothing. | As W3. `start` labels the workspace's session WS, and never makes two. An interrupted checkout can leave a partial `repos/X.git`, which makes the next run exit 10 or 11 until it is deleted by hand; no cleanup yet (decided for this build). |
| C4 | WS must match the `workspace new` pattern. `--branch` (default WS) and `--base` (default the repo's default branch) must match `[A-Za-z0-9][A-Za-z0-9._/-]{0,127}` with no `..`, `//`, `/.`, trailing `/` or `.`, and no component ending in `.lock`. A bad value exits 2 and `rex` isn't called. | Host-side code rejects anything that could escape its root; the rules mirror git's ref-name rules. |
| C5 | Exit codes: 0 checked out; 1 the checkout already exists in the workspace (script 9) or the branch already exists in the repo (script 14); 2 bad command line or value, or a `rex` 2; 3 a `rex` 3, or the workspace doesn't exist (script 8); 4 clone or fetch failed (11), base missing (12), the repo name is used for another URL (10), `worktree add` failed (13), any other script exit including the script's own 1, or Rex unreachable. Messages are fixed text per script code. | `rex run` returns no output on failure, so git's own message can't be shown. Exit 1 and 3 match `workspace new` and Rex. With `-S NAME`, NAME is a host in the record, looked up before Rex is called: a name the record does not hold, or one that is not a valid NAME, exits 2 and `rex` is not called; `client.server` unset, or the record unreachable, failing or timed out, exits 4. Exit 1 is never used for `-S`. |
| C6 | The path printed is `~/utena/workspaces/WS/NAME`, built from WS and NAME and not read from the host. Quote it, or use it only as a `rex cp` host path. | As W5. |
| C7 | Refused with exit 2: `--json`, `-b`, `-C`, `--timeout`, `-v`, `--color`, `--autostart`. | Left out as not needed yet. `docs/rules.md`: "For each part, ask whether utena would still do something useful without it. If so, leave it out for now; it can come back when a real issue calls for it." |

Record (the service at `client.server`):

- The checkout is recorded **before** the host step, with `PUT /workspaces/WS/checkouts/NAME`, so a crash errs towards `repo rm` refusing. The host step then runs with the recorded URL as `$2` and the recorded name as `$3`. A service failure is exit 4 and no `rex` call is made; no server set is exit 2, also with no `rex` call.
- A URL REPO is compared by exact string with the URL of every known repo (`GET /repos`, first by name when two share a URL). A match is a checkout of that repo, by its name, and is recorded. A URL no known repo has runs as before and writes no row. A URL written differently from the recorded one (`.git`, a trailing `/`, `ssh` against `https`) is unmatched and unrecorded.
- A checkout of a workspace that doesn't exist (a typo in `-w`) leaves a row, which `repo rm` then names, until it is deleted in Postgres by hand. A failed checkout leaves its row until the checkout succeeds or `workspace rm WS` succeeds. Checkouts made before this change, or by a URL that no known repo had at the time, aren't recorded, so `repo rm` can't see them.
- `workspace rm` now needs the server too: with none set it exits 2 before touching the host, and after a successful host step it clears the workspace's rows. If that call fails the exit is 4 and the message says the workspace was removed and the record still lists its checkouts; running `workspace rm` again exits 3 and clears nothing, so those rows are deleted by hand. No row is cleared when the host step fails or the workspace was not found.
- An undecodable config file is exit 2 in the client (`workspace checkout`, `workspace rm`, `repo`) but exit 1 in `config set server`.

Leftover cases:

- A failed clone leaves nothing behind. A failed `worktree add` (exit 13) leaves the bare clone in place.
- Exit 10 compares URL strings exactly. The same source written another way (`./Src`, a symlink, `file://...`, or `https://h/x/r` against `.../r.git`) exits 4 with "already used for another URL". Reuse the string byte for byte.
- The default base is the bare clone's `HEAD` as of its first clone. It does not follow a later change of the remote's default branch.
- The worktree's branch tracks `origin/BASE` under a different name, so a plain `git push` there fails: "The upstream branch of your current branch does not match the name of your current branch".
- A failed attempt leaves an exited block in the host's session, as W9.

## repo

`repo add NAME URL`, `repo ls` and `repo rm NAME` have no `rex` command to copy. The comparison is with the CLI spec's `repo add NAME URL`, `repo ls` and `repo rm NAME` ("refuses while workspaces use it", `docs/utena-cli-spec.md`). They talk to the record service at `client.server`; nothing in them touches a host.

| # | Difference | Why |
|---|---|---|
| R1 | Each command takes no flags except `-h`. | Nothing needs a flag yet. |
| R2 | `add` and `rm` print nothing on success. `ls` prints one line per repo, `NAME<TAB>URL`, sorted by name in byte order (`B` before `a`), no header; with no repos it prints nothing and exits 0. | The smallest output a script can read. |
| R3 | Exit codes: 0 done; 1 `add`: the name already exists, `rm`: refused because workspaces use it; 2 bad command line, bad NAME or URL, or no server set; 3 `rm`: no such repo; 4 the service is unreachable, does not answer within `client.timeout`, or fails in any other way. Messages are `utena: STEP: message`, STEP being `add`, `ls` or `rm`, with the service's message as given. The refused `rm` names the workspaces, sorted: `repo api is used by workspaces: a, b`. | The same numbers `workspace` commands use: conflict 1, invalid 2, not found 3, anything else 4. The numbers are local to `cmd/utena/repo.go`. |
| R4 | NAME must match `[A-Za-z0-9][A-Za-z0-9._-]{0,62}`, with no `..` and not `docs`. URL must contain `://`, or be `user@host:path` or an absolute path, with no leading `-` and no whitespace or control characters. The URL is not contacted. Two names may have one URL. | NAME becomes `~/utena/repos/NAME.git` and `~/utena/workspaces/WS/NAME` on the host (`docs/code-standards.md`: host-side code "rejects anything that could escape its root"). |
| R5 | The validation is the service's, so `repo add ../x /r` with the service down is exit 4, where `workspace checkout` validates REPO first and exits 2. | Validation lives in the service (`docs/code-standards.md`: "Validation lives in the service"); the command does not repeat it. |
| R6 | With no server set, or with a config file that can't be decoded, every `repo` command exits 2 with `utena: client.server is not set; run utena config set server URL` (or the config error) and makes no request. `config set server` exits 1 for the same undecodable file. | `main` reads the config once for these commands and `workspace`; a bad file or an invalid `client` setting means no server. `config set server` is the command that rewrites the file, so it keeps its own exit code. |
| R7 | There is no `repo edit`, `--json`, URL check, case-insensitive name matching or completion. | Left out as not needed yet. `docs/rules.md`: "For each part, ask whether utena would still do something useful without it. If so, leave it out for now; it can come back when a real issue calls for it." On a case-insensitive disk `Foo` and `foo` share a directory; that is unchecked. |

## workspace start

`workspace start` has no `rex` command to copy. The comparison is with the CLI spec's `utena workspace start WS` ("open its session and resume its agents", `docs/utena-cli-spec.md`). Checked on a throwaway Rex server, `rex 0.1.0-preview.25`. The session is opened on the host `-S` names, with one shell in `~/utena/workspaces/WS`.

| # | Difference | Why |
|---|---|---|
| T1 | `-S` can go anywhere: `workspace start [-S HOST] WS`. | Flags can go anywhere, as in W2. |
| T3 | There is no `-s`: the command makes the session. It runs three `rex` calls: `ls --json`, `new WS --json -- sh -c SCRIPT sh WS`, and a `run --wait` check in the new session. | No `rex` call lists, creates or kills a session for utena yet. `rex new` accepts a missing directory (the shell starts in the home directory), so the check is needed. |
| T4 | The session's label is WS, which is what `-s` takes in `workspace checkout`. WS is passed as `$1` and as the `new` label, never spliced into a script. The printed line is WS, not read back from the host. | The CLI spec doesn't name the label (Owner decision 2: label WS; undo by changing the label in one place and here). Duplicate labels are allowed by `rex new`, and a duplicate makes `rex kill WS` ambiguous. |
| T5 | If a session labelled WS already exists, exit 1, `utena: list: workspace WS is already running`. Nothing is attached or changed. | Owner decision 1: matches `new` and `checkout` (1 for "exists"). The idempotent alternative is left out per `docs/rules.md`: "leave it out for now". |
| T6 | WS must match `[a-z0-9][a-z0-9-]{0,62}`; otherwise exit 2, `utena: WS ...`, and `rex` isn't called. | As W6. |
| T7 | Exit codes: 0 started, prints WS; 1 a session labelled WS exists; 2 bad command line or WS, or a `rex` 2; 3 the workspace doesn't exist (check script 8, the new session is killed) or a `rex` 3; 4 any other `rex` failure, including an undecodable `ls` reply, a `new` reply without `session_id`, a failed `kill` and Rex unreachable. Messages are `utena: STEP: rex's message`, STEP being `list`, `start` or `check`; the not-found case is `utena: check: workspace WS not found`. | The mapping in `internal/rex` is unchanged; the service reads `ExitError.Status` of the check call first. 8 is the script's, not Rex's. That `rex` itself never exits 8 is unchecked. With `-S NAME`, NAME is a host in the record, looked up before Rex is called: a name the record does not hold, or one that is not a valid NAME, exits 2 and `rex` is not called; `client.server` unset, or the record unreachable, failing or timed out, exits 4. Exit 1 is never used for `-S`. |
| T8 | Refused with exit 2: `-s`, `--json`, `-b`, `-C`, `--timeout`, `-v`, `--color`, `--autostart`, `-w`. | Left out as not needed yet. `docs/rules.md`: "For each part, ask whether utena would still do something useful without it. If so, leave it out for now; it can come back when a real issue calls for it." |

Leftover cases:

- Two `start` calls for the same WS at the same instant can both pass `ls`, and the second leaves a duplicate label. Unchecked; deferred until it happens.
- Agents are resumed from the record (U8), and plain panes are not re-run (the CLI spec's own open question).
- A session can be left labelled WS when `kill` itself fails (the message says so), or when utena is interrupted or its context cancelled between `new` and the check or `kill`. Then `start WS` exits 1 until `rex kill WS` is run by hand, which works while WS is the only session with that label.
- A host with no session at all still can't run `workspace new` or `checkout`; `start` doesn't change that.

## workspace cp

`workspace cp` has no single `rex` command to copy: `rex cp` copies between this machine and one server, never between two servers. The comparison is with the CLI spec's `utena workspace cp [--src-server S] [--dst-server S] SRC DST` and with `rex cp -r`. It runs two `rex cp -r` calls with a staging directory on this machine between them: `rex [-S SRC_SERVER] cp -r -- :utena/workspaces/SRCWS/docs/PATH STAGE/`, then `rex [-S DST_SERVER] cp -r -- STAGE/ENTRY... :utena/workspaces/DSTWS/docs/PATH`. STAGE is removed afterwards, whatever happened.

| # | Difference | Why |
|---|---|---|
| P2 | Two flags, `--src-server` and `--dst-server`, each a host NAME from the record (see `host`) whose stored endpoint is passed to `rex -S` for its side, instead of one `-S`. Omitted means rex's default server. There is no `-s`. | A copy has two hosts. Each side's server needs a session, as W3; with none it exits 3. `-s` per side is deferred until that blocks real use. |
| P3 | Operands are `WS[:PATH]`, split at the first colon, and both are workspaces. PATH is under `~/utena/workspaces/WS/docs`; empty or absent means the docs directory's contents. A local path is not an operand. | `rex cp` takes `:path` for the server and a plain path for this machine. utena names a workspace's docs, not a host path. |
| P4 | Nothing is printed on success. | Like `cp` and `rex cp`. `new` prints a path because the path is its result. |
| P5 | WS must match the `workspace new` pattern. PATH must be relative: no leading `/`, `~` or `-`, no NUL or newline, no empty, `.` or `..` segment (one trailing `/` is allowed). A glob character (`*`, `?`, `[`) is refused in DST's PATH and allowed in SRC's, where it is rex's own. Any of these exits 2 and no `rex` call or file is made. | Host-side code "rejects anything that could escape its root" (`docs/code-standards.md`). A glob in the destination is unchecked on rex. |
| P6 | Copy semantics are `cp -r`'s as `rex cp` implements them: DST an existing directory takes the sources inside it, otherwise one source takes DST's name; directories merge, a file replaces a file, a file against a directory fails with nothing changed; DST's parent must exist and utena creates nothing. An empty docs directory as SRC is rex's "matches nothing". | The behaviour is rex's, so it is not re-implemented. |
| P7 | Exit codes: 0 copied; 2 bad command line or operand, or a `rex` 2; 3 a `rex` 3, for instance no session on a side's server; 4 any other failure, including a `rex` 1 (missing source, missing destination parent, two matches with one name) and Rex unreachable. Exit 1 is never used: copying overwrites and merges. Messages are `utena: copy from SRC: rex's message` (nothing was sent) and `utena: copy to DST: rex's message`, with the operand as typed. | Rex's own exit 1 would read as "exists" in utena's codes, so it maps to 4. For `--src-server NAME` and `--dst-server NAME`, the same two cases as `-S`: an unknown or invalid NAME exits 2, an unset `client.server` or a failing record exits 4, and `rex` is not called. |
| P8 | A symlink in docs is followed when named as a source, so `WS:link` can read a file outside docs. | utena can't see links on the host without another call; docs are the user's own. Accepted. |
| P9 | Only `--src-server` and `--dst-server` are offered. `--json`, `-b`, `-C`, `--timeout`, `-v`, `--color`, `--autostart`, `-s`, `-S` and `--progress` exit 2. Each `rex` call uses rex's default `--timeout 10s` per request. | As W10. A slow link may cut a large copy off; unchecked, deferred until it happens. |

## workspace ls

`workspace ls` has no `rex` command to copy. It stands in for the CLI spec's cross-host `utena workspace ls` until there is a record service and a host list: it shows one host, the default Rex server or the one `-S` names. Checked on a throwaway Rex server, `rex 0.1.0-preview.25`.

| # | Difference | Why |
|---|---|---|
| S1 | `workspace ls [-S HOST]`. No arguments. There is no `-s`. | The command makes its own throwaway session, so there is none to target. |
| S2 | One host, not every host, and no HOST column. | `workspace ls` across every host in the record is the CLI spec's later piece; `host add/ls` exists now, and `-S NAME` picks one of its hosts. |
| S3 | It runs six `rex` calls: `ls --json`, `new UTENA-LS --json`, `run -s SID --focus=false --keep-open --shell=none --json -- sh -c SCRIPT sh`, `wait -s SID BLOCK`, `capture -s SID -b BLOCK --trim --unwrap` and `kill SID`. | The CLI spec's "one record query and one Rex session list per host" does not hold: `rex run --wait` can't return a script's output, and `rex run` needs a session. The throwaway session never adds a window to a session the user is working in, and works on a host with no sessions. |
| S4 | Output has no header: one line per workspace, `NAME<TAB>running` or `NAME<TAB>stopped`, sorted by name in byte order. No workspaces: no output, exit 0. | Easy to read and to split. |
| S5 | A workspace is a directory `~/utena/workspaces/NAME` that contains a `docs` directory, with NAME matching `[a-z0-9][a-z0-9-]{0,62}`. It need not have been made by `workspace new`. | Same test as `start`. |
| S6 | `running` means only that a Rex session on the host has the label NAME. It says nothing about what is in the session. A session whose label matches no workspace is not shown. | The same test `start` uses for "already running". |
| S7 | Exit codes: 0 listed (including none) or help; 2 bad command line or a `rex` 2 from `list`, `new`, `run`, `capture` or `kill`; 3 a `rex` 3 from those steps; 4 Rex unreachable, an unreadable `rex` reply or listing, any failure of `wait` whatever its status (it carries the script's status, not Rex's), or any other failure. Messages are `utena: STEP: message`, STEP being `list`, `new`, `run`, `wait`, `capture` or `kill`. With `-S NAME`, NAME is a host in the record, looked up before Rex is called: a name the record does not hold, or one that is not a valid NAME, exits 2 and `rex` is not called; `client.server` unset, or the record unreachable, failing or timed out, exits 4. Exit 1 is never used for `-S`. | As T7. |
| S8 | Refused with exit 2: `-s`, `-w`, `--json` and every other flag except `-S` and `-h`/`--help`. | Left out as not needed yet. `docs/rules.md`: "For each part, ask whether utena would still do something useful without it. If so, leave it out for now; it can come back when a real issue calls for it." |

Leftover cases:

- A listing whose `utena-ls-begin` and `utena-ls-end` markers are missing, repeated or out of order is an error (exit 4), never an empty list.
- `kill` runs after every failure from `run` on, with its own fresh 10 s context. If it fails after the listing was read, the list is printed, `utena: kill: session SID was left: ...` goes to stderr and the exit is 0. If the listing wasn't read, the failure is added to the error message. An unreadable `new` reply does no `kill` (the only handle is the label `UTENA-LS`, shared by other runs); the error says a session labelled `UTENA-LS` may be left.
- A hung script blocks `wait` forever; no command sets a timeout.
- Two `ls` runs at once each use their own session. Unchecked.
- Names containing characters outside `[a-z0-9-]` are dropped by the script, so a directory name with a newline can't forge extra lines.

## agent run

`agent run` has no `rex` command to copy. The comparison is with the CLI spec's `utena agent run -w WS NAME [PROMPT]` ("start an agent and record it", `docs/utena-cli-spec.md`). It starts one coding agent in a new pane (a new window) of the running workspace WS: `utena agent run -w WS [-S HOST] [--kind claude|crush] NAME [PROMPT]`.

| # | Difference | Why |
|---|---|---|
| A1 | The binary is `utena`. `--kind claude|crush` (default `claude`) is added; any other value exits 2 and `rex` isn't called. | The CLI spec has no kinds. Claude Code and Crush are both wanted from the start. |
| A2 | The agent is recorded on the host, one file per agent, `~/utena/workspaces/WS/.utena/agents/NAME`, with `kind=claude` or `kind=crush` and `id=UUID` (empty for Crush). The record is written after the checks and the trust step and before the pane starts, and deleted again if the pane fails to start. A record for NAME with no pane exits 1 (`records: NAME already exists`). Claude is started with `--session-id UUID`, a version 4 UUID made by utena; Crush gets its own data dir, `.utena/crush/NAME`, and always runs `--continue`. | `workspace start` resumes from the record (U1 to U9). Claude's ID is chosen up front; a shared Crush database makes `--continue` ambiguous. The record is a host file because the record service has no agent route yet. |
| A3 | NAME and WS must match `[a-z0-9][a-z0-9-]{0,62}`; otherwise exit 2 and `rex` isn't called. `--` is needed before a PROMPT only when it starts with `-`. An empty PROMPT counts as absent. | As W6. |
| A4 | Steps: `list` (no session labelled WS: exit 3), `panes` (a pane labelled NAME exists: exit 1), `records` (a record for NAME exists: exit 1), for Claude `trust`, the record is written, then `events` is subscribed before `rex run -s WS --label NAME --focus=false --json` starts the pane, so no event is missed. WS, NAME, Claude's PROMPT and its ID reach the launch script as `$1` to `$3` (Crush: WS and NAME as `$1` and `$2`), never in the script text. | Same pattern as T3/T4. |
| A5 | Claude: before the pane exists, one `rex run --wait` runs a short shell script and a Perl program (`internal/workspace/trust.sh`, `trust.pl`) on the host, with the program as its only argument. They add `"hasTrustDialogAccepted": true` for the resolved `~/utena` (`pwd -P`; one parent record, not one per workspace) to the host's `~/.claude.json`. No keys are ever sent to Claude. An existing true record is left alone (no write, bytes and mtime unchanged); a false record, or one without the field, gets the field; otherwise a record is inserted at the start of `projects`. Every other byte of the file is kept (a text insertion). The result is parsed and compared before it is written to a temp file and renamed over the original; if Claude changed the file in between, it retries up to five times. | Claude Code has no flag, variable or setting that trusts a folder; answering the dialog with keys lost keys in practice. The record is the documented way. Owner decision: one parent record means the file is written once and then left alone. Cost: every plain folder under `~/utena`, including ones utena did not make, is trusted; a workspace folder that is itself a git repository, or a checkout below it, still shows its own dialog (exit 4, deferred). `workspace start` runs the same step once before it resumes the first Claude agent. |
| A6 | The trust step's exits: 0 done or nothing to do; 8 `~/utena` is missing (exit 4, `trust: ~/utena not found on the host`); 20 `~/.claude.json` missing (not created: `trust: ~/.claude.json not found on the host; run claude there once`); 21 unreadable or unexpected shape, file untouched; 22 write failed, file untouched; 23 the file changed under it five times; 24 no `perl` with `JSON::PP`. All of them are exit 4. Nothing is started after a failure. | No `jq` or `python3` is assumed on the host. |
| A7 | Departure from `docs/code-standards.md` (Rex): the Perl program is logic running on the host, not Go. | The file is on the host and no `jq` is assumed; a Go step would need a copy of the file over `rex cp` and back. |
| A8 | Claude: the pane's first root Program Status decides. `blocked/permission` with `msg` exactly `trust this folder` means the record did not take: exit 4, `trust: the dialog is still showing`, nothing sent. Any other first record, including `blocked/auth`, is success. No record before the limit: exit 4. | `blocked/auth` is what a Claude that is not logged in reports; `agent run` then exits 0 with the agent at a login prompt. Deciding otherwise is an owner call, not made here. |
| A9 | Crush: the first root record must be `idle`, then the pane is captured once. The screen must hold `ctrl+p commands` and none of `Would you like to initialize`, `Permission Required`, `choose a provider and model`. A PROMPT is then typed with `rex send` and submitted with `send-key enter`; the command does not wait for the turn to end. The launch script creates `.crush/init` first, so the init dialog (shown only when the folder has a `.crush.json`) never appears. The model picker (no default model in Crush's user config) is not handled: exit 4. | `crush PROMPT` is an error, and Crush's status is `idle` during its dialogs, so only the screen tells them apart. |
| A10 | The wait of A8 and A9 is event-driven under a context deadline, default 30 s, given to the service as a constructor argument from `main`. No polling, no sleeps. | `docs/code-standards.md` wants module timeouts in config; `utena` has none yet. |
| A11 | Exit codes: 0 started, prints NAME; 1 the pane exists; 2 bad command line, name or kind, or a `rex` 2 before the pane started; 3 the workspace isn't running or its folder is missing, or a `rex` 3 before the pane started; 4 any other `rex` failure, an unreadable reply, or a failure of the trust or ready step. Messages are `utena: STEP: ...`, STEP being `list`, `panes`, `trust`, `start` or `ready`. | As T7. |
| A12 | After the pane has started, every failure exits 4, even a `rex` 2 or 3, and names NAME and the block ID. The pane is left running, so a retry exits 1. A failure of the trust step is before the pane, so nothing is left except the exited script block, as W9. | As W9. |
| A13 | Refused with exit 2: `-s`, `--json`, `-b`, `-C`, `--timeout`, `-v`, `--color`, `--autostart`. | As T8. |

Leftover cases:

- Two `agent run` calls for the same NAME at the same instant can both pass `panes` and leave two panes with that label. Unchecked; deferred until it happens.
- The trust write cannot close a change by Claude in the instant between its last check and the rename, nor a running Claude that later writes an older copy of the file without the record; the second shows as the dialog and exit 4.
- Claude: a workspace folder inside a git repository on the host (trust is then keyed on the repository root), a folder with its own `.claude/settings` or hooks, a remote host over `-S`, a host without perl, other versions.
- Crush: unchecked are a real or self-hosted model, a cold start, a PROMPT starting with `/`, a multi-line or very long PROMPT, two Crush agents in one folder, and a remote host over `-S`.

## agent send and agent wait

Neither has a `rex` command to copy. The comparison is with the CLI spec's `utena agent send -w WS NAME PROMPT` ("give the agent work; returns when its turn ends or it's stuck") and `utena agent wait -w WS NAME` ("wait for its current turn to end"). Both follow the agent pane's root Program Status through `rex events`: `utena agent send -w WS [-S HOST] NAME PROMPT` and `utena agent wait -w WS [-S HOST] NAME`. Nothing in them depends on the agent's kind.

| # | Difference | Why |
|---|---|---|
| S1 | `send` refuses an agent whose root record is `working` or `blocked`: exit 1, nothing typed, message `send: NAME is working` or `send: NAME is blocked: KIND MSG`. | Typing into a working agent would end on its earlier turn, and typing into a dialog nobody has read breaks `docs/rules.md` ("Never send Enter into a dialog you haven't read"). |
| S2 | `wait` returns at once when no turn is running (root `idle`, `done`, `error` or `blocked`), printing that record. It follows events only from `working`, so it can't wait for a turn that hasn't begun. `agent run NAME PROMPT` then `agent wait` can return `idle` early (the order seen was `idle`, then `working` ~35 ms later). To start work and learn its end, use `agent run NAME` then `agent send`. | The CLI spec's wording implies waiting for the turn. The pane shows no turn until `working`, and `wait` keeps no memory of an earlier call. |
| S3 | Steps: `list` (no session labelled WS: exit 3), `panes` (no pane NAME: exit 3; more than one: exit 8), `events` is subscribed and read until live, what came before is discarded, then the pane's root record is read (none: exit 8, `NAME reports no status; send/wait can't tell when its turn ends`). `send` then types the PROMPT with `rex send` and `send-key enter`, waits for a root `working`, then for the next root record that isn't `working`. Records of other panes and child records are ignored. | The old `send`'s rule, plus a status read before typing. |
| S4 | Output: one line, the state; for `blocked` also `kind: KIND` and `msg: MSG` (when set); for `error` `msg: MSG` when set. | As the old `send`. |
| S5 | Exit codes: 0 turn ended `done` or `idle`; 1 `send` only, agent `working` or `blocked`, nothing typed; 2 bad command line, name, empty PROMPT, refused flag or unknown `-S` host (`rex` not called); 3 workspace not running, no pane NAME, or the pane closed or its program exited during the wait; 4 any other `rex` failure, an unreadable reply, the event stream ending, or the record failing for `-S` (a `rex` 2 or 3 passes through); 6 `blocked`; 7 `error`; 8 the agent can't be followed (no status, or a label held by two panes), nothing typed. Messages are `utena: STEP: ...`. | 1 and 8 are separate so a caller can wait-then-send without parsing messages. 5 is kept free for `--for`. |
| S6 | If `send-key enter` fails after the text was typed: exit 4, `send: the text is typed but not submitted`. The pane is left as it is. | As the old `send`. |
| S7 | Waiting has no time limit and no polling: it runs until the turn ends, the pane closes, or the command is cancelled. Departure from `docs/code-standards.md` ("Every call to an outside system has a timeout from config"): a turn is unbounded by nature and a limit would cut off a long, healthy turn. Cases that hang until cancelled: a turn that never reports `working` (a slash command), and an agent that never reports `blocked` when stuck. Each `rex` call that isn't the event stream keeps `rex`'s own default timeout. | `--for DURATION` with its limit in config and exit 5 is the planned fix; not built, because the CLI spec doesn't list it. |
| S8 | After a `blocked` return the caller answers (`pane send`), checks the pane (`pane capture`), then calls `wait`. `wait` may read the old `blocked` and return 6 again. | `wait` is a separate process and has no earlier record to compare with. |
| S9 | `-S NAME`, the refused flags and the name pattern are as `agent run` (A13, R1, A3). An agent that reports no Program Status (opencode) is refused. | |

Unchecked:

- By-hand runs on real Claude Code and Crush agents have not been done in this change.
- Crush `done` at turn end and `blocked` on a permission prompt are from `agent run`'s spec (stub model), not seen here.
- `send` to a Crush showing a dialog behind `idle` (the model picker): the text would be swallowed.
- A multi-line PROMPT, two `send` calls to one agent at once, a remote host over `-S`, other Claude versions.

## pane

`pane run`, `send`, `capture`, `ls` and `rm` run any program in a running workspace, with Rex doing the work: `utena pane run -w WS [-S HOST] --label L [-- COMMAND...]`, `pane send -w WS [-S HOST] -b L [--] TEXT`, `pane capture -w WS [-S HOST] -b L`, `pane ls -w WS [-S HOST]` and `pane rm -w WS [-S HOST] -b L`. Agent panes are ordinary labelled blocks, so all of them work on an agent's pane too.

| # | Difference | Why |
|---|---|---|
| P1 | `-w WS` is the workspace, where Rex's `-w` is a window. It is Rex's session labelled WS. | The workspace is a session. |
| P2 | `-S HOST` is a host name from the record, as in every command. `-s`, `--json`, `-C` and every other Rex flag are cobra's usage error, exit 2. | As A13 and H5. |
| P3 | `rm` is Rex's `block close`, which takes its block as an argument; here it is `-b L` like the other commands. It prints nothing. | One way to name a pane. |
| P4 | `capture` always runs with `--trim --unwrap`. | Fixed until a caller needs the other forms. |
| P5 | `run` requires `--label`, starts in the workspace folder (`~/utena/workspaces/WS`), and with no COMMAND the pane is the host's shell (`$SHELL`, else `sh`), where Rex refuses a missing command. WS and COMMAND reach the pane's script as separate arguments, never in its text. It prints L, does not wait, and does not know whether COMMAND later fails. | The CLI spec makes COMMAND optional. Reversible owner choice. |
| P6 | `ls` prints `LABEL<TAB>STATE` for terminal blocks only (the block ID when a pane has no label), STATE being the root Program Status state or `-`. It is not `rex block ls`'s output. A block that vanishes during the listing is skipped. Any other status failure is exit 4, `status: BLOCK: ...`. | Rex's listing has no state. |
| P7 | `-b` takes a label or a block ID (`block:...`). L must match `[a-z0-9][a-z0-9-]{0,62}`; otherwise exit 2. | As A3. |
| P8 | `send` sends TEXT as given, exactly one, not empty. End it with a newline to submit it to a shell. | Checked in a `cat` pane and a shell. |
| P9 | Exit codes: 0 done; 1 `run` only, the label is taken; 2 bad command line, WS, L or TEXT, or a Rex 2; 3 the workspace is not running (`run`), or a label that is not found or ambiguous (Rex's exit 3); 4 anything else. Messages are `utena: STEP: ...`, STEP being `list`, `panes`, `start`, `send`, `capture`, `status` or `close`. For `send`, `capture`, `ls` and `rm` there is no `list` step, so a missing workspace is Rex's own message. | As T7. |
| P10 | `-b` completion from live panes is not built; `-S` and `-w` complete. There is no `--keep-open`. | Until a caller needs them. |

Leftover cases:

- A pane whose command exits 0 vanishes at once; one that fails stays.
- A `claude` started by `pane run` gets no trust handling and shows its dialog in a fresh folder; `agent run` is the supported way to start one.
- If the workspace's session goes during `ls`, `ls` may print a short list and exit 0; the next call exits 3.
- Two `pane run` calls for one L at the same instant can both pass the check and leave two blocks with that label, after which every lookup of L is ambiguous (exit 3). Unchecked; deferred until it happens.
- Whether a newline submits TEXT to a TUI is unchecked.

## agent ls, agent stop, agent rm, workspace stop and the resume in workspace start

None has a `rex` command to copy. The comparison is with the CLI spec's `agent ls -w WS`, `agent stop -w WS NAME`, `agent rm -w WS NAME`, `workspace stop WS` and `workspace start` ("open its session and resume its agents", `docs/utena-cli-spec.md`). Built to `agent-lifecycle.spec.md`, Revision 4. Checked with `rex 0.1.0-preview.25`; see the PR for what was run.

| # | Difference | Why |
|---|---|---|
| U1 | `-S HOST` goes on each command as in R1 (`agent ls|stop|rm -w WS [-S HOST] [NAME]`, `workspace stop [-S HOST] WS`). There is no `-s`. Refused with exit 2: `-s`, `--json`, `-b`, `-C`, `--timeout`, `-v`, `--color`, `--autostart`, and `-w` for `workspace stop`. WS and NAME must match the `workspace new` pattern, else exit 2 and `rex` isn't called. | As W6, T8 and A13. |
| U2 | The three agent commands need a running workspace: no session labelled WS exits 3 (`list: workspace WS is not running`), two exit 4 (`list: more than one session is labelled WS`) and nothing else runs. A stopped workspace's agents are not listed or removed. | As A11 and C3. |
| U3 | They read the records first: a `rex run --wait` in the workspace's session checks `docs` (exit 8 is exit 3, `records: workspace WS not found`) and makes `.utena/agents`; then `rex cp -r -- :utena/workspaces/WS/.utena/agents STAGE/`, with STAGE removed afterwards. A record with another kind than `claude` or `crush`, a Claude record without an ID, or an unreadable line exits 4 (`records: NAME: ...`). Each read opens a short-lived window in the user's own session. | The record is a host file (A2); `rex cp` is how a file is read from a host. S3 avoided the window for `workspace ls`; there is no way to avoid it here. Which session `rex cp` uses without `-s` is unchecked beyond the by-hand run. |
| U4 | `agent ls` prints one line per record, sorted by NAME in byte order, no header: `NAME<TAB>KIND<TAB>STATE`. STATE is `stopped` when no pane is labelled NAME, else the state of that pane's root Program Status record, or `unknown` if it has none. Panes with no record are not listed. No agents: no output, exit 0. | The CLI spec lists the agents of a workspace and what each is doing. |
| U5 | `agent stop` closes the pane with `rex block close -s SESSION BLOCK_ID` and prints NAME; the record stays. No record or no pane exits 3 (`records: NAME is not an agent of WS`, `panes: NAME is not running`). A failing close exits 4 (`close: ...`). The pane is not asked to quit first. | The record is what resumes the agent. `block close` ended Claude and Crush processes in the runs checked; a graceful quit is deferred. |
| U6 | `agent rm` closes the pane if there is one, then deletes the record and Crush's data dir, and prints NAME. A failing close exits 4 and the record stays; a failing delete exits 4 (`delete: ...`) with the pane closed and the record kept, so `rm` can be repeated. It does not delete Claude's own history under `~/.claude/projects`. | Forgetting an agent is the only way to free its NAME. |
| U7 | `workspace stop` lists sessions (none labelled WS: exit 3; two or more: exit 4, nothing killed), then `rex kill SESSION_ID`, and prints WS. A failing kill exits 4 and says the session was left. It does not read the records or panes. | The agents end with the session; their records and everything else stay. |
| U8 | `workspace start` resumes the agents after its check: for each record, in NAME order, it starts a pane labelled NAME in the new session with the kind's resume script, and runs the kind's ready step, one agent after the other. Claude: `--resume ID`, else `--session-id ID` (an agent never messaged has no conversation), with no `exec`; Crush: its launch script. A failure is printed as `utena: resume NAME: ...`, the others are still tried, the session is left running and the exit is 4. If the records can't be read nothing is resumed, the session is left running, and the exit is 3 or 4. | The CLI spec's wording. Replaces T2. |
| U9 | After a failed resume the session is up, so a rerun of `workspace start` exits 1 and `agent run NAME` exits 1 (the record exists). The ways forward are `workspace stop` then `start`, or `agent rm` (which loses the conversation). `agent run NAME` on a stopped agent also exits 1; a single-agent restart is not built. | Deferred until a caller needs it. |

Leftover cases:

- Unchecked: Claude stopped mid-turn; a very long conversation resumed by Claude; remote hosts; a real or self-hosted Crush model; two commands at the same instant.
- The record is not in the record service's `agents` table: no agent route or workspace row exists yet. The file maps one to one (`kind`, `id` to `conversation_id`).

## workspace rm

`workspace rm` has no `rex` command to copy. Its other differences are not listed here. Only the `-S` rule is, since it is the same as in every workspace command.

| # | Difference | Why |
|---|---|---|
| R1 | `-S NAME` is a host in the record, looked up before Rex is called, and the host's endpoint goes to `rex -S`. A NAME the record does not hold, or that is not a valid host NAME, exits 2 and `rex` is not called; `client.server` unset, or the record unreachable, failing or timed out, exits 4. Exit 1 is never used for `-S`, which keeps its meaning. | A mistyped name given to `rex -S` is probed as a web address and times out. See `host add`. |

## host

`host add`, `host ls` and `host rm` mirror no `rex` command: `rex hosts` is Rex's own host list, which utena does not use. They keep the hosts in the record (the `hosts` table) through the record service, and need `client.server` set (`config set server URL`). Checked on `rex 0.1.0-preview.25`; nothing was checked over a real ssh:// host.

| # | Command | Notes |
|---|---|---|
| H1 | `host add NAME ENDPOINT [--yes]` | NAME matches `[a-z0-9][a-z0-9-]{0,62}`. ENDPOINT is an absolute `ssh`, `unix`, `http` or `https` URL with a host or a path, no whitespace or control characters and no password. Both are checked before anything else, with the same functions the service uses; a bad one exits 2 and Rex is not called. If NAME exists the command exits 1 before Rex is called. For `ssh://` it runs `rex --autostart=false server install --label NAME [--yes] ENDPOINT` with the terminal connected, so Rex asks before each change; `--yes` is passed only when given. If the install fails nothing is recorded (exit 4). Other forms are recorded without installing, because `rex server install` only installs over ssh from here. Prints nothing on success. |
| H2 | `host ls` | One line per host, no header: `NAME<TAB>ENDPOINT<TAB>STATUS`, sorted by name in byte order. STATUS is `reachable` when `rex --autostart=false -S ENDPOINT --timeout T server status --json` exits 0 and `not reachable` otherwise. It does not tell "down" from "not reachable". Hosts are probed in parallel, each cut off at `client.probe_timeout`. No hosts: no output. |
| H3 | `host rm NAME` | Removes the record only. It does not uninstall Rex, and does not touch Rex's own host list, so a later `host add NAME ssh://...` can meet the label still in that list (unchecked). Prints nothing on success. |
| H4 | Exit codes | 0 done; 1 the record refuses (name exists, no such host, host has workspaces); 2 bad command line, NAME or ENDPOINT, or a bad `client` setting; 4 any other failure: `client.server` unset, the record unreachable, failing or timed out, or the install failing. |
| H5 | `workspace ... -S NAME` | See each workspace command. With no `-S` the record is not contacted and `REX_SERVER` applies as before. A raw endpoint or a Rex label is no longer accepted as `-S`. |

## server and config

`server` and `config` mirror no `rex` command: Rex has no `server` or `config` that mean this (unchecked). The comparison is with the CLI spec's central record. There is nothing to differ from, so these are the commands as built.

| # | Command | Notes |
|---|---|---|
| S1 | `server [--listen A] [--database-url U] [--log-level L] [--database-log-level L] [--database-timeout D] [--shutdown-timeout D]` | Runs the record service. Settings come from defaults, the config file's `server` section, `UTENA_*` environment variables, then flags. A bad or missing setting exits 2 naming it; a database that is unreachable, a failed migration, an undecodable config file or a shutdown that times out exits 1. |
| S2 | `config set server URL` | Sets `client.server` in the config file (`$UTENA_CONFIG`, else `utena/config.json` under the user config directory). Exit 2 for a URL that isn't an absolute `http` or `https` URL with a host and no query or fragment; exit 1 for a file that can't be decoded. Prints nothing on success. |
| S3 | Client settings | The `client` section of the config file has `server` (see S2), `timeout` (record calls, default `10s`) and `probe_timeout` (the `host ls` probe, default `5s`), each a positive Go duration. Environment: `UTENA_TIMEOUT` and `UTENA_PROBE_TIMEOUT`. There are no flags. A bad value exits 2 naming the setting. `config set server` writes only `client.server`. |

## Command line (all commands)

These are utena's own choices; whether `rex` differs is unchecked.

| # | Difference | Why |
|---|---|---|
| L1 | Long flags need two dashes. `-help` and `-branch x` exit 2 (read as shorthand flags); `-sfoo` is an unknown shorthand flag. `--branch=x` and `--branch x` both work. `-S` and `-w` also work as `--S` and `--w`, because `pflag` needs a long name for each flag. | The CLI is built on cobra and its `pflag`. |
| L2 | A bad command line exits 2, and on stderr prints `utena: MESSAGE` then `Run 'utena COMMAND --help' for usage.` The message is cobra's for flag and command errors, and the existing text for a wrong number of arguments. A group with no subcommand also prints its help on stderr. A missing `-w` keeps the service's `utena: WS ...` message and has no pointer line. | Cobra's defaults exit 0 for a group; every bad command line exits 2 here. |
| L3 | `--help` and `-h` print help to stdout and exit 0, on the root too. `help COMMAND` works; `help bogus` exits 2. `completion SHELL` prints the completion script for bash, zsh, fish or powershell; `completion` alone and `completion bogus` exit 2 like any group. | Not needed yet, same `docs/rules.md` line as W10. |
