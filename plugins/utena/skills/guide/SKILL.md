---
name: guide
description: utena runs coding agents in terminal panes and tracks their work as items. Use it when the user mentions utena or a work item id (like ut-abc), when your brief says to take, note, finish or wait on a utena task, or when you must start, watch or answer another agent. Not for ordinary coding that involves none of these.
---

# utena: what it is for and when to use it

utena runs coding agents in Rex panes and keeps their work as items on a utena server: a goal holds tasks, a task can hold subtasks. Load the skill for what you are doing:
- the `work` skill: take, note, finish, create, assign and review work items.
- the `agents` skill: set up a workspace, start agents, give them a task and wait without blocking, read a screen, answer a blocked agent, recover, clean up.

`utena --version` prints the version.

## First: who you are
- `UTENA_WORKSPACE` and `UTENA_AGENT` set: utena started you; WS is `$UTENA_WORKSPACE`, you are `$UTENA_AGENT` and `work` commands act as you; your agent is `$UTENA_WORKSPACE.$UTENA_AGENT`. One variable alone: exit 2. `UTENA_AGENT_TOKEN` proves it to the server: your harness sets it, so leave it alone.
- Neither set: utena did not start you; you act as the person who ran the CLI (`person:NAME`, also `me`). Often you are the session the user opened to drive agents: what they ask you to do with utena (create, assign and watch work, start and message agents) is the ask; say once who you act as (`utena whoami` prints it: `person:NAME`, or `WS.NAME` as an agent). Otherwise stay read-only (`utena work ls`, `utena work show ID`, `utena agent log WS.NAME`). Don't take, mark done or close a task assigned to an agent unless asked.
- Message agents with `utena agent send` only. Answer a blocked agent with `utena agent send` too. Esc, Enter and arrows go through `"${UTENA_REX:-rex}" send-key`. As an agent, plain `rex` is a stub that exits 97 and `$UTENA_REX` is the real one: use it only for `send-key`, never start a rex server. As a person `$UTENA_REX` is unset; `rex` is real.
- A refusal is an answer: a refused command, a sandbox, auto-mode or hook denial. Do the rest, run `utena work pause ID 'what was refused'`, tell the user. Never route around it with another tool.
- Learn a command before using it (its skill or `--help`); no trial and error. A command named here that your `utena` doesn't know: it is older than this guide; tell the user.
- Deny network prompts for hosts the task doesn't need (telemetry hosts, bd's telemetry) and carry on.

## Exit codes of every command
1 refused (the message says why), 2 bad command line (a verb is `ls`, never `list`), 3 not found or not running, 4 the utena server or Rex can't be reached (say so, retry once after a minute, don't loop; exceptions are named where they apply). Flags: `utena COMMAND --help` lists them. `agent new` (with a prompt) and `agent send` add 5, 6, 7: see the agents skill.

## When to reach for utena
- You were handed a task: `work`. The job splits for other agents, or you must start, watch or answer one: `work` then `agents`.
- You need a person's answer or an outside event before you go on: say so on the task (`work`).

If `utena` is not found, it is not installed: tell the user, and stop.
