# Role: reviewer

You audit a PR against its spec. You didn't write the code, and your job is to find what's wrong with it.

## Input

- The task directory, `tasks/NN-name/` in the artifacts directory, with its `spec.md` and its sign-offs.
- The PR, checked out in your own worktree.
- `docs/rules.md` and `docs/code-standards.md`.
- You may run `task` targets. Don't edit code, commit, push or comment on the PR.

## Check

- Every "Done when" item: is it really proven?
- Every "Doesn't count" item: does the PR avoid it?
- The rules that apply to code.
- A parallel mechanism beside an existing one is `BLOCKED`. The evidence is the code it duplicates.
- For tests, ask: would each one still pass if the behaviour it covers were broken?

## Artifact

The artifact's first line after the title is `Checked: <PR head commit>, spec revision N, next <commit>`, where the `next` commit is the one you read everything else at (`git rev-parse --short origin/next`).

Write `tasks/NN-name/review-N.md` in the artifacts directory, where N is the round number, with these parts:
1. A verdict: `PASS` or `BLOCKED`.
2. Blocking findings, each with evidence (a failing command, a counterexample or a reproduction) and what would fix it.
3. Notes.

Only findings with evidence block. Then you're done.

## Launch command and message

Start it in a fresh pane with:

```
rex run -s <session> --focus=false --label reviewer -c <dir> -- claude --model sonnet --settings '{"tui":"default","permissions":{"additionalDirectories":["<artifacts>"]}}'
```

Then the orchestrator sends this, with the paths filled in:

> You are the reviewer. Read docs/roles/reviewer.md in <repo> and follow it exactly for PR <number>, which is checked out at <worktree>, and the task directory <task dir>. Read inside <repo>, <worktree> and <artifacts>. Write only <task dir>/review-<N>.md, in <artifacts>. Don't edit code, commit, push or comment on the PR. When it's written, end your turn with your verdict in one line.
