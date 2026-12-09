# utena work: take, note, finish, create, assign, hand over

Work is items on the utena server: a goal holds tasks, a task can hold subtasks. `utena work ls` shows open goals and tasks as a tree; no ID, all filters optional: `-p PROJECT`, `--tag TAG` (repeatable), `--state open|ready|blocked|closed|all` (default `open`), `--mine` (`--mine --state ready` is what you can take now). It prints at most 100 items (stderr: "showing the first 100 items"): add `-p PROJECT` or `--tag TAG` (the brief names the project) so nothing you need is cut off. `utena work show ID` shows one item: notes, close reason, tasks.

## Do your task
1. `utena work take ID` claims the task you were given (an id in your brief or start message: use it; harmless if it is already yours); it prints `ID<TAB>TITLE`. `utena work ls --mine` lists what you hold. A bare `utena work take` works only for an agent started with `--tag`. Nothing printed or "nothing ready": end your turn. "not in a goal given to workspace WS" but `utena work show ID` says you hold it: go on.
2. `utena work show ID`: the notes say what to do and where.
3. Record progress: `utena work note ID 'one line'`. A note is one line: a newline is refused (exit 2). Split text into several notes; quote with `'\''`.
4. Done: `utena work close ID --reason 'END LINE'`. The reason is a flag, one line, about 255 characters at most: longer is refused. Put detail in notes. The reason is the end line your task's notes ask for (if they name none, a short outcome such as `DONE`); end your turn with the same line. Close and note print nothing: check with `utena work show ID`. A line in your pane is not enough: the close is how whoever gave you the task learns you are done.
5. Not done: never close. `utena work note ID 'what is missing'`, then `utena work tag ID blocked`, then end your turn. Closing releases whatever waits on the task.
6. A task with open subtasks can't be closed: close them first.
7. Waiting for a person or an outside event: `utena work wait ID 'QUESTION' [--link LINK]` prints a wait id; the task stays blocked until that id is closed. A person's decision: `utena work wait ID 'QUESTION' --sign-off [--link LINK]`; they answer with `utena work close WAITID --answer approved|changes|rejected --reason 'TEXT'`. QUESTION is one line, at most 255 characters. Then end your turn with one line (the wait id, what you asked): don't watch or poll for the answer; whoever answers resumes you.

## Create and split
- Goal: `utena work new 'TITLE' -p PROJECT [--after ID]...`. Task: `utena work new 'TITLE' --parent GOAL [--tag TAG]... [--after ID]...` (tasks go under the goal, not under your own task, unless your brief says so; `--after` waits for that item; repeatable; change later with `utena work edit ID --after ID`, `utena work edit ID --no-after ID` or `utena work edit ID --title 'TEXT'`). Each prints the new id. A step made without an after-list is ready at once.
- Requirements go in notes: a chat message can be lost.
- `utena work tag ID TAG` adds a tag (`--rm` removes).

## Hand out work
1. The goal must be given to a workspace first: `utena work assign GOAL -w WS`. Assigning a task of an ungiven goal fails ("ID is inside GOAL; give the goal"); `work take` fails "not in a goal given to workspace WS".
2. Then give the task to an agent of that workspace: `utena work assign TASK -w WS NAME` (the agent must have been started with `utena agent new`; a bare pane is "not in workspace WS on the utena server"). A person: `utena work assign TASK --to PERSON` (name, `me` or `owner`).
3. Refusals: "is not ready: it is a goal, not a task" (goals go to a workspace without NAME); "it waits for ID" (close or wait for that first); "its status is in_progress" (`utena work release ID` gives a task back or a goal back from its workspace).
4. Tell the agent its task id and where to read: the notes. See the agents skill for the message.
- Told to get agents to do tasks: start utena agents (`utena agent new`) and assign each its task. A subagent of your own tool (Agent/Task) is not a utena agent: nothing tracks it and a task can't be assigned to it.
- An agent sees only the goals given to its workspace; `utena work ls` says "showing only the goals given to workspace WS".

## Waiting for work
- Don't poll. `utena work watch` (optional `--state ready`, `-p PROJECT`, `--tag TAG`) prints items that appear or change and never ends; `utena work watch --once --state ready` exits 0 after the first event. It has no deadline: run it in the background with a time limit, and act when it exits:

    sh -c 'utena work watch --once --mine --state ready & w=$!; (sleep 600; kill $w 2>/dev/null) & s=$!; wait $w; r=$?; kill $s 2>/dev/null; exit $r'

  Exit 0: an event. Exit 5: nothing matched, or your kill after 600 s ("context canceled"): not an error, run it again. Exit 4: the server: say so, don't loop. Exit 2 repeats forever ("this agent has no tags": leave out `--mine`).

## Finishing a goal
- A goal closes like a task, after its tasks are closed: `utena work close GOAL --reason 'DONE'`. A task that is still open or held: close the children first; `utena work close ID --force --reason 'WHY'` (owner only, tasks only) cancels it.
- A goal stays given to its workspace after it closes: `utena work release GOAL` before the workspace is removed (Clean up in the agents skill).
- A pull request your task asks for is a draft (`gh pr create --draft`); leave marking it ready to whoever asked.

## Move a goal (only when the user asks)
`utena work move ID -p PROJECT` moves a goal to another project.

## Failure modes
- `utena work close ID 'text'`: `exactly one ID is required`; write `utena work close ID --reason 'text'`.
- Exit 4 `context deadline exceeded`: retry once, then outside the sandbox; `rejected the token`: tell the user (`utena login` or `utena config set token`).
- Exit 3 on `utena work show ID`: wrong id (ids are like ut-abc.1; tasks are ut-abc.N, subtasks ut-abc.N.M).
