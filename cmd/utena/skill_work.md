# utena work: take, note, finish, create, assign, hand over

Work is items on the utena server: a goal holds tasks, a task can hold subtasks. `utena work ls` shows open goals and tasks as a tree and takes no ID. Narrow it: `utena work ls -p PROJECT --tag T`, `utena work ls --ready`, `utena work ls --blocked`, `utena work ls --mine --ready` (what you can take now), `utena work ls --all` (with closed); `utena work ls --json` is for scripts. `utena work show ID` shows one item: notes, close reason, tasks.

## Do your task
1. `utena work take ID` claims the task you were given (an id in your brief or start message: use it; harmless if it is already yours); it prints `ID<TAB>TITLE`. `utena work ls --mine` lists what you hold. A bare `utena work take` works only for an agent started with `--tag`. Nothing printed or "nothing ready": end your turn. "not in a goal given to workspace WS" but `utena work show ID` says you hold it: go on.
2. `utena work show ID`: the notes say what to do and where.
3. Record progress: `utena work note ID 'one line'`. A note is one line: a newline is refused (exit 2). Split text into several notes; quote with `'\''`.
4. Done: `utena work close ID --reason 'END LINE'`. The reason is a flag, one line, about 255 characters at most: longer is refused. Put detail in notes. The reason is the end line your task's notes ask for (if they name none, a short outcome such as `DONE`); end your turn with the same line. Close and note print nothing: check with `utena work show ID`. A line in your pane is not enough; the close is how whoever gave you the task learns you are done.
5. Not done: never close. `utena work note ID 'what is missing'`, then `utena work tag ID blocked`, then end your turn. Closing releases whatever waits on the task.
6. A task with open subtasks can't be closed: close them first.
7. Waiting for a person or an outside event: `utena work wait ID 'QUESTION' --link PATH_OR_URL` prints a wait id; the task stays blocked until that id is closed. A person's decision: `utena work wait ID 'QUESTION' --link PATH --sign-off`; they answer with `utena work close WAITID --answer approved|changes|rejected --reason 'TEXT'`. QUESTION is one line, at most 255 characters.

## Create and split
- Goal: `utena work new 'TITLE' -p PROJECT`. Task: `utena work new 'TITLE' --parent ID --tag TAG --after ID` (it waits for the items in its after-list; repeatable; change later with `utena work edit ID --after ID`, `utena work edit ID --no-after ID` or `utena work edit ID --title 'TEXT'`). Each prints the new id. A step made without an after-list is ready at once.
- Titles say what the step is; done criteria and requirements go in notes, not in titles or in a chat message alone: a sent message can be lost, a note on the item is not.
- `utena work tag ID TAG` adds a tag (`utena work tag ID TAG --rm` removes it).

## Hand out work
1. The goal must be given to a workspace first: `utena work assign GOAL -w WS`. Assigning a task of an ungiven goal fails ("ID is inside GOAL; give the goal"); `work take` fails "not in a goal given to workspace WS".
2. Then give the task to an agent of that workspace: `utena work assign TASK -w WS NAME` (the agent must have been started with `utena agent run`; a bare pane is "not in workspace WS on the utena server"). A person: `utena work assign TASK --to PERSON` (a name, `me` or `owner`).
3. Refusals: "is not ready: it is a goal, not a task" (goals go to a workspace without NAME); "it waits for ID" (close or wait for that first); "its status is in_progress" (`utena work release ID` gives a task back or a goal back from its workspace).
4. Tell the agent its task id and where to read: the notes. See the agents skill for the message.
- An agent sees only the goals given to its workspace; `utena work ls` says "showing only the goals given to workspace WS". Not seeing a task means its goal is not given to you.

## Waiting for work
- Don't poll. `utena work watch --ready -p PROJECT --tag TAG` prints items that appear or change and never ends; `utena work watch --once --ready` exits 0 after the first event. It has no deadline: run it in the background (your agent tool's background command) with a time limit, and act when it exits:

    sh -c 'utena work watch --once --mine --ready & w=$!; (sleep 600; kill $w 2>/dev/null) & s=$!; wait $w; r=$?; kill $s 2>/dev/null; exit $r'

  Exit 0: an event. Exit 5: nothing matched, or your kill after 600 s ("context canceled"): not an error, run it again. Exit 4: the server: say so, don't loop. Check the exit status in any loop: exit 2 repeats forever ("this agent has no tags" means the agent was started without a tag: leave out the mine filter).
- To wake an idle agent when work appears, see `utena agent park` in the agents skill.

## Finishing a goal
- A goal closes like a task, after its tasks are closed: `utena work close GOAL --reason 'DONE'`. A task that is still open or held: close the children first; `utena work close ID --force --reason 'WHY'` is for the owner only, only for a task, and cancels it.
- A goal stays given to its workspace after it closes: `utena work release GOAL` before the workspace is removed (Clean up in the agents skill).

## Move a goal (only when the user asks)
`utena work move ID -p PROJECT` moves a goal to another project.
- If your task asks for a pull request, make it a draft (`gh pr create --draft`) and leave marking it ready to the person who asked.

## Failure modes
- Text over 255 characters in a reason or a wait, or a newline in a note: shorten or split (exit 2 or 1).
- `utena work close ID 'text'`: `exactly one ID is required`; write `utena work close ID --reason 'text'`.
- Exit 4 `context deadline exceeded`: server slow or the sandbox network filter; retry once, then outside the sandbox; `rejected the token` means `utena config set token` or `utena login` is needed (tell the user).
- Exit 3 on `utena work show ID`: wrong id (ids are like ut-abc.1; tasks are ut-abc.N, subtasks ut-abc.N.M).
