# Spec: agent scope across workspaces (G7)

## Need

A lead assigns each task straight to an agent in another workspace and keeps the goal. `work ls` for an agent whose workspace holds no goal prints `utena: work ls: no goals are given to workspace WS` and nothing else, for every form, so a reviewer cannot list what awaits it. listWork (internal/assignment/service_work.go) returns NoGoals before any bd call when the workspace has no goals; with goals, ListScoped (internal/work/items.go) keeps only InScope ids, so a task from another goal is dropped the same way.

## Build

### 1. Scope rule (G7)

An agent caller's scope is, as now, the goals given to its workspace (id equals GOAL or begins with `GOAL.`), plus the **reach** of the caller: every task whose assignee is the caller, or whose approver is the caller (the effective approver of W5), in any goal. The goal that a reach task belongs to is **readable context**: it is listed as a row (never as a task to take) so the tree prints the task under it.

Reach is by the caller's own principal WS.NAME, not by workspace: another agent of the same workspace does not see it.

This is the same idea G7 already states for `show`, `note`, `tag` and `close` ("only ls and take are scoped"): the change widens only ls. `take` is unchanged (it already lets the holder take a task assigned to it, Take in service_work.go, heldByCaller); show, brief, goal show, sibling-task show stay unscoped.

### 2. Which `ls` forms change

All scoped forms (G7 lists them: plain, `--state all|closed|ready|blocked`, `--approver`, `--state done`, `--tag`, `-p`) return goals' items **union** reach items, each form's own filter applied to both (ready = ready tasks; `--approver me --state done` = marked tasks awaiting the caller; and so on). Unchanged: `--mine` alone and `--assignee P` (already unscoped), the owner and no-agent callers, and `--mine --state ready` (the tasks the caller could take: its workspace's goals, now plus tasks assigned to it that are ready).

Reading reach: two extra bd reads per call, not per project: `list --json --limit 0 --assignee WHO` and `list --json --limit 0 -l utena:approver:WHO` (the label of WorkCreated; same label that filterLabels uses for `--approver`; **unchecked on bd: confirm the exact flags/label when building**), with `--all` as the form needs, then the form's own post-filters (DropMarked, DropClosed, tags, `-p`). `--state ready` and `blocked` keep their own calls and add reach items from the same two reads (a ready task assigned to the caller is open, so it appears in the assignee read; check with bd ready/blocked semantics when building). Parent goals: one `show` per distinct parent not already listed, only for the plain list, `--state all` and `closed` (the tree forms); the flat ready/blocked/approver forms list tasks only. Results are merged by id, the 100 cap and order are the existing ones, goal items first.

`no_goals`: true (and the existing stderr line, exit 0) only when the workspace has no goals **and** the reach is empty. The line `showing only the goals given to workspace WS` becomes `utena: work ls: showing the goals given to workspace WS and the tasks held by or awaiting approval of WS.NAME`.

Error text: no new error. A reach task that is not found is not an error (it is skipped).

## Out of scope

- Scoping show/brief/note and the rest, which already work.
- Changing take, assign, or what goals a workspace holds.
- Any new grant action, flag, route, exit code or env var; the one changed output is the stderr line of work ls.
- The approver note permission, docs and skills: another task.

## Acceptance

1. An agent with no goals in its workspace, holding task T of another workspace's goal G: `work ls` lists G and T (T indented under G); `--state ready` lists T while ready; `--mine --state ready` lists T; stderr is the new line; no `no goals` line.
2. The same agent as approver of T (marked done): `work ls --approver me --state done` lists T; plain `ls` shows T and G.
3. Another agent of the same workspace does not see T. A task of G that is neither held nor approved by the caller is not listed. `--tag`, `-p` and the 100 cap still apply.
4. An agent with neither goals nor reach gets the old `no goals are given to workspace WS` line and `{"items":[],"no_goals":true,...}` in JSON; the owner's lists are unchanged.

## Tests to add

- internal/work/scope_test.go: ListScoped/ListOpenScoped with empty Goals and a reach, using the existing fake bd.
- internal/assignment/work_test.go: ListWork as an agent with no goals and reach (acceptance 1-4).
