# Rules

How we work: process, collaboration and conduct. What utena does and how it's built is in `docs/requirements.md`. Code style is in `docs/code-standards.md`.

## Keeping these docs

- When we settle on a rule, write it here. Product requirements go in `docs/requirements.md`.
- Keep bullets brief but long enough to be clear.

## Go-ahead and approval

- Owner decisions don't block work. This covers every rule that asks for the owner's decision or approval, such as approving a `docs/requirements.md` change or adding a package outside the standard library: while the owner can't answer, they're handled the same way. It doesn't cover a go-ahead. "Only create or change files after an explicit go-ahead for that specific work", "Undoing your own change needs a go-ahead too" and the rule on tentative remarks still stand: a go-ahead is permission to start, not a decision to make and log. If the work can go on with the decision deferred, defer it. Otherwise, if the choice is reversible, make the best choice you can, follow it, and log it in the owner list (`owner-review.md` in the artifacts directory) with what was chosen, why, and how to undo it. Only an irreversible or outward-publishing choice waits for the owner, and the work around it goes on.
- Only create or change files after an explicit go-ahead for that specific work. An answer to a narrow question isn't approval of a plan.
- Standing go-ahead for building utena: pick the next smallest useful goal, write a short spec saying what you want and what done looks like, run the agent roles in a new session to implement and review it, merge it into `next`, and repeat. You decide what each goal is. Each spec still needs the sign-offs under "Tasks and agents" before it goes to an implementer.
- "Assume everything I don't disagree with is agreed" was set for the section-by-section review of the code standards, where the owner had seen each section. It isn't a go-ahead for work the owner hasn't seen.
- Generally, don't add a package outside the standard library without talking it through with the owner first. The approved list is in `docs/requirements.md`. If the owner can't answer, see "Owner decisions don't block work": adding a package is reversible, so it's chosen and logged.
- Don't hold on to work nobody asked for.
- A tentative remark from the owner ("it seems like we might need X") or a clarification is input for a proposal. It's never a go-ahead to edit requirements, rules or specs.
- `docs/requirements.md` changes only through an accepted proposal plus the owner's approval. If the owner can't answer, the approval is handled under "Owner decisions don't block work", with the change going through a reviewed PR.
- Undoing your own change needs a go-ahead too.

## Talking with the owner

- Think it through before answering. Check every part of a draft ("is this stupid?") before showing it, instead of letting the owner find the problems.
- When the owner pushes back, fix what's wrong or argue your case with a reason. Don't just agree, and don't tell the owner they're right; do the right thing.
- Stay at the level of detail that was asked for. Don't add phases or an implementation plan unless asked.
- When asked to rethink a design from zero, set aside what already exists.

## Growing utena

- Whenever we think of something new to add, or something we might need, write it as a proposal as `proposals/NNN-name.md` in the artifacts directory, as brief as possible: the need, what's proposed, the alternatives (including doing nothing), and why this one.
- A requirements reviewer (`docs/roles/requirements-reviewer.md`) reviews every proposal. Its job is to decide whether it's a valid requirement, to look for a simplification, and to make the proposer justify the choice against the alternatives and against doing nothing. Only an accepted proposal goes on to a spec.
- Use utena to build utena. Work towards orchestrating the agents through utena as soon as possible, and plug the gaps by hand in the meantime.
- Prefer a version that barely works and has gaps but does the thing we want. As real issues come up, decide then whether they're worth more complexity.
- For each part, ask whether utena would still do something useful without it. If so, leave it out for now; it can come back when a real issue calls for it.
- When something unexpected comes up, stop and reconsider the design, including rolling back and reworking it, instead of piling fixes on top. Work that's already done counts for nothing: there should be zero bias towards keeping it.
- Feel free to revise, or to delete and redesign, when new information comes in.

## Artifacts

- Everything goes into artifacts. Work in progress (proposals, specs, reviews, sign-offs, evidence, the owner list and the backlog) goes in the artifacts directory, outside version control: the `artifacts/` directory next to the repo checkout (in the repo's parent directory, not a Rex session), holding proposals/, tasks/NN-name/, owner-review.md and backlog.md. Code goes in a PR. A settled document is copied into the repo deliberately.

## Tasks and agents

- Before a spec goes to an implementer, a design auditor and a rules enforcer must both sign it off.
- The orchestrator only orchestrates: it starts roles, passes them artifact paths, reads only their verdicts or outcomes, decides the next step, answers their prompts, and merges. It doesn't write the implementation or do design work.
- Design work is done by a designer role (`docs/roles/designer.md`) in its own pane. Design work means writing or revising proposals and specs, answering review questions, running experiments to gather evidence, and reading docs to decide how something behaves.
- What the orchestrator writes in its own pane is process status only, in a few lines: which role ran, its verdict, what's next, and what's waiting on the owner. No design content.
- Roles are mostly one-shot agents that produce artifacts. Each task's roles live together in that task's Rex session, as panes labelled by role.
- Role agents run Claude Code on Sonnet (`--model sonnet`), with `--settings '{"tui":"default","permissions":{"additionalDirectories":["<artifacts>"]}}'` so their full output can be read from Rex's scrollback and to give them the artifacts directory (that this setting alone gives access is unchecked until a role first uses it).
- Every role run gets a fresh pane, started with the launch command from its brief. Never reuse a pane with `/clear`, because it was seen once to leave a pane off its model (unconfirmed).
- The orchestrator watches every agent it starts and approves its prompts. That's the orchestrator's job, not the owner's.
- Before sending text or keys to an agent's pane, capture it and read what's on screen. Never send Enter into a dialog you haven't read.
- A review or sign-off written against an earlier version of its document, or of something the document relies on, is stale. Re-run it or flag it.
- A re-check covers only whether each finding of the previous round was fixed, and whether the fixes broke anything. New findings on untouched text go in a follow-ups list and don't block.
- Start every independent goal that's available, each in its own Rex session. There's no fixed cap. While one waits on a role, drive the others. Before starting a goal, check it doesn't depend on an in-flight goal or touch the same files. If it does, it waits. The one exception to starting everything at once is a role that writes the backlog; see the rule on backlog writes.
- A dependency blocks only the stage that needs it, not the whole goal. Proposals and their reviews can run while a dependency is in flight. Each proposal names its dependencies, and only its spec or build waits for them.
- If any role waits more than 5 minutes for the orchestrator to answer it or read its result, start no new goals until the orchestrator has caught up.
- A goal blocked on a choice that waits for the owner (see "Owner decisions don't block work") or on the supervisor is parked: its question goes on the owner list, or to the supervisor in one line, and the next goal starts. Parking never ends the orchestrator's turn.
- Waits run in the background, and the orchestrator acts on whichever role finishes first. Never sit in one foreground wait loop.
- Each goal gets at most two rounds per gate, and re-checks are scoped. A role still running after 20 minutes gets its pane captured and is answered or stopped. A goal that fails its second round is parked with what's still failing, and the next goal starts. (A re-scoped goal that fails its second round is dropped instead; see the next rule.)
- When a goal other goals depend on fails its second round, a designer re-scopes it instead of leaving it parked: the smallest version that still serves its need, with what the findings are about cut or deferred with a condition, or the findings answered with evidence if they're wrong. The re-scoped artifact starts a new round 1 at each gate. A goal is re-scoped at most once. If the re-scoped version also fails its two rounds, the goal is dropped: log it in the owner list with its last findings, and mark its backlog entry 'noted' with the reason (a backlog write, so it runs under the rule on backlog writes).
- If nothing is in flight, the orchestrator tells the supervisor in one line right away, rather than ending its turn idle.
- Superseded check files stay in the artifacts directory until their goal merges, and are deleted at cleanup.
- Before a goal is cleaned up, its follow-ups are copied into the backlog file (`backlog.md` in the artifacts directory), each citing its source. Cleanup checks that this has happened.
- Writes to the backlog file run one at a time. Never start a role that writes the backlog while another role that writes it is running. A goal whose next role writes the backlog waits until the running one has ended, and the other goals go on.
- "A PR to `next` is merged once its review is PASS on the current head, its CI checks pass, and `next` hasn't moved since; it doesn't wait on the owner. No direct pushes to `next`." (owner decision)
- A PR that changes `docs/requirements.md` is merged like any other PR. The owner's approval of the change is handled under "Owner decisions don't block work": it's reversible, so it's made and logged in the owner list with how to undo it.
- A PR that only changes rules is reviewed by a rules enforcer against the sources it cites. For such a PR, `SIGNED OFF` is the PASS in the rule on merging PRs to `next`. In place of the brief's task directory and `Revision:` line, the enforcer gets the PR number and checkout and names the PR head commit, and it writes `docs/pr-NNN.rules-check.md`, untracked.
- When a task is done, merge it into `next` and clean up after it, including its Rex session.

## Code

- Task is the only way to build, run, test, format and lint. Nobody runs `go` directly.
- Code follows `docs/code-standards.md`.
- A change that adds, renames or removes a command, flag, exit code or environment variable is not done until the agent skills (`cmd/utena/skill*.md`) say so. The skill tests fail on a command or flag a guide names that does not exist, and on a new command no skill owns. Mark a command that deletes, stops or moves something with `markDestructive`.

## Writing things down

- When the owner says "not yet", "until we need it" or "start minimal", write it down as a deferral with the condition for adding the thing later, never as a ban.
- Write down what the owner actually said, at the strength they said it. "As much as possible", "generally" and "mostly" stay that way.
- Do what was asked and no more. Offer anything extra as a question instead of doing it.
- Before stating how something behaves, especially Rex, check it. If you haven't checked, say so.
- When you say a rule requires or allows something, quote its line from this file. If you can't quote it, it isn't a rule.
