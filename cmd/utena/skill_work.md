# utena work: take, note, finish, create, assign, hand over

Work is items on the utena server: a goal holds tasks, a task can hold subtasks. `utena work ls` shows open goals and tasks as a tree. Filters: `-p PROJECT`, `--tag TAG` (repeatable), `--state open|ready|blocked|done|closed|all` (default `open`; `done` waits for its approver and shows as `approval`), `--assignee me`. It prints at most 100 items, so add `-p` or `--tag`. `utena work show ID` shows one item: notes, close reason, tasks, artifacts.

## Do your task
1. `utena work take ID` claims the task in your brief or start message (harmless if it is already yours) and prints `ID<TAB>TITLE`. A bare `utena work take` works only for an agent started with `--tag`. Nothing printed or "nothing ready": end your turn. "not in a goal given to workspace WS" while `work show` says you hold it: go on.
2. `utena work show ID`: the notes say what to do and where.
3. Progress: `utena work note ID 'one line'`. A newline is refused (exit 2): split into several notes; quote with `'\''`. `work show` numbers the notes: fix one with `utena work note ID --edit N 'new line'`, drop it with `--rm N` (later numbers move up; a number with no note is exit 2).
4. Finish: `utena artifact new ID PATH` for what you made, then `utena work done ID --reason 'END LINE'` (one line, at most about 255 characters; detail goes in notes). Use the end line the notes ask for (else a short outcome such as `DONE`) and end your turn with it. With an approver the task waits as `approval` until `work approve ID`, or `work send-back ID --reason 'WHAT TO CHANGE'`, which makes it yours again (`take` it; the note says what to change). Approver `none`: done closes it. Open subtasks block it. Done is how whoever gave you the task learns you finished: a line in your pane is not.
5. Not done: never mark done, since done releases whatever waits on the task. `utena work pause ID 'what is missing'`, then end your turn.
6. Waiting on an outside event: `utena work wait ID 'WHAT' [--link LINK]` prints a wait id; the task stays blocked until it closes. One line, at most 255 characters. End your turn with the wait id and what you asked; don't poll. A review by a person is not a wait: attach and `work done`.

## Create and split
- Goal: `utena work new 'TITLE' -p PROJECT`. Task: `utena work new 'TITLE' --parent GOAL [--approver PRINCIPAL|none] [--tag TAG]... [--after ID]...`. Each prints the new id: capture it from stdout only (never `2>&1`) and stop on a non-zero exit instead of going on with an empty id. The approver is you unless set, and is set only at creation; PRINCIPAL is `person:NAME`, `WS.NAME` or `me`. `--after` waits for that item. Change later with `utena work edit ID --after ID`, `--no-after ID` or `--title 'TEXT'`.
- Requirements and feedback about work live only in items, as notes or artifacts on the goal or task they fit best. Record feedback when it is given; if no item fits, create one. A note holds the content alone, in first person: no "the user said".
- State and dependencies live in the structure (`--after`, waits, status), never in notes or tags.
- `utena work tag ID TAG` adds a tag (`--rm` removes).

## Hand out work
1. Give the goal to a workspace first: `utena work assign GOAL WS.NAME`. Otherwise assigning its task fails ("ID is inside GOAL; give the goal").
2. Then the task: `utena work assign TASK WS.NAME`, to an agent started with `utena agent new` (a bare pane is "not in workspace WS on the utena server"), or `person:NAME` or `me`. A subagent of your own tool (Agent/Task) is not a utena agent: nothing tracks it.
3. Refusals: "it is a goal, not a task" (a goal goes to a workspace, no NAME); "it waits for ID" (close that first); "its status is in_progress" (`utena work release ID` gives a task back, or a goal back from its workspace).
4. Message the agent its task id only (agents skill). An agent sees only the goals given to its workspace.

## Review
What waits for you as approver: `utena work ls --approver me --state done`. Read the notes and artifacts (`utena artifact get ID NAME`), then `work approve ID` or `work send-back ID --reason 'WHAT TO CHANGE'`. A decision for a person is a task with `--approver person:NAME`.

## Waiting for work
Don't poll. `utena work watch` (`--state ready`, `-p PROJECT`, `--tag TAG`) prints items as they appear or change and never ends; `--once` exits 0 after the first event. Run it in the background with a time limit and act when it exits:

    sh -c 'utena work watch --once --mine --state ready & w=$!; (sleep 600; kill $w 2>/dev/null) & s=$!; wait $w; r=$?; kill $s 2>/dev/null; exit $r'

Exit 0: an event. Exit 5: nothing matched or your kill: run it again. Exit 4: the server: say so, don't loop. Exit 2 repeats forever ("this agent has no tags": leave out `--mine`).

## Finishing a goal
- `utena work done GOAL` once its tasks are done; its approver approves. To cancel a task still open or held, see Cancel a task below. Cancel superseded or abandoned work at once; an agent asks the person.
- A closed goal stays given to its workspace: `utena work release GOAL` before the workspace is removed.
- A pull request your task asks for is a draft (`gh pr create --draft`); leave marking it ready to whoever asked.

## Grants (only when the user asks)
The server refuses what you hold no grant for: exit 20, `utena: STEP: WHO may not ACTION RESOURCE: needs RESOURCE:SCOPE:ACTION`. Pass on a copy of a grant you hold with `utena grant new PRINCIPAL GRANT` (PRINCIPAL is `person:NAME`, `WS.NAME` or `me`; GRANT is `RESOURCE:SCOPE:ACTION`, the scope `all`, an ID, or `ID.*` for what is under it); it prints the id. `utena grant ls` lists them. `utena grant rm ID` takes back one you made, and its copies. A named approver's own `work:ID:approve` is not passed on. `utena grant check` (`--json` for JSON) lists the grants that today's items need (the assignee's `work`, the approver's `approve`, the creator's `manage`) as `ok` or `WOULD REFUSE`, each refusal with the `grant new` command that fixes it; it exits 1 if any would be refused. Creating work needs `create` on the project or the parent (`work:P.*:create`, `work:ID.*:create`); `work edit`, `assign`, `unassign`, `release`, `move` and `cancel` need `work:ID:manage` (`move` also `create` on the target project); `work edit --after B` needs nothing on B. Until the server runs with `--permissions enforce` a missing grant is only logged by the server and nothing is refused.

## Cancel a task (only when the user asks)

`utena work cancel ID --reason 'WHY'` closes a task that is still open or held, without approval. It needs `manage` on the task. `utena work close ID --force` is the older spelling.

## Move a goal (only when the user asks)
`utena work move ID -p PROJECT` moves a goal to another project.

## Failure modes
- `utena work done ID 'text'`: `exactly one ID is required`; use `--reason 'text'`. `work approve` exit 1: not marked done, or not your approval. `work close ID` is the older spelling of done.
- Exit 4 `context deadline exceeded`: retry once, then outside the sandbox. `rejected the token`: tell the user (`utena login` or `utena config set token`).
- Exit 3 on `work show`: wrong id (tasks are ut-abc.N, subtasks ut-abc.N.M).
