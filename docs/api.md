# utena-server API

The server's HTTP API for `next`, and the `utena` CLI over it. The API follows `code-standards.md` for routing, responses and errors, and its types live in `internal/api`. The CLI mirrors Rex's: same command shapes, flags, target rules and exit codes, unless that causes a problem.

## Basics

- JSON over HTTP on a Unix socket at a known path: `$XDG_RUNTIME_DIR/utena-next/server.sock`, or `~/.local/state/utena-next/server.sock` when `XDG_RUNTIME_DIR` is unset. `next` uses `utena-next` in every default path while the old utena is still installed. The server's `socket` setting changes it. v1 has no authentication. Only the user who runs the server can open the socket.
- IDs carry their type: `host:…`, `repo:…`, `session:…`, `agent:…`, `op:…`. Labels are unique per type, ignoring case. An agent's label is unique within its session.
- Errors: `{"error": {"code": "not_found", "message": "..."}}`, with codes `not_found` (404), `invalid` (400), `conflict` (409) and `unavailable` (503). A host that can't be reached is `unavailable`.
- Changes that run on a host return 202, and their progress is read with the session's wait endpoint.

## Hosts

| Route | Does | Returns |
| --- | --- | --- |
| `POST /hosts` `{label, endpoint}` | Adds a host. `endpoint` is a Rex endpoint or a `rex hosts` label. | 201 host |
| `GET /hosts?label=` | Lists hosts. | `{"hosts": [...]}` |
| `GET /hosts/{id}` | Gets a host. | host |

Host: `{id, label, endpoint, connected}`. `connected` is whether the server's event stream for the host is up.

## Repos

| Route | Does | Returns |
| --- | --- | --- |
| `POST /repos` `{label, source}` | Adds a repo. `source` is a git URL, or a path that exists on every host that uses it. | 201 repo |
| `GET /repos?label=` | Lists repos. | `{"repos": [...]}` |
| `GET /repos/{id}` | Gets a repo. | repo |

Repo: `{id, label, source}`.

## Sessions

| Route | Does | Returns |
| --- | --- | --- |
| `POST /sessions` `{label, host_id, repos: [{repo_id, branch?, base?}]}` | Creates a session and starts its setup. `branch` defaults to the session's label. `base` is where a new branch starts, and defaults to the repo's default branch. | 202 session |
| `GET /sessions?label=&pane=` | Lists sessions. `pane` finds the session that holds a Rex pane. | `{"sessions": [...]}` |
| `GET /sessions/{id}` | Gets a session, with its checkouts when it's running. | session |
| `PATCH /sessions/{id}` `{label}` | Renames a session. Its directory doesn't change. | session |
| `POST /sessions/{id}/start` | Starts a stopped or failed session, and resumes its agents. | 202 session |
| `POST /sessions/{id}/stop` | Stops a session. Checkouts and records stay. | 202 session |
| `DELETE /sessions/{id}?force=` | Removes a session: its agents, checkouts, directory and records. Refuses uncommitted or unpushed work unless `force` is true. | 202 session |
| `GET /sessions/{id}/wait?until=&for=` | Waits until the session reaches a state in `until`, by default `running`, `stopped`, `failed` or gone. | session event stream |

Session: `{id, label, state, message, host_id, connected, repos: [{repo_id, branch, base}], checkouts: [{repo_id, branch, health}]}`.
- `state` is one of the states in `models-and-interfaces.md`.
- `message` is the latest one-line message from its current or last operation.
- `connected` is its host's.
- Lists leave out `checkouts`.

## Agents

| Route | Does | Returns |
| --- | --- | --- |
| `POST /sessions/{id}/agents` `{kind, label?, prompt, options?}` | Runs an agent in a new pane of the session's Rex session. A session that isn't running is a conflict. | 201 agent |
| `GET /sessions/{id}/agents` | Lists the session's agents. | `{"agents": [...]}` |
| `GET /sessions/{id}/agents/{agent_id}` | Gets an agent. | agent |
| `DELETE /sessions/{id}/agents/{agent_id}` | Closes the agent's pane and deletes it. | 204 |
| `GET /sessions/{id}/agents/{agent_id}/capture?trim=&unwrap=` | The agent's screen and scrollback as text, as in `rex capture`. | `{"text": "..."}` |
| `POST /sessions/{id}/agents/{agent_id}/send` `{text}` | Types the text into the agent, then presses Enter. | 200 `{"revision": N}` |
| `GET /sessions/{id}/agents/{agent_id}/wait?until=&after=&for=` | Waits until the agent reaches a state in `until`, by default anything but `working`. `after` counts only changes after that revision. | agent event stream |

`kind` is the kind of agent. v1 has only `claude`. `options` are its launch options, such as `{"model": "opus"}`.

Agent: `{id, session_id, label, kind, activity, message, revision}`.
- `activity` is `working`, `blocked`, `idle`, `done` or `error`, matching Program Status states.
- It's `stopped` while its session is stopped, and `exited` once its pane is gone for any other reason.
- It's `unknown` when the agent hasn't reported anything since the server last resynced.
- `message` is the agent's own one-line description, when it reports one.
- `revision` goes up on every change to `activity` or `message`.

## Wait streams

The wait endpoints use server-sent events.
- The first event is the current state, then each change follows.
- The stream ends with a final event once a state in `until` is reached, or once `for` runs out, which ends with `timeout`.
- A client that connects after the state was reached gets it at once.

## CLI

`utena` mirrors Rex's CLI. Where Rex has a command for the same idea, utena uses its name, arguments and flags.

### Global options

| Flag | Description |
| --- | --- |
| `-S, --server SERVER` | Connect to the utena server at SERVER, a socket path. `UTENA_SERVER` sets a default. |
| `--timeout DURATION` | Limit each connection and nonstreaming request to DURATION. Defaults to `10s`. |
| `--color WHEN` | Set color WHEN to `auto`, `always` or `never`. Defaults to `auto`. |
| `-v, --verbose count` | Increase diagnostic verbosity. |

### Targets and context

- A target is matched as Rex matches one: full ID, then label ignoring case, then the end of an ID of at least four characters. A target that matches more than one thing stops the command, lists the matches and exits with status 3.
- With no `-s`, a command acts on the session that holds the Rex pane it runs in, found from `REX_BLOCK`, as Rex commands do.
- `--json` output is stable to parse and includes full IDs. It's indented in a terminal and kept on one line when piped.

### Exit status

| Status | Means |
| --- | --- |
| 0 | success, or a wait that reached its state |
| 1 | failure, including a host that can't be reached |
| 2 | invalid command line |
| 3 | target not found or ambiguous |
| 4 | the utena server can't be reached |
| 5 | a wait that timed out |
| 130 | interrupted |

`wait` and `--wait` print the state they ended on, and `--json` prints it in full, so a script tells `blocked` from `idle` by reading it.

### Common commands

| Command | Mirrors | Does |
| --- | --- | --- |
| `utena new [LABEL] --repo REPO... [--branch BRANCH] [--base BRANCH] [--host HOST] [--wait] [--json]` | `rex new` | `session new` |
| `utena ls [--json] [-q] [--short]` | `rex ls` | `session ls` |
| `utena run [flags] -- PROMPT...` | `rex run` | `agent new` |
| `utena send [-s SESSION] [-a AGENT] [--wait] [TEXT]` | `rex send` | `agent send` |
| `utena capture [-s SESSION] [-a AGENT] [--trim] [--unwrap]` | `rex capture` | `agent capture` |
| `utena wait TARGET [-s SESSION] [--until STATES] [--for DURATION] [--json]` | `rex wait` | waits on an agent or a session |
| `utena rm SESSION... [--force]` | | `session rm` |

- `--host` can be left out when there's only one host.
- `--branch` names the branch every repo is checked out on, and defaults to the session's label.
- `--base` is where a branch that doesn't exist yet starts, and defaults to each repo's default branch. An existing branch is checked out as it is.

### `utena session`

| Command | Mirrors | Flags |
| --- | --- | --- |
| `session new [LABEL]` | `rex session new` | `--repo REPO` (repeatable), `--branch BRANCH`, `--base BRANCH`, `--host HOST`, `--wait`, `--json` |
| `session ls` | `rex session ls` | `--json`, `-q, --quiet`, `--short` (default `true`) |
| `session inspect [SESSION]` | `rex session inspect` | `--json` |
| `session rename [SESSION] LABEL` | `rex session rename` | |
| `session start [SESSION]` | | `--wait`, `--json`. Resumes the session's agents. |
| `session stop [SESSION]` | | `--wait`. Keeps checkouts and records. |
| `session rm SESSION...` | | `--force`, `--wait`. Deletes the session's files and records. |

`rm` replaces `kill`. `rex kill` ends a session the way `utena session stop` does, so `utena kill` would have been easy to mistake for it.

### `utena agent`

Agents are utena's panes, so the group mirrors `rex block`.

| Command | Mirrors | Flags |
| --- | --- | --- |
| `agent new [-- PROMPT...]` | `rex run` | `-s, --session`, `--kind KIND` (default `claude`), `--label TEXT`, `--model MODEL`, `--prompt-file FILE`, `--wait`, `--json` |
| `agent ls` | `rex block ls` | `-s, --session`, `--json`, `-q, --quiet`, `--short` |
| `agent inspect [AGENT]` | `rex block inspect` | `-s, --session`, `--json` |
| `agent send [TEXT]` | `rex block send` | `-a, --agent`, `-s, --session`, `--wait`. Reads stdin when TEXT is left out. |
| `agent capture` | `rex block capture` | `-a, --agent`, `-s, --session`, `--trim`, `--unwrap` |
| `agent close AGENT...` | `rex block close` | `-s, --session` |

- `-a` takes the place of Rex's `-b`, because an agent target is an agent, not any pane.
- With no `-a`, `send` and `capture` act on the session's only agent, and fail with status 3 if it has more than one.
- `--wait` on `new` and `send` waits as `utena wait` does on that agent, counting only changes after the command.

### `utena hosts` and `utena repos`

These mirror `rex hosts`, including its plural group name and its `list` word.

| Command | Mirrors | Flags |
| --- | --- | --- |
| `hosts list` | `rex hosts list` | `--json` |
| `hosts add LABEL ENDPOINT` | `rex hosts add` | |
| `repos list` | | `--json` |
| `repos add LABEL SOURCE` | | |

### Host commands

These run on a host.

| Command | Does |
| --- | --- |
| `utena op OP --id ID --params BASE64` | Runs one operation and reports its progress as Program Status. Started by the `utena` action in a hidden pane, never by hand. |
| `utena rex install` | Sets this host up for utena: adds the `utena` action, with the absolute path of this `utena`, as its own file loaded from the host's Rex config. Also sets up Claude Code folder trust for the session root. Then says to run `rex config reload`. |
