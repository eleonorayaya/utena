# Rules check: docs/roles/orchestrator.md

## Verdict

**CHANGES NEEDED**

Nothing in the document flatly breaks a rule. Two places misstate or understate a rule, one command is stated without being checked and doesn't match its spec, and several things are added that no rule says. Those need fixing, or the owner needs to accept them.

## Rules broken, understated or overstated

1. **Checking behaviour before stating it.** Rule: "Before stating how something behaves, especially Rex, check it. If you haven't checked, say so."
   - Where: "Starting a role", `utena-next send -s <session> -b <role> --wait '<message>'`.
   - `--wait` isn't a flag in `docs/tasks/001-send/spec.md`. Its synopsis is `utena-next send [-s SESSION] [-b PANE] [-S SERVER] [--for DURATION] TEXT`, and send waits by itself (the title only says "send --wait"). `utena-next` also doesn't exist yet: task 001 builds it, and it isn't on PATH here, so I couldn't run its help.
   - Fix: use the spec's real synopsis, or drop the flag, and say the command is only available once task 001 is merged. Until then the document should say what to do by hand. This also follows "plug the gaps by hand in the meantime".
   - For contrast, I ran `rex run --help`. `-s`, `--focus=false`, `--label` and `-c` all exist, so that command is fine.

2. **"The orchestrator drives and reviews" is understated.** Rule: "Implementer agents write the code; the orchestrator drives and reviews."
   - Where: step 5, "start the reviewer", and "What you don't do", which only says the orchestrator doesn't write code. Nothing says the orchestrator reviews the implementer's work itself. The document makes review a role's job.
   - Fix: either say the orchestrator also reads the PR and the review before merging, or check with the owner that the reviewer role replaces the rule and then change the rule.

3. **"The orchestrator watches every agent it starts" is understated, and "Don't read its screen or conversation" adds a ban.** Rule: "The orchestrator watches every agent it starts and approves its prompts." The Rex rule also says output is kept readable from scrollback.
   - Where: "Read the role's artifact and act on its verdict. Don't read its screen or conversation to find out the result." and "While roles run".
   - The document only says to answer prompts. It never says to watch. The ban on reading the screen is meant for finding the verdict, but as written it clashes with watching and with approving prompts, which needs the screen.
   - Fix: say the orchestrator watches every role it starts and approves its prompts. Limit the ban to "don't use the screen to find the verdict".

## Things added that no rule says

These aren't breaks, but `docs/rules.md` doesn't carry them. Either the owner accepts them or they come out.

- Step 2: the spec says "what's left out" and "what doesn't count". The rule says "what you want and what done looks like".
- Step 4: the implementer works in its own worktree, off `next`. The rules only say the implementer writes the code. (`docs/roles/implementer.md` has the worktree launch, so this is probably fine.)
- Step 5: a reviewer role and a loop of implementer and reviewer until it passes. No rule names a reviewer.
- Step 6: removing the worktree and branch. The rule says "clean up after it, including its Rex session", so this is probably what clean-up means.
- "Close each role's pane when its artifact is done." No rule says this.
- "Commit and push the artifacts to `next` as they're produced." No rule says to push to `next` directly. The standing go-ahead covers merging a finished task into `next`.
- Proposal review (step 1) happens before there's a task, but "Each task gets one Rex session" and the rule "Each task's roles live together in that task's Rex session" say nothing about where the requirements reviewer runs. The document also never says who creates the session.

## Result for each rule section

- **Keeping these docs:** Follows. The document says it only carries out `docs/rules.md`, but it adds the items above, so that claim is a bit overstated.
- **Go-ahead and approval:** Follows. "The standing go-ahead covers this loop" matches the rule and the sign-offs are in step 3. It doesn't mention that a narrow answer isn't approval, which isn't needed here.
- **Talking with the owner:** Doesn't apply.
- **Growing utena:** Follows. Proposal, review, and "only an accepted proposal goes further", the smallest next piece, and "stop and reconsider" are all there. It doesn't say the process uses utena as soon as possible and that gaps are plugged by hand; see item 1.
- **Artifacts:** Follows. Everything the roles produce is a file in the repo or on a PR.
- **Tasks and agents:** Mostly follows. Sign-offs, no implementation by the orchestrator, one session per task with panes labelled by role, the Sonnet and `tui` settings, the orchestrator answering prompts, and clean-up with the Rex session are all right. Items 2 and 3 are the understatements.
- **Code:** Doesn't apply to the orchestrator. It runs no `go` and builds nothing.
- **Writing things down:** Breaks the "check before stating" rule once; see item 1. The rest doesn't apply.
