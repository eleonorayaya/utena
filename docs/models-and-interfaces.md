# utena: Models and Interfaces

Status: high-level design for the `next` branch. utena is built on Rex: Rex runs everything on each host and carries every call to it, and utena adds the records Rex and git don't keep. It has no user interface yet, and everything is unit tested.

## Programs

- **`utena-server`:** the central server. It owns every durable record and the client API on a Unix socket. It reaches hosts only through Rex.
- **`utena`:** one binary with three jobs:
  - client commands, which call `utena-server`'s API and mirror Rex's CLI (see `api.md`). In v1 they run on the server's machine;
  - `utena op`, which runs one operation on a host and reports its progress;
  - `utena rex install`, which sets a host up for utena.
- **Rex:** a Rex server runs on every host. It owns that host's sessions, panes and agents, reports their status, and carries everything between the server and the host.

## Model

- **Host:** a machine with a Rex server, reached at one Rex endpoint, such as a socket path, an `ssh://` address or a `rex hosts` label. The server reaches every host the same way, wherever it runs itself.
- **Repo:** something a session can check out, with a source every host can clone from, such as a git URL.
- **Session:** a labelled piece of work on one host, with one checkout per repo it wants. While it's running, it has a Rex session.
- **Checkout:** a git clone of a repo in the session's directory, on the session's branch. The branch defaults to the session's label, and a new branch starts from the repo's default branch unless another base is given. Each checkout is its own clone, so sessions share nothing on disk.
- **Agent:** a coding agent running in a pane of the session's Rex session. Its activity, such as working or blocked, is the Program Status it reports to Rex. utena chooses its conversation ID when it launches it, so starting a stopped session brings it back into the same conversation.
- **Operation:** one piece of work on a host, such as setting up or removing checkouts. It runs as `utena op` in a hidden pane of the session's Rex session, reports its progress as Program Status, and exits. Every operation is safe to run again.

IDs carry their type, like Rex's: `host:…`, `repo:…`, `session:…`, `agent:…`, `op:…`. The part after the type is 32 hex characters, so it fits a Program Status record ID. Things a person names have a label. Targets resolve as Rex resolves them: full ID, then label ignoring case, then the end of an ID of at least four characters.

## Session states

| State | Means |
| --- | --- |
| `creating` | its Rex session exists and `setup` is running |
| `running` | its Rex session is alive and its checkouts are set up |
| `stopping` | its agents and Rex session are being ended |
| `stopped` | it has no Rex session. Checkouts, directory and records stay |
| `starting` | a new Rex session exists, `setup` is running, then its agents are resumed |
| `removing` | its agents are closed, `teardown` is running, then everything is deleted |
| `failed` | an operation reported an error. The message says which |

- Allowed changes: `creating → running | failed`, `running → stopping → stopped`, `stopped | failed → starting → running | failed`, and any state except `removing` `→ removing`. A Rex session destroyed outside utena moves `running → stopped`.
- Every change goes through one transition table and is written with compare-and-set. Each session has one lock, so two clients can't act on it at once.
- After a `utena-server` restart, every session in `creating`, `stopping`, `starting` or `removing` is driven on from where its state says it is. That works because every step is safe to repeat.
- A host whose event stream is down shows as not connected. That's shown next to the session's state, not as a state of its own.

## What lives where

| | Lives in |
| --- | --- |
| hosts, repos, sessions, their labels and states, the repos and branches a session wants, its Rex session ID, its agents with their pane IDs, conversation IDs and launch options | the server's database |
| the Rex session and its panes, each agent's activity and screen, each operation's progress | the host's Rex server |
| the session's directory, its checkouts and their health | the host's filesystem and git |

- The database holds only utena's own records. It never copies host state.
- The server keeps an in-memory view of each host's runtime state, built from Rex. Reads come from it. It's rebuilt in full whenever a host's stream reconnects, so losing it costs nothing.
- Each host decides where its files go. `utena op` reads its root directory from the host's own config. A session's directory is `<root>/<session ID>`.

## How the server talks to a host

Every call is `rex -S <endpoint> --autostart=false --timeout <from config> …`, including to a Rex server on the server's own machine. The server never runs git or touches a host's files itself.

### Operations

- The server calls the `utena` action:

  ```
  rex -S <endpoint> do -s <rex session> utena --args '{"op": "setup", "id": "<op id>", "params": {…}}'
  ```

- The action checks every argument, because Rex rejects unknown arguments but not missing ones. It then starts `utena op <op> --id <id> --params <base64 JSON>` as a hidden pane in that Rex session, using the absolute path of `utena` recorded at install, and returns `{"op": "<id>", "pane": "<pane ID>"}`.
- `utena op` validates its parameters again. It derives every path from its own config and the session ID, and passes `--` before every git source.
- It reports its progress in its own pane's root Program Status record, with `app=utena`: `working` with progress and a message, then `done` or `error` just before it exits. The `done` and `error` records outlive the process.
- Messages are one line, at most 2048 bytes after encoding, with control characters removed. Rex silently drops a report that breaks those rules.
- The pane stays open after the program exits, until the server has read the result and closed the pane.
- An operation the server sees no status for within its timeout from config is started again.

| `op` | `params` | Does |
| --- | --- | --- |
| `setup` | `{session_id, repos: [{repo_id, source, branch, base}]}` | Creates the session's directory, and clones each repo that's missing onto its branch. A branch that doesn't exist yet is created from `base`, or from the source's default branch when `base` is empty. A clone is made in a temporary directory and renamed into place, so a half-finished clone never looks finished. An existing clone is checked, never changed. |
| `teardown` | `{session_id, force}` | Removes the session's directory. Without `force`, it refuses if any checkout has uncommitted or unpushed work, and its error names them. |
| `describe` | `{session_id}` | Reports the session's checkouts, each with its branch and health. Its `done` message is one line of JSON for the server to read. |

### Events

- For each host, the server runs one `rex -S <endpoint> events --all --json` stream as a job in the worker system, restarting it with backoff when it drops.
- It keeps only events from panes utena owns, which are its agents and operations, and `session_destroyed` for its own Rex sessions. Everything else is discarded unread, and event payloads are never logged.
- A Program Status record counts only from the pane that owns it. An agent's activity comes only from that agent's pane, and an operation's result only from that operation's pane.
- When a stream (re)connects, the server:
  1. starts the stream;
  2. reads the current state: the Rex sessions, the panes of each utena Rex session, and each owned pane's Program Status;
  3. applies the stream's events to that, ignoring any event that doesn't change anything.

### Agents

- **Run:** the server generates the agent's conversation ID, then calls:

  ```
  rex run -s <rex session> --focus=false --label agent-N -c <session directory> -- claude --session-id <conversation ID> <options> <prompt>
  ```

  and saves the pane ID.
- **Folder trust:** Claude Code waits for a folder-trust prompt in a folder it hasn't seen. `utena rex install` sets the host up so session directories under the root are trusted.
- **Send:** types the text into the agent's pane, then sends an Enter key.
- **Wait:** each agent's activity has a revision number that goes up on every change. `send` returns the revision it saw, and `send --wait` only counts changes after that revision. Without that, an agent that's still idle just after the send would end the wait at once.
- **Capture:** `rex capture` of the agent's pane, as text.

## Flows

- **Create:**
  1. Save the session as `creating`.
  2. Create its Rex session.
  3. Run `setup`.
  4. On `done`, move to `running`.
- **Stop:**
  1. Move to `stopping`.
  2. Destroy the Rex session, which ends its agents.
  3. Move to `stopped`.
- **Start:**
  1. Move to `starting`.
  2. Create a new Rex session and save its ID.
  3. Run `setup`, which changes nothing if the checkouts are already there.
  4. On `done`, run each agent again in a new pane with `claude --resume <conversation ID> <options>`, and save the new pane IDs.
  5. Move to `running`.
- **Remove** (`utena rm`):
  1. Move to `removing`. A stopped session first gets a new Rex session, so the operation has somewhere to run.
  2. Close the agent panes, so nothing is writing to the checkouts.
  3. Run `teardown`.
  4. On `done`, destroy the Rex session.
  5. Delete the agents, then the session.
- **A Rex session destroyed outside utena,** for example closed in the Rex app, is treated as a stop. Nothing is deleted. utena's own destroys aren't undoable, and Rex's undo isn't handled.
- **A Rex server restart** restores the Rex session and its agents on its own. The server resyncs when its stream reconnects.

## Modules

```
cmd/
  utena-server/       main and wiring
  utena/              main and every utena command

internal/
  session/            sessions, their agents and their state machine
    Session      { ID, Label, State, Message, HostID, RexSessionID }
    SessionRepo  { SessionID, RepoID, Branch, Base }
    Agent        { ID, SessionID, Label, Kind, PaneID, ConversationID }
    AgentOption  { AgentID, Name, Value }
    session.Service

  repo/
    Repo  { ID, Label, Source }
    repo.Service: Add, Get, List

  host/               host records, every call to a host, and each host's view
    Host  { ID, Label, Endpoint }
    host.Service: Add, Get, List, RunOp, Rex, View

  rex/                a client for one Rex endpoint, over the command runner
  op/                 host side: the operations `utena op` runs
  db/  api/  config/  command/  logging/  apperr/  httpx/  lifecycle/  testsupport/
```

- `session` owns its agents. An agent never exists without its session.
- `host` is the only module that builds a `rex.Client` or calls the `utena` action.
- `op` is host side. It's used by `utena op` only, and never by the server.
- There are no Host or Runtime interfaces. Rex is the only runtime, and every host is reached the same way.

## Dependencies

```
 cmd/utena-server (wiring)
   │
 session ──► repo
   │
 host
   │
 rex ──► command
 db
```

- `op` uses only `config`, `command` and `logging`. It never uses a server module or `db`.
- `cmd/utena`'s client commands use only `api`.
- depguard enforces both.

## API

`api.md` has the server's HTTP API and the `utena` CLI.

## Not in next

- running `utena` on a host other than the server's machine, which needs a tunnel or a TCP listener with authentication;
- removing hosts and repos;
- watching checkouts for changes as they happen;
- noticing a host that has gone to sleep while its stream still looks connected;
- Rex's undo of a closed session;
- sessions that span more than one host;
- bootstrapping cloud hosts, beyond `rex server install ssh://` and installing `utena` there;
- orchestrators and permissioning;
- attention and holds;
- pull requests, including auto-review;
- the session feed;
- repo setup, such as copying files and installing dependencies;
- browser windows;
- any user interface. Rex command-palette actions that call the server through `utena` are the first candidate.
