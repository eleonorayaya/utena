# Review: 001 give an agent work and know when it stops

## Verdict

**ACCEPT SIMPLIFIED**

The simplified version is one command, mirroring Rex's target flags (`-s`, `-b`, `-S`), that does the following:

1. Take the pane by label and the text to send.
2. Subscribe to that pane's program-status changes *before* sending, so no event is missed.
3. Send the text and Enter.
4. Wait for the first `working` state, then for the next non-working state.
5. Print that state and message, and exit with a code that tells `done`, `blocked` and `failed` apart.

Drop these from the first version:
- Any support for agents other than Claude Code.
- Any state files or history.
- Any retries or restarts.
- Any extra output formats beyond the one line, and `--json` only if the orchestrator needs it.
- A separate "wait only" command. Add it when the orchestrator needs to re-attach to an agent it didn't just prompt.

It is built in Go, through `internal/rex`, with a timeout flag that matches `rex wait --for`.

## Reasons

**Valid requirement.** Yes. The first "Now" bullet in `docs/requirements.md` is "give an agent work, and know when it has finished, is blocked or has failed". The need has actually come up: the proposal reports a hand-written pipeline that broke twice, and the second break (Claude Code reporting `idle` before any work) is a design constraint, not an accident. Nothing here is speculative.

**Nothing.** Doing nothing has a real cost. The orchestrator role depends on this, and "the orchestrator watches every agent it starts" is a rule in `docs/rules.md`. Without it the orchestrator can't work reliably, and utena has no purpose without it.

**Alternatives.**
- *Shell script:* the proposal's objection (fragile JSON and state logic) is reasonable, and it is the same pipeline that already failed twice. Reject it.
- *Lua with `rex do`:* the proposal marks this as unchecked, but the Rex docs settle part of it. `terminal.program_status_changed` is a documented Lua event, scripts started with `rex do` hear every block's events in a session, and `ctx.block_id` identifies the pane. The unchecked question is therefore mostly answered in Lua's favour. Lua is still the wrong choice here because `docs/requirements.md` says product code reaches Rex only through `internal/rex`, and utena's CLI is meant to mirror Rex's flags and exit codes and to be tested. Lua code would also be a second place to maintain Rex-specific logic. The proposal should say this instead of leaving "the Lua route might be simpler" open.
- *Go CLI:* the right choice for the reason above. The proposal should say why it was picked, not only that the proposer would "trust" it.

**Simplification.** See the verdict. The proposal mixes two things, "give work" and "wait for a stop". Only the combination is needed to avoid the race where the agent stops before the subscription starts. A wait on its own is a later addition.

**Assumptions not yet checked** (I read the Rex docs and `--help` only; I did not run or observe a live agent):
- That Claude Code actually reports program status through OSC 7501 in the `--settings '{"tui":"default"}'` mode the rules require for role agents.
- That "started working" is reliably visible before "stopped". A fast task could go `idle`, `working`, `idle` between polls, or an event could be dropped.
- That the `blocked` message and kind (`permission`) are in the event payload and not only on the terminal record. I did not verify the `ev` fields of `terminal.program_status_changed`.
- That the idle-at-startup bug is the only false start. The proposal should say how "has started" is defined, for example the first `working` after the send.

## Questions for the proposer

1. Is the choice of Go over Lua only about `internal/rex` and testability, or is there another reason? Say which.
2. Define "has started" and "has stopped" in terms of the status events (`state`, `kind`, `msg`). What does the command print and return for `failed`, for a pane that closes mid-run, for a timeout, and for an agent that never starts working?
3. What are the exit codes? They should mirror `rex wait` where possible, with differences written down.
4. How does the command deal with the subscribe-before-send race, and with an agent that is already `working` when the text is sent?
5. Has anyone confirmed, with a live Claude Code pane, which status states it emits and when? A short capture of the event stream for one prompt would settle it.
