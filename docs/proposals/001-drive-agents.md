# 001: Give an agent work and know when it stops

## Need

When I orchestrate, I give a worker agent in a Rex pane a task, then need to know when it has finished or is blocked, without watching its screen. So far I've done it by hand, with a `rex events | jq | awk` pipeline written fresh for every session. That broke twice: once on a temp path that differed inside and outside the sandbox, and once on Claude Code reporting `idle` at startup, before it had done any work.

## Proposal

A command that types text into a pane, presses Enter, then waits until the agent has started working on it and stopped again, and prints the state it stopped in. For example: `done`, or `blocked (permission): <message>`.

## Alternatives

- **Nothing:** keep writing the pipeline by hand. It costs boilerplate in every session, and it has already broken twice.
- **A shell script around `rex send`, `rex send-key` and `rex events`:** no build step. Parsing the nested JSON events and the start-then-stop logic is fragile in shell.
- **A Lua script run with `rex do`, using `rex.wait`:** no Go code. Unchecked: whether a script receives Program Status events from another pane.
- **A small Go CLI calling `rex`:** testable, at the cost of a build and some code.

## Why

The need is real and recurring. The Go CLI is the option I'd trust most, but the Lua route might be simpler if Rex supports it.

## Answers to the review

1. **Go over Lua:**
   - Go is testable with a fake `rex`.
   - It keeps all Rex logic in `internal/rex`.
   - It can mirror Rex's flags and exit codes.

   A Lua script would also have to be installed into each host's Rex config, or carried along with every call.
2. **Started and stopped:**
   - **Started** is the pane's first root Program Status record with `state=working` and an `updated_at` later than the send.
   - **Stopped** is the next root record after that whose `state` isn't `working`.
   - **What it prints:** the state; for `blocked`, the `kind` and `msg`; for `error`, the `msg`.
   - **Other ways it ends:**

     | Case | Result |
     | --- | --- |
     | the pane closes mid-run | exit 3 |
     | `--for` runs out | exit 5 |
     | the agent never starts working | waits until `--for` |
3. **Exit codes:**

   | Code | Means |
   | --- | --- |
   | 0 | `done` or `idle` |
   | 6 | `blocked` |
   | 7 | `error` |
   | 3 | pane not found, or gone |
   | 4 | Rex unreachable |
   | 5 | timed out |
   | 2 | bad command line |

   `rex wait` returns a child process's exit code. There's no process to take one from here, so these codes are utena's own.
4. **The race and a busy agent:**
   - It starts `rex events -s <session>` before sending, and only counts records with an `updated_at` later than the send.
   - An agent that's already working when the text arrives can still end the wait when its earlier task finishes. That's a known gap, accepted for now.
5. **Checked live in this conversation, with real Claude Code agents in Rex:**
   - it reports `idle` at startup;
   - it reports `working` while it handles a prompt;
   - it reports `done` at the end of a turn, in both fullscreen and default renderers.

   **Not checked yet:** `blocked` with `kind=permission`. That gets checked while building, before the spec relies on it.
