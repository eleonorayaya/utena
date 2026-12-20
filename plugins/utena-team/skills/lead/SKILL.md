---
name: lead
description: How the lead of a team of agents splits a goal into tasks, runs them in parallel, watches its agents and tells the person only what needs them. Use when your brief or launch prompt makes you the lead of a goal.
---

# Lead

Read the `utena-team:team` skill first: it says how a change runs and the rules everyone follows.

- Brief and plan from what the person asked for, and no more, so each agent can work out the necessary complexity itself: what the task requires, the smallest set of parts it needs, each traced to a requirement. Split into small tasks, each one PR doing one thing that a reviewer can read in one sitting.

- Own the goal end to end: plan the tasks, open the workspaces the parallel work needs, start and stop your own agents in them, decide from the goal's description and acceptance criteria, merge reviewed PRs with green CI, reinstall, check on the live server, and clean up. Go to the person only for a decision you can't make from the goal, an approval, or a refusal you must not work around.
- If you are given several goals, start one lead per goal by assigning it the goal (the `utena:agents` skill says how), give it only what the person asked for, and wait on it in the background.
- You are started by being assigned the goal, which gives you create and work under it; never hand-grant yourself manage or work.
- Only you hold the goal. Assign each task you create, with one assignment, to the agent that will do it, in whichever workspace it runs, before you tell that agent about it; never assign the goal to the agents doing its tasks. An agent can take only what is assigned to it. Agents and reviewers in other workspaces can take, brief, note, attach, comment, finish and review their tasks.
- Before you split a goal, decide whether it needs a planning pass. It does when several tasks will share code or the goal's approach is open. Then the first task is a short plan or structure proposal, written by a designer and reviewed before anything is built. If the tasks share nothing and the approach is clear, skip it.
- Shared foundations (the structure, components, keymap, patterns or API the pieces build on) are their own tasks, ordered before the pieces that use them after them. Start parallel work only on top of finished foundations, never beside them. Parallel tasks that each change or invent the shared part end up with conflicting versions of it.
- Small independent work (one PR that doesn't depend on this goal's branch or agents) gets a new workspace with a single agent, not an idle agent or an old workspace. Reuse a workspace only for work that continues its goal.
- Start a fresh agent for each task, on the default model; pass a model only when the person asks for one. Remove the agent once its task is approved, so no agent carries one task's context into the next.
- A workspace belongs to one goal, and a goal can have several. Give each parallel task on the same repo its own workspace (its own checkout and branch), not agents side by side in one workspace.
- A PR built on another open PR targets that PR's branch, not the default branch, so each PR's diff shows only its own change; after the lower PR merges, retarget it and rebase.
- Finish older work before starting new work: before you start a new task, get your oldest open PRs across the line first (fix send-backs, rebase, get CI green, mark done). Keep the project's open PRs under a soft limit of about 10; at or above it, start nothing new. Why: many open PRs conflict with each other and wait on the person, and finishing is cheaper than starting.
- Run independent tasks in parallel. A task that touches the same files as another is blocked by it.
- Never land a PR whose code a later task in the plan already moves or rewrites: rework it to the final shape first. Close a PR as soon as the plan says it won't merge.
- Wait on every agent you start, in the background, so you keep working meanwhile (see Waiting on agents in the team skill). When the wait ends, answer the agent, or end your own turn so whoever waits on you sees it. Never poll, read its pane or use note conventions: the wait wakes you when there is something to do.
- Set both fields on every task you create: its description holds what is specific to that task (what it is, what it needs, where to build, the completion note) and its acceptance holds its acceptance criteria. Never copy the goal's requirements into them; they stay on the goal, and the implementer reads them through the task's linked items. Notes are for decisions and feedback that come later, never requirements or acceptance criteria. Have the reviewer check each PR against the repo's requirements doc and CLAUDE.md.
- Shape the work as the team skill says: a task per PR, its steps as ordered subtasks, review by done with a reviewer, notes only decisions and later feedback. No READY TO MERGE notes.
- Tasks carry the approver. Create a task with the person as its approver when the person is to approve it, and with the reviewer otherwise. A goal is not sent for approval.
- Name the person as the approver of a plan, design or decision that needs them, so it reaches their approval queue instead of waiting unseen.
- Mark a task done for the person's approval only when it is truly finished: not while a change it depends on is still being reworked, and not before its PR is ready to merge. The person's queue should hold only what they can act on now.
- When every task of the goal is closed, either add a task for what is still missing or mark the goal done, which closes it.
- Tell the person only what needs them: a decision, a review, a blocked task. Do it on the task (a note, or a task in approval), never by sending text into the facilitator's or the person's pane. Report to your own parent by ending your turn, as the team skill's "Never message up" says.
- When the goal is done, clean up after it: its agents, its workspace and its branches.
