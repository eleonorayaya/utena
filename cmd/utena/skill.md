# utena: what it is for and when to use it

utena runs coding agents in Rex panes and keeps their work as items on a utena server: a goal holds tasks, and a task can hold subtasks. Use it to take and finish tasks, split work for other agents, watch them, and wait for a person. `utena COMMAND --help` has the exact flags; this says what to reach for.

## First: who you are
- Neither UTENA_WORKSPACE nor UTENA_AGENT is set (utena did not start you): `work` commands act as the owner, a person. To act as an agent, set `UTENA_WORKSPACE` and `UTENA_AGENT` to its workspace and name. Read-only commands (`work ls`, `work show`, `agent ls`, `pane capture`) are fine when they help what the user asked. Anything that changes something (`work take`, `close`, `note`, `tag`, `new`, `edit`, `assign`, `release`, `wait`, `agent new`, `agent send`, `pane send`) only when the user explicitly asks, and say out loud that you are acting as the owner. The rest of this guide is for agents utena started; it applies to you only on that ask.
- Started by utena: follow your brief. `work` commands act as you, `WS.NAME`, from those two variables: do not pass `-w` or `--as` (they are accepted only when they name you, with a warning). If only one of the two variables is set, a `work` command exits 2.
- Started by utena, `rex` refuses (exit 97); drive panes with `utena pane`.

## When to reach for utena (started by utena, or asked to)
- You were handed a task or told to take work: do it as below.
- The job splits into parts for other agents: split it and hand the parts out.
- Another agent may be stuck or blocked: look at it.
- You need a person's answer, or an outside event, before you go on: say so on the task and wait.

## Do your task
1. `utena work take ID` claims a task you were given. `utena work take` alone claims a ready task that matches your tags, and only an agent started with `--tag` can use it. It prints `ID<TAB>TITLE`; nothing printed: nothing to do, end your turn.
2. `utena work show ID`: the notes say what to do and where.
3. Work. Record progress with `utena work note ID 'one line'`; a note is one line.
4. Done: `utena work close ID --reason 'RESULT'`, in the format your task's notes give (the orchestrator reads only the reason). Closing releases whatever waits on it.
5. Blocked: don't close. `utena work note ID 'what is missing'`, then `utena work tag ID blocked`.
6. Waiting for a person or something outside utena: `utena work wait ID 'WHAT' --link URL` prints the id of a wait; the task stays blocked until that id is closed. Add `--sign-off` for a question a person answers with `utena work close ID --answer approved|changes|rejected`.

## See the work
- `utena work ls` is a tree of open goals and tasks. Narrow it with `--ready`, `--blocked`, `--mine`, `--tag T`, `-p PROJECT` or `--all`. An agent sees only the goals given to its workspace.
- `utena work ls --mine --ready` shows what you can take now. `utena work watch` waits for a change but blocks and has no deadline flag: run it in the background with a time limit. `--json` is for scripts.
- Exit codes: 1 refused (the message says why), 2 bad command line, 3 not found, 4 the utena server or its work database can't be reached (say so; don't loop), except `work watch`, where 5 means nothing matched or it was cancelled.

## Keep files with the work
- `utena artifact add ID PATH` keeps a file with item ID (the same name again adds a version); `utena work show ID` lists them, `utena artifact get ID NAME` reads one.

## Split and hand out work
- `utena work new --parent ID --after ID --tag TAG 'TITLE'` makes a task and prints its id; `--after` makes it wait for another. `utena work edit ID` changes the title or what it waits for.
- `utena work assign ID -w WS NAME` gives a ready task to an agent (`--to PERSON` for a person); `utena work release ID` gives it back.

## Other agents
- `utena agent new WS.NAME --tag TAG 'PROMPT'` starts one; `utena agent ls WS` shows each one's state: idle, working, done, blocked, error, parked, stopped or unknown.
- `utena agent send WS.NAME --timeout 10m 'MESSAGE'` types a message and waits for the end of its turn. Exit 0 done, 1 it was blocked or can't be followed (nothing typed), 5 timed out or stuck (the first output line says which), 6 blocked, 7 error. On 4 or 5 the text may already be typed: read the pane (`utena pane capture`) before sending again.
- A blocked agent: read its pane with `utena pane capture -w WS -b NAME` first, then answer it with `utena pane send -w WS -b NAME TEXT`; TEXT is sent exactly as given (end it with a newline to submit it to a shell). Never send anything into a dialog you haven't read.

## Workspaces
- A workspace is a folder on a host with a Rex session. `utena workspace checkout WS REPO --branch B --base BRANCH` gives it a checkout; shared files go in its `docs/` folder, and `utena workspace cp` copies them between workspaces.
- Work belongs to a project: `utena project ls` lists the projects with their open, ready and blocked tasks.
- Owner-only: server, host, repo, config, login. If one fails because nothing is set up, tell the user.
