# utenad API

The daemon's HTTP API for `next`. It follows `code-standards.md` for routing, responses and errors, and the types live in `internal/api`.

## Basics

- JSON over HTTP on a Unix socket at a known path: `$XDG_RUNTIME_DIR/utena/utenad.sock`, or `~/.local/state/utena/utenad.sock` when `XDG_RUNTIME_DIR` is unset. The daemon's `socket` setting changes it. v1 has no authentication. Only the user who runs the daemon can open the socket.
- IDs are the daemon's own. Names are unique per resource, and lists filter by name, so a client can turn a name into an ID.
- Every operation is synchronous in v1, because each one takes seconds at most. A session has no status to show progress.
- Errors: `{"error": {"code": "not_found", "message": "..."}}`, with codes `not_found` (404), `invalid` (400), `conflict` (409) and `unavailable` (503).

## Repos

| Route | Does | Returns |
| --- | --- | --- |
| `POST /repos` `{name, source}` | Adds a repo. `source` is a path to a local git repo. | 201 repo |
| `GET /repos?name=` | Lists repos. | `{"repos": [...]}` |
| `GET /repos/{id}` | Gets a repo. | repo |
| `DELETE /repos/{id}` | Removes a repo. Existing checkouts stay, and a later setup that needs the repo fails with not found. | 204 |

Repo: `{id, name, source}`.

## Sessions

| Route | Does | Returns |
| --- | --- | --- |
| `POST /sessions` `{name, host, repos: [{repo_id, start_branch}]}` | Creates a session and puts it on the host with the repos it wants there. `host` defaults to `local`. | 201 session |
| `GET /sessions?name=` | Lists sessions. | `{"sessions": [...]}` |
| `GET /sessions/{id}` | Gets a session, with its hosts read live. | session |
| `POST /sessions/{id}/start` | Starts the session on each of its hosts. | 204 |
| `POST /sessions/{id}/stop` | Stops the session on each of its hosts. | 204 |
| `DELETE /sessions/{id}` | Deletes the session, its host sessions and their checkouts. | 204 |

Session: `{id, name, hosts}`. Lists leave out `hosts`.

Each entry in `hosts`: `{host, repos: [{repo_id, start_branch}], running, checkouts: [{repo_id, path, health}]}`. `running` and `checkouts` are read live.

## Agents

Agents belong to a session and run on one of its hosts. Their IDs come from the runtime and are opaque.

| Route | Does | Returns |
| --- | --- | --- |
| `POST /sessions/{id}/agents` `{agent, prompt, host}` | Launches an agent. `host` defaults to the session's only host. A session that isn't running is a conflict. | 201 agent |
| `GET /sessions/{id}/agents` | Lists the session's agents on all its hosts. | `{"agents": [...]}` |
| `GET /sessions/{id}/agents/{agent_id}/capture` | Captures the agent's screen and scrollback as text. | `{"text": "..."}` |
| `POST /sessions/{id}/agents/{agent_id}/send` `{text}` | Types the text into the agent and presses Enter. | 204 |

`agent` is the kind of agent. v1 has only `claude`.

Agent: `{id, host, activity, message}`. `activity` is `working`, `blocked`, `idle`, `finished`, `failed`, `exited` or `unknown`. `message` is the agent's own one-line description of what it's doing, when it reports one.

## Hosts

| Route | Does | Returns |
| --- | --- | --- |
| `GET /hosts` | Lists hosts. | `{"hosts": [...]}` |

Host: `{name, available}`.

## CLI

`utena` is a client of this API, using the shared API client. It takes names wherever the API takes IDs and resolves them through the list filters. Every command takes `--json`.

| Command | Calls |
| --- | --- |
| `utena repo add NAME PATH` | `POST /repos` |
| `utena repo ls` | `GET /repos` |
| `utena repo rm NAME` | `DELETE /repos/{id}` |
| `utena session new NAME --repo REPO --branch BRANCH` | `POST /sessions` |
| `utena session ls` | `GET /sessions` |
| `utena session show NAME` | `GET /sessions/{id}` |
| `utena session start NAME` | `POST /sessions/{id}/start` |
| `utena session stop NAME` | `POST /sessions/{id}/stop` |
| `utena session rm NAME` | `DELETE /sessions/{id}` |
| `utena agent launch SESSION --prompt TEXT\|@FILE` | `POST /sessions/{id}/agents` |
| `utena agent ls SESSION` | `GET /sessions/{id}/agents` |
| `utena agent capture SESSION AGENT` | `GET /sessions/{id}/agents/{agent_id}/capture` |
| `utena agent send SESSION AGENT TEXT` | `POST /sessions/{id}/agents/{agent_id}/send` |
| `utena host ls` | `GET /hosts` |

The CLI has no config. It connects to the daemon's socket at the default path, worked out the same way as the daemon does. `UTENA_ADDR` overrides it with another socket path, or a URL for a daemon elsewhere later.
