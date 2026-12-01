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
