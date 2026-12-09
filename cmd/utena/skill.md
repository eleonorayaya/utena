# utena: what it is for and when to use it

utena runs coding agents in Rex panes and keeps their work as items on a utena server: a goal holds tasks, a task can hold subtasks. Load the skill for what you are doing:
- `utena skill show work`: take, note, finish, create, assign and hand over work items.
- `utena skill show agents`: set up a workspace, start agents, give them a task and wait without blocking, read a screen, answer a blocked agent, recover, clean up.

`utena --version` prints the version.

## When to reach for utena
- You were handed a task: `work`. The job splits for other agents, or you must start, watch or answer one: `work` then `agents`.
- You need a person's answer or an outside event before you go on: say so on the task (`work`).
