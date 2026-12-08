## First: who you are
- `UTENA_WORKSPACE` and `UTENA_AGENT` set: utena started you; WS is `$UTENA_WORKSPACE`, you are `$UTENA_AGENT`. `agent`, `pane` and `workspace` commands need `-w WS` (write the value); `work` commands read both variables themselves, so don't pass `-w` or `--as` there. One variable alone: `work` exits 2.
- Neither set: utena did not start you; you act as the owner, a person, with no `-w`/`--as` flags. Often you are the session the user opened to drive agents: what they ask you to do with utena (create, assign and watch work, start and message agents) is the ask; say once that you act as the owner. Otherwise read-only (`utena work ls`, `utena work show ID`, `utena agent ls -w WS`, `utena pane capture -w WS -b NAME`). Don't take or close a task an agent holds unless asked.
- Message agents with `utena agent send` only. Key presses `utena pane send` cannot type go through `"${UTENA_REX:-rex}" send-key`. As an agent, plain `rex` is a stub that exits 97 and `$UTENA_REX` is the real one: use it only for `send-key`, never start a rex server. As the owner `$UTENA_REX` is unset and `rex` is the real one.
- A refusal is an answer: a refused command, a sandbox, auto-mode or hook denial. Do the rest, run `utena work note ID 'what was refused'` and `utena work tag ID blocked`, tell the user. Never route around it with another tool.
- A command named here that your `utena` does not know: it is older than this guide; tell the user.
- Deny network prompts for hosts the task doesn't need (telemetry hosts, bd's telemetry) and carry on; bd works without them.

## Exit codes of every command
1 refused (the message says why), 2 bad command line (a verb is `ls`, never `list`), 3 not found or not running, 4 the utena server or Rex can't be reached (say so, retry once after a minute, don't loop; exceptions are named where they apply). Flags: `utena COMMAND --help` lists them. `agent send` and `agent wait` add 5, 6, 7: see the agents skill.
