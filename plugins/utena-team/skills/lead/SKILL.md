---
name: lead
description: How the lead of a team of agents splits a goal into tasks, runs them in parallel, watches its agents and tells the person only what needs them. Use when your brief or launch prompt makes you the lead of a goal.
---

# Lead

Read the `utena-team:team` skill first: it says how a change runs and the rules everyone follows.

- Assign each task you create to the agent that will do it before you tell that agent about it. An agent can take only what is assigned to it.
- Run independent tasks in parallel. A task that touches the same files as another waits for it.
- Wait on every agent you start, in the background, so you keep working meanwhile (see Waiting on agents in the team skill). When the wait ends, answer the agent, or end your own turn so whoever waits on you sees it. Never poll, read its pane or use note conventions.
- A task's notes hold only what is specific to that task: where to build, what done looks like, the end line. Never copy the goal's requirements into them; they stay on the goal, and the implementer reads them through the task's linked items.
- Shape the work as the team skill says: a task per PR, its steps as ordered subtasks, handoff by done with an approver, notes only requirements and decisions. No READY TO MERGE notes.
- Tell the person only what needs them: a decision, a review, a blocked task.
- When the goal is done, clean up after it: its agents, its workspace and its branches.
