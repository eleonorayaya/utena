---
name: work
description: Take, note, finish, create, assign and watch utena work items (goals, tasks): work take/show/note/done/approve/send-back/new/assign/release/pause/watch; reviews. Use when a task id is involved.
---

# utena work: take, note, finish, create, assign, review

Work is items on the utena server: a goal holds tasks, a task can hold subtasks. `utena work ls` shows open goals and tasks as a tree. Filters: `-p PROJECT`, `--tag TAG` (repeatable), `--state open|ready|blocked|done|closed|all` (default `open`; `done` needs review and shows as `approval`), `--assignee me`. At most 100 items print: add `-p` or `--tag`. `utena work show ID` shows one item: notes, close reason, tasks, artifacts. `utena work brief ID` adds its goal, parents and the items it depends on. `--description` says what an item is and needs, `--acceptance` its acceptance criteria; `work show` and `work brief` print both. Notes hold only later decisions and feedback.

## First: who you are
- `UTENA_WORKSPACE` and `UTENA_AGENT` set: utena started you; WS is `$UTENA_WORKSPACE`, you are `$UTENA_AGENT` and `work` commands act as you; your agent is `$UTENA_WORKSPACE.$UTENA_AGENT`. One variable alone: exit 2. `UTENA_AGENT_TOKEN` proves it to the server: your harness sets it, so leave it alone.
- Neither set: utena did not start you; you act as the person who ran the CLI (`person:NAME`, also `me`). Often you are the session the user opened to drive agents: what they ask you to do with utena (create, assign and watch work, start and message agents) is the ask; say once who you act as (`utena whoami` prints it: `person:NAME`, or `WS.NAME` as an agent). Otherwise stay read-only (`utena work ls`, `utena work show ID`, `utena agent log WS.NAME`). Don't take, mark done or close a task assigned to an agent unless asked.
- Message agents with `utena agent send` only. Answer a blocked agent with `utena agent send` too. Esc, Enter and arrows go through `"${UTENA_REX:-rex}" send-key`. As an agent, plain `rex` is a stub that exits 97 and `$UTENA_REX` is the real one: use it only for `send-key`, never start a rex server. As a person `$UTENA_REX` is unset; `rex` is real.
- A refusal is an answer: a refused command, a sandbox, auto-mode or hook denial. Do the rest, run `utena work pause ID 'what was refused'`, tell the user. Never route around it with another tool.
- Learn a command before using it (its skill or `--help`); no trial and error. A command named here that your `utena` doesn't know: it is older than this guide; tell the user.
- Deny network prompts for hosts the task doesn't need (telemetry hosts, bd's telemetry) and carry on.

## Exit codes of every command
1 refused (the message says why), 2 bad command line (a verb is `ls`, never `list`), 3 not found or not running, 4 the utena server or Rex can't be reached (say so, retry once after a minute, don't loop; exceptions are named where they apply). Flags: `utena COMMAND --help` lists them. `agent new` (with a prompt) and `agent send` add 5, 6, 7: see the agents skill.

## Do your task
1. `utena work take ID` claims the task in your brief or start message (harmless if already yours) and prints `ID<TAB>TITLE`. Tasks come by `work assign`; a bare `utena work take` is refused. Nothing printed or "nothing ready": end your turn. "not in a goal given to workspace WS" while `work show` says it is assigned to you: go on.
2. `utena work brief ID`: the task's description and acceptance criteria, then its notes, the goal and spec.
3. Notes hold later decisions and feedback, never progress, requirements or acceptance criteria: `utena work note ID 'one line'`. A newline is refused (exit 2): split into several notes; quote with `'\''`. `work show` numbers the notes: fix one with `utena work note ID --edit N 'new line'`, drop it with `--rm N` (later numbers move up; a number with no note is exit 2).
4. Finish: `utena artifact new ID PATH` for what you made, then `utena work done ID --reason 'COMPLETION NOTE'` (one line, at most about 255 characters; detail in notes). Use the completion note the notes ask for (else a short outcome such as `DONE`) and end your turn with it. With a reviewer the task needs review, shown as `approval`, until `work approve ID`, or `work send-back ID --reason 'WHAT TO CHANGE'`, which makes it yours again (`take` it; the note says what to change). Reviewer `none`: done closes it. Open subtasks block it.
   Sent back with comments: `utena comment ls ID` lists the open ones on your task's documents (replies indented; `outdated` when the lines changed). Fix the document, `utena comment reply ID N 'TEXT'` where you answer instead of changing, then `utena artifact new ID PATH --resolve N` (repeatable) resolves what the new version fixes (`comment reopen ID N` undoes one).
5. Not done: never mark done; done unblocks whatever depends on the task. `utena work pause ID 'what is missing'`, then end your turn.
6. Waiting on an outside event: `utena work wait ID 'WHAT' [--link LINK]` prints a wait id; the task stays blocked until the wait closes. One line, at most 255 characters. End your turn with the wait id; don't poll. A review by a person is not a wait: attach and `work done`.

## Create and split
- Goal: `utena work new 'TITLE' -p PROJECT`. Task: `utena work new 'TITLE' --parent GOAL [--approver PRINCIPAL|none] [--tag TAG]... [--after ID]...`. Each prints the new id: capture it from stdout only (never `2>&1`); on a non-zero exit stop, never use an empty id. A task's reviewer defaults to you, set only at creation; PRINCIPAL is `person:NAME`, `WS.NAME` or `me`. `--after` makes the task depend on (blocked by) that item. Whoever creates a task sets both `--description` and `--acceptance` (what the reviewer checks); both are multi-line. `utena work edit ID` changes them, `--title`, `--after`.
- Shape work as items: one task per discrete piece of work (a task per PR); its steps (spec, build, review, each fix round) are subtasks ordered with `--after`. A task goes to review by `work done` with a reviewer, never by a note such as READY TO MERGE. `work brief ID` shows the history: copy none of it, nor the goal's requirements, into a task.
- Where content goes: requirements and acceptance criteria once, in the description and acceptance of the item that owns them; the spec and the person's answers on the spec task; a build task's description only what is new to it.
- Requirements live in an item's description and acceptance criteria; feedback and decisions live as notes or artifacts on the item they fit best. Record feedback when given; if no item fits, create one. A note holds the content alone, in first person: no "the user said".
- Status and dependencies live in the structure (`--after`, waits), never in notes or tags.
- `utena work tag ID TAG` adds a tag (`--rm` removes).

## Assign work
1. Assign the goal to a workspace first: `utena work assign GOAL WS.NAME`. Otherwise assigning its task fails ("ID is inside GOAL; give the goal").
2. Then the task: `utena work assign TASK WS.NAME`, to an agent started with `utena agent new`, or `person:NAME` or `me`. A subagent of your own tool is not a utena agent.
3. Refusals: "it is a goal, not a task" (a goal goes to a workspace, no NAME); "it waits for ID" (close that first); "its status is in_progress" (`utena work release ID` gives a task, or a goal from its workspace, back).
4. Then message the agent its task id (agents skill): it can take only what is assigned to it, and sees only its workspace's goals.

## Review
What needs your review as reviewer: `utena work ls --approver me --state done`. Read the acceptance, notes and artifacts (`utena artifact get ID NAME`) and check the work against the acceptance, then `work approve ID` or `work send-back ID --reason` as above; quote the unmet part of the acceptance in the reason. To comment on a document's lines: `utena comment add ID NAME --lines A[-B] 'TEXT'`, then `utena comment send ID 'REASON' --send-back` in place of `work send-back` (without `--send-back` it only sends the comments). A decision for a person is a task with `--approver person:NAME`.

## Waiting for work
Don't poll. `utena work watch` (`--assignee me`, `--state ready`, `-p PROJECT`, `--tag TAG`) prints items as they appear or change and never ends; `--once` exits 0 after the first event. Run it in the background with a time limit and act when it exits:

    sh -c 'utena work watch --once --assignee me & w=$!; (sleep 600; kill $w 2>/dev/null) & s=$!; wait $w; r=$?; kill $s 2>/dev/null; exit $r'

Exit 0: an event. Exit 5: nothing matched or your kill: run again. Exit 4: the server: say so.

## Finishing a goal
- `utena work done GOAL` once its tasks are all closed: it closes at once. On `all tasks closed`: add a task or mark done. To cancel an open or in-progress task, see below. Cancel superseded or abandoned work at once; an agent asks the person.
- A closed goal stays assigned to its workspace: `utena work release GOAL` before removing the workspace.
- A task's pull request is a draft (`gh pr create --draft`); whoever asked marks it ready.

## Grants (only when the user asks)
The server refuses what you hold no grant for: exit 20, `WHO may not ACTION RESOURCE: needs RESOURCE:SCOPE:ACTION`. Copy a held grant with `utena grant new PRINCIPAL GRANT` (PRINCIPAL as above; GRANT is `RESOURCE:SCOPE:ACTION`, the scope `all`, an ID, or `ID.*` for what is under it); prints the id. `utena grant ls` lists them. `utena grant rm ID` takes back one you made, and its copies. A named reviewer's own `work:ID:approve` is not passed on. `utena grant check` (or `--json`) lists the grants today's items need (the assignee's `work`, reviewer's `approve`, creator's `manage`, a goal lead's `create` and `work` under it) and ready tagged tasks no one is assigned, as `ok` or `WOULD REFUSE` (with the command that fixes it), exit 1 if any would. Creating needs `create` on the project or parent (`work:P.*:create`, `work:ID.*:create`); `work edit`, `assign`, `unassign`, `move`, `cancel`, and `release` of another's need `work:ID:manage` (`move` also `create` on the target); `release` of yours needs `work`; `edit --after B` needs nothing on B. Under `--permissions log` a missing grant is only logged.

## Cancel a task or move a goal (only when the user asks)
- `utena work cancel ID --reason 'WHY'` closes an open or in-progress task without approval; needs `manage` on it. `work close` is older.
- `utena work move ID -p PROJECT` moves a goal to another project.

## Failure modes
- `utena work done ID 'text'`: `exactly one ID is required`; use `--reason 'text'`. `work approve` exit 1: not marked done, or you are not its reviewer.
- Exit 4 `context deadline exceeded`: retry once, then outside the sandbox. `rejected the token`: tell the user.
- Exit 3 on `work show`: wrong id (tasks are ut-abc.N, subtasks ut-abc.N.M).

Other commands (`utena COMMAND --help` has the flags): work approve, work resume, work send-back, work unassign, artifact show, comment edit, comment reopen, comment resolve
For a person, destructive (only when the user asks): artifact rm, comment rm

If `utena` is not found, it is not installed: tell the user, and stop.
