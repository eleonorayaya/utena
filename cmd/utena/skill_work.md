# utena work: take, note, finish, create, assign, hand over

Work is items on the utena server: a goal holds tasks, a task can hold subtasks. `utena work ls` shows open goals and tasks as a tree; no ID, all filters optional: `-p PROJECT`, `--tag TAG` (repeatable), `--state open|ready|blocked|done|closed|all` (default `open`; `done` is done and waiting for its approver, which `work ls` shows as state `approval`), `--assignee me` (`--mine --state ready` is what you can take now). It prints at most 100 items: add `-p PROJECT` or `--tag TAG` (the brief names the project) so nothing is cut off. `utena work show ID` shows one item: notes, close reason, tasks.

## Do your task
1. `utena work take ID` claims the task you were given (an id in your brief or start message: use it; harmless if it is already yours); it prints `ID<TAB>TITLE`. `utena work ls --assignee me` lists what you hold. A bare `utena work take` works only for an agent started with `--tag`. Nothing printed or "nothing ready": end your turn. "not in a goal given to workspace WS" but `utena work show ID` says you hold it: go on.
2. `utena work show ID`: the notes say what to do and where.
3. Record progress: `utena work note ID 'one line'`. A note is one line: a newline is refused (exit 2). Split text into several notes; quote with `'\''`.
4. Finish: attach the document you made, `utena artifact new ID PATH`, then `utena work done ID --reason 'END LINE'`. The reason is a flag, one line, about 255 characters at most. Detail goes in notes. It is the end line your task's notes ask for (if they name none, a short outcome such as `DONE`); end your turn with the same line. With an approver the task waits (state `approval`): the approver runs `work approve ID`, or `work send-back ID --reason 'WHAT TO CHANGE'` and the task is yours again (`take` it; `work show ID` has the note). Approver `none`: done closes it. Open subtasks block it. A line in your pane is not enough: done is how whoever gave you the task learns you are finished.
5. Not done: never mark done. `utena work pause ID 'what is missing'`, then end your turn. Marking done releases whatever waits on the task.
6. Waiting for an outside event: `utena work wait ID 'WHAT' [--link LINK]` prints a wait id; the task stays blocked until that id is closed. One line, at most 255 characters. End your turn with one line (the wait id, what you asked): don't poll. A review a person must make is not a wait: attach the document and `work done`; they approve or send back.

## Create and split
- Goal: `utena work new 'TITLE' -p PROJECT`. Task: `utena work new 'TITLE' --parent GOAL [--approver PRINCIPAL|none] [--tag TAG]... [--after ID]...` (the approver is you unless set, only at creation; PRINCIPAL is `person:NAME`, `WS.NAME` or `me`; tasks go under the goal unless your brief says so; `--after` waits for that item; repeatable; change later with `utena work edit ID --after ID`, `utena work edit ID --no-after ID` or `utena work edit ID --title 'TEXT'`). Each prints the new id.
- Requirements go in notes.
- `utena work tag ID TAG` adds a tag (`--rm` removes).

## Hand out work
1. The goal must be given to a workspace first: `utena work assign GOAL WS.NAME`. Assigning a task of an ungiven goal fails ("ID is inside GOAL; give the goal"); `work take` fails "not in a goal given to workspace WS".
2. Then give the task to an agent of that workspace: `utena work assign TASK WS.NAME` (the agent must have been started with `utena agent new`; a bare pane is "not in workspace WS on the utena server"). A person: `utena work assign TASK person:NAME` (or `me`).
3. Refusals: "is not ready: it is a goal, not a task" (goals go to a workspace without NAME); "it waits for ID" (close or wait for that first); "its status is in_progress" (`utena work release ID` gives a task back or a goal back from its workspace).
4. Tell the agent its task id and where to read: the notes. See the agents skill for the message.
- Told to get agents to do tasks: start utena agents (`utena agent new`) and assign each its task. A subagent of your own tool (Agent/Task) is not a utena agent: nothing tracks it and a task can't be assigned to it.
- An agent sees only the goals given to its workspace; `utena work ls` says "showing only the goals given to workspace WS".

## Review
Approver: what waits for you is `utena work ls --approver me --state done`. Read the notes and the attached documents (`work show ID` lists them; `utena artifact get ID NAME`), then `work approve ID` or `work send-back ID --reason 'WHAT TO CHANGE'`. A decision for a person: a task with `--approver person:NAME`.

## Waiting for work
- Don't poll. `utena work watch` (optional `--state ready`, `-p PROJECT`, `--tag TAG`) prints items that appear or change and never ends; `utena work watch --once --state ready` exits 0 after the first event. It has no deadline: run it in the background with a time limit, and act when it exits:

    sh -c 'utena work watch --once --mine --state ready & w=$!; (sleep 600; kill $w 2>/dev/null) & s=$!; wait $w; r=$?; kill $s 2>/dev/null; exit $r'

  Exit 0: an event. Exit 5: nothing matched, or your kill after 600 s ("context canceled"): not an error, run it again. Exit 4: the server: say so, don't loop. Exit 2 repeats forever ("this agent has no tags": leave out `--mine`).

## Finishing a goal
- `utena work done GOAL` after its tasks are done; its approver approves. A task that is still open or held: `utena work close ID --force --reason 'WHY'` (a person, tasks only) cancels it.
- A goal stays given to its workspace after it closes: `utena work release GOAL` before the workspace is removed (Clean up in the agents skill).
- A pull request your task asks for is a draft (`gh pr create --draft`); leave marking it ready to whoever asked.

## Grants (only when the user asks)
The server refuses what you hold no grant for: exit 20, `utena: STEP: WHO may not ACTION RESOURCE: needs RESOURCE:SCOPE:ACTION`. Pass on a copy of a grant you hold with `utena grant new PRINCIPAL GRANT` (PRINCIPAL is `person:NAME`, `WS.NAME` or `me`; GRANT is `RESOURCE:SCOPE:ACTION`, the scope `all`, an ID, or `ID.*` for what is under it); it prints the id. `utena grant ls` lists them. `utena grant rm ID` takes back one you made, and its copies. A named approver's own `work:ID:approve` is not passed on.

## Move a goal (only when the user asks)
`utena work move ID -p PROJECT` moves a goal to another project.

## Failure modes
- `utena work done ID 'text'`: `exactly one ID is required`; the text is `--reason 'text'`. `work approve` exit 1: not marked done, or you are not its approver. `work close ID` is the older spelling of done.
- Exit 4 `context deadline exceeded`: retry once, then outside the sandbox; `rejected the token`: tell the user (`utena login` or `utena config set token`).
- Exit 3 on `utena work show ID`: wrong id (ids are like ut-abc.1; tasks are ut-abc.N, subtasks ut-abc.N.M).
