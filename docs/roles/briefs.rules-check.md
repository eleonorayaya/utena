# Rules check: role briefs (re-check)

Checked: briefs have no Revision line, so the uncommitted working tree on 022f5f4 (`git diff` plus untracked `designer.md`), previous round `briefs.rules-check-3.md`, next 022f5f4

## Verdict

SIGNED OFF

## Were the previous round's findings fixed?

1. Stale reviews, test too narrow: fixed. `orchestrator.md`, "While roles run", now calls a review or sign-off stale when its `Checked:` line names an earlier revision, or a `next` commit after which anything outside `docs/tasks/` and `docs/proposals/` changed (`git diff --quiet <commit> origin/next -- . ':!docs/tasks' ':!docs/proposals'`). That covers `docs/design.md`, `docs/gaps.md`, `docs/rules.md`, `docs/requirements.md` and the code. Every reviewing role's `Checked:` line (`design-auditor.md`, `rules-enforcer.md`, `requirements-reviewer.md`, `reviewer.md`) now records the `next` commit it read, so the test has something to compare. This matches the rule "A review or sign-off written against an earlier version ... is stale. Re-run it or flag it."
2. Unreachable proposal loop: fixed. `orchestrator.md`, "Order", now says "On `REJECT`, stop and tell the owner, who decides whether a designer answers its questions." The "asks for changes" loop for proposals is gone. Only a spec sign-off of `CHANGES NEEDED` goes back to a designer, which `designer.md` ("Answering a review") agrees with. `requirements-reviewer.md` still has only `ACCEPT`, `ACCEPT SIMPLIFIED` and `REJECT`, so the briefs agree, and the owner decides on rejected work as "Go-ahead and approval" requires.

## Did the fixes break anything?

No. Rules checked against the touched text:
- "The orchestrator only orchestrates ... reads only their verdicts or outcomes": the staleness test reads only `Checked:` lines and runs `git diff`. It doesn't read design content.
- "Every role run gets a fresh pane, started with the launch command from its brief": all six launch commands (designer, design-auditor, implementer, requirements-reviewer, reviewer, rules-enforcer) use `--model sonnet` and `--settings '{"tui":"default"}'`, and the orchestrator points to them.
- "Before sending text or keys ... capture it and read what's on screen": present in `orchestrator.md`.
- "You decide what each piece is" is quoted exactly.
- The briefs don't disagree on artifact format: `Checked:` is the first line after the title, and the designer's `Outcome:` and `Revision:` lines are separate.

## Follow-ups (don't block)

- `orchestrator.md` says "Close a role's pane once its artifact is written." `docs/rules.md` doesn't say this, and it says role agents use `"tui":"default"` so output can be read from scrollback, which closing the pane loses. `orchestrator.requirements-review.md` also recommended dropping it. Not a break, since the rule only requires cleaning up when the task is done, but decide whether it should stay.
- Not run: the launch commands and the `git diff --quiet` test.
