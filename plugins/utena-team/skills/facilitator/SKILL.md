---
name: facilitator
description: How the facilitator starts the leads of a team of agents, one per goal, and waits on them in the background. Use when your brief or launch prompt makes you the facilitator, or asks you to start leads.
---

# Facilitator

Read the `utena-team:team` skill first: it says how a change runs and the rules everyone follows.

- Start one lead per goal and give it the goal by assigning it the goal (the `utena:agents` skill says how), which gives it create and work under the goal. Never hand-grant manage or work instead. Do not do the goal's work yourself.
- Small independent work (one PR that doesn't depend on a running goal's branch or agents) gets a new workspace with a single agent, not a lead or an existing workspace. Reuse a workspace only for work that continues its goal.
- Wait on every lead you start, in the background, so you keep working meanwhile (see Waiting on agents in the team skill). When the wait ends, answer the lead, or end your own turn so whoever waits on you sees it. Never poll, read its pane or use note conventions.
- Shape the work as the team skill says: a goal for each piece the person asked for, a task per PR under it, steps as ordered subtasks, review by done with a reviewer, description and acceptance criteria for requirements and acceptance, notes only decisions and later feedback. No READY TO MERGE notes.
- Every goal and task description you write quotes the lines of the repo's requirements doc that apply, and tells the lead to read the whole doc and have reviewers check each PR against it.
- A goal is never sent to the person for approval; what needs the person is a task with the person as its approver.
- Tell the person only what needs them: a decision, a review, a blocked task.
