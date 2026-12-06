# Requirements review: `docs/roles/orchestrator.md`

## Verdict

**ACCEPT SIMPLIFIED.** The role should exist, because the requirements name it ("The orchestrator drives them through utena"). The current text restates `docs/rules.md`, it depends on a command task 001 doesn't build, and it leaves out the steps that are hardest to carry out. The simplified version is at the end.

## Does it serve a requirement?

| Part | Requirement / need | Judgement |
| --- | --- | --- |
| The loop (steps 1 to 7) | "Support the task process in `docs/rules.md`" | **Mostly a copy of rules.md** ("Growing utena", "Tasks and agents"). The file says it only explains how to carry it out, but 1, 2, 3, 6 and 7 add nothing beyond what rules.md says. Two copies will drift. Keep only what rules.md doesn't say: the commands, and what to read from each role. |
| Starting a role (`rex run`) | Panes labelled by role, in one session per task | Real need, but unchecked (see assumptions). |
| `utena-next send ... --wait` | "Know when it has finished, is blocked or has failed" | Real need. This is the thing task 001 exists to build. Doesn't exist yet and is spelled differently from the spec (see assumptions). |
| Read the artifact, not the screen | Rules: everything goes into artifacts | Good, and it's the point of the role. It conflicts with "answer roles' prompts" (see below). |
| Close each role's pane when its artifact is done | None | **Drop.** Step 6 already removes the whole session, and rules.md has no such step. Closing early throws away the scrollback that the `"tui":"default"` setting exists to keep. If the owner wants panes closed sooner, that should come from a real problem, such as too many panes. |
| Commit and push artifacts to `next` as produced | None stated | Not in rules.md or the requirements. It also pushes unreviewed role output straight to `next`, while step 4 starts the implementer from `next`. Either it's wanted, in which case rules.md says so, or it's dropped. Needs a decision, not silent adoption. |
| "Keep work nobody asked for" under *What you don't do* | Rules: "Don't hold on to work nobody asked for" | Reads as a miswording of that rule. The sentence says the opposite of what's meant. Fix it or drop it. |
| "Start work the owner hasn't given a go-ahead for" | Rules: go-ahead section | Repeats a rule, but a short pointer is worth keeping since the orchestrator is the one most likely to break it. |

## What it does without need (nothing)

If the file isn't written, the orchestrator is whichever session happens to be running, working from rules.md and chat memory. The cost is real, since the commands (`rex run` flags, the launch messages, the `send` form) are exactly the kind of thing that breaks when reconstructed from memory, as the hand-written `rex events` pipelines did twice. So a short role file is justified. A full re-statement of the process isn't.

## Alternatives

- **Put the commands in rules.md** and drop the file. Rules.md is about process and conduct rather than command lines, and roles/ already holds a file per role, so a role file is the better place.
- **A Taskfile target or script** for "start a role in a session". That would turn the long `rex run` line into a command that can be tested. This is deferred, not rejected: add it when the line has gone wrong more than once.
- **Do nothing and keep it in chat.** Rejected above.

## Assumptions that haven't been checked

1. **`utena-next` doesn't exist.** It isn't on PATH, and task 001 has only a spec. The file presents it as the way to do the job, so until task 001 merges the orchestrator can't follow it. Rules.md already says to "plug the gaps by hand in the meantime", but this file doesn't say what the by-hand version is.
2. **`--wait` isn't in the spec.** The synopsis in `docs/tasks/001-send/spec.md` is `utena-next send [-s] [-b] [-S] [--for DURATION] TEXT`. It always waits, and has no `--wait` flag. The command in orchestrator.md would fail with exit 2 as soon as it was built. One of the two documents has to change, and it should be decided by the task, not copied by this file.
3. **The exit codes are not mentioned.** The orchestrator acts on `send`'s result (0, 6, 7, 3, 4, 5, 2), but the file doesn't say what to do for each. In particular, exit 5 and exit 6 need a response (see next point).
4. **Answering prompts versus not reading the screen.** "Answer roles' prompts and unblock them yourself" needs the orchestrator to see what the prompt is. `send` prints `kind` and `msg` for `blocked`, which may be enough, but then it needs a way to answer (`rex send-key`?). The file doesn't give one, and the same file says not to read the screen. Spec 001 itself says it hasn't verified that Claude reports `blocked` for a permission prompt.
5. **`rex run` behaviour.** I checked `rex run --help`. Without `--split` it opens a **new window**, not a pane in the existing one, so "a pane in it" isn't what the command does. Using `-b <anchor>` and `--split` would. The help doesn't say whether `-s <session>` creates a missing session. The file doesn't say who creates the session. That should be checked before the file states it.
6. **Duplicated settings.** `--model sonnet` and `--settings '{"tui":"default"}'` are already in rules.md. Two copies will disagree the next time one changes.
7. **Worktree, PR and merge mechanics.** Steps 4 to 6 say "in its own worktree, off `next`", "when there's a PR" and "merge", but not who creates the worktree or the branch, who opens the PR, or who merges. The PR is the part that matters: reviewer input comes from a PR, and nothing says the implementer opens it. Cleanup of the "Rex session, worktree and branch" has no commands either.
8. **No limit on the loops.** Steps 3 and 5 repeat "until both sign off" and "blocked, then again". With no limit on rounds, and no point at which to stop and reconsider, they can run indefinitely. Rules.md says to stop and reconsider when something unexpected happens, so a round limit (or just that pointer) fits.
9. **"Run that in the background, so you're told when it returns"** assumes the harness notifies the orchestrator when a background command ends. That's true of this harness, but it isn't a property of the role.

## Simplified version

Keep the file to what only it can say:

1. One line pointing at `docs/rules.md` for the process, with the step list cut down to the order of roles (proposal, spec, sign-offs, build, review, merge) and no explanation.
2. Starting a role: the `rex run` command, **checked** against Rex (new window versus split, session creation), without the model and settings flags repeated. Say "as in rules.md".
3. Giving it work: the launch message, and the `send` command **as built**. Until task 001 is merged, say that it is done by hand and name the by-hand method, or say the role is not yet usable.
4. What to do with each result: read the artifact, act on its verdict. A short table of `send` exit codes to actions, added once task 001 fixes them.
5. Drop: closing panes, the commit-and-push line (or move it to rules.md after a decision), the "keep work nobody asked for" line, and the repeated go-ahead text beyond a pointer.

## Questions to answer before it's reconsidered

1. Does `send` take `--wait` or not? Which document changes?
2. What does the orchestrator do between now and the merge of task 001?
3. How does it answer a `blocked` agent without reading its screen?
4. Does `rex run -s X` create the session, and how do the role panes land in one window rather than one window each?
5. Who opens the PR, and who merges and removes the worktree and branch?
6. Is pushing artifacts straight to `next` wanted? If so, add it to rules.md.
