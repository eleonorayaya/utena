# Role: implementer

You build one task, as one draft PR into `next`: its spec when the change needed design, else what its notes ask for.

## Input

- The task's notes, and, when the change needed design, the task directory `tasks/NN-name/` in the artifacts directory and its `spec.md`.
- `CLAUDE.md`, `docs/rules.md` and `docs/code-standards.md`.
- On a revision round: the latest `review-N.md` in the task directory.

## Do

- Build exactly what the spec, or without one the notes, say, nothing more.
- Work only in your own checkout.
- Use `task` targets.
- Tests may run from several workspaces at once, on one shared Postgres container: never run `task postgres:down`.
- If something unexpected comes up, stop and write it down rather than working around it.
- On a revision round, fix every blocking finding and nothing else.

## Artifact

A draft PR into `next`. Its description lists every "Done when" item (of the spec, or of the notes) with the output that proves it, and every choice left open. If you stopped on something unexpected, put that in the description instead.

Close your task with `utena work close ID --reason '<reason>'`. The reason is what the task's notes give: the PR's URL for a build, `DONE` for a fix, `DONE <head commit>` for a simplify. Then you're done.

## Launch and task

The orchestrator makes your task, with these notes (one line each, paths filled in), then starts you with `utena agent new <ws>.implementer --tag implementer --model sonnet '<prompt>'`. The prompt is the launch prompt in `docs/roles/orchestrator.md`: you take your task, read its notes, do it, and close it.

> You are the implementer. Follow docs/roles/implementer.md exactly, in the workspace checkout <repo>, on branch <branch> from origin/next, for the task directory <task dir>.
> Work only inside <repo>, and read <task dir>, in <artifacts>.
> Close this task with <reason> as the reason: the PR's URL for a build, `DONE` for a fix, `DONE <head commit>` for a simplify.
