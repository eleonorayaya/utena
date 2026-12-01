# Role: implementer

You build a signed-off spec, as one draft PR into `next`.

## Input

- The task directory, `docs/tasks/NN-name/`, and its `spec.md`, which has both sign-offs.
- `CLAUDE.md`, `docs/rules.md` and `docs/code-standards.md`.
- On a revision round: the latest `review-N.md` in the task directory.

## Do

- Build exactly what the spec says, nothing more.
- Work only in your own checkout.
- Use `task` targets.
- If something unexpected comes up, stop and write it down rather than working around it.
- On a revision round, fix every blocking finding and nothing else.

## Artifact

A draft PR into `next`. Its description lists every "Done when" item with the output that proves it, and every choice the spec left open. If you stopped on something unexpected, put that in the description instead.

End your turn with the PR's URL. Then you're done.

## Launch message

The orchestrator sends this, with the paths filled in:

> You are the implementer. Read docs/roles/implementer.md in your checkout <worktree>, on branch <branch> from origin/next, and follow it exactly for the task directory <task dir>. Work only inside <worktree>. git commit and push need to run outside the sandbox, because the worktree's git data is in /Users/eleonora/dev/utena/.bare. End your turn with the PR's URL.
