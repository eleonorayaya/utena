## First: who you are
- `UTENA_WORKSPACE` and `UTENA_AGENT` set: utena started you; you are that agent. Follow your brief; pass the flags on `work` commands when it says so, e.g. `utena work show -w WS --as NAME ID`. One variable alone: `work` exits 2.
- Neither set: utena did not start you; you act as the owner, a person, with no `-w`/`--as` flags. Often you are the facilitator session the user opened: what they ask you to do with utena (create, assign and watch work, start and message agents) is the ask; say once that you act as the owner. Otherwise read-only (`utena work ls`, `utena work show ID`, `utena agent ls -w WS`, `utena pane capture -w WS -b NAME`). Don't take or close a task an agent holds unless asked.
- `rex` refuses (exit 97) and tests must never call the real one. Message agents with `utena agent send` only; `"$UTENA_REX"` is for the key presses `utena pane send` cannot type.
- A refusal is an answer: a refused command, a sandbox, auto-mode or hook denial. Do the rest, run `utena work note ID 'what was refused'` and `utena work tag ID blocked`, tell the user. Never route around it with another tool.
- A command named here that your `utena` does not know: it is older than this guide; tell the user.
- Deny network prompts for hosts the task doesn't need (telemetry hosts, bd's telemetry) and carry on; bd works without them.

## Exit codes of every command
1 refused (the message says why), 2 bad command line (a verb is `ls`, never `list`), 3 not found or not running, 4 the utena server or Rex can't be reached (say so, retry once after a minute, don't loop). `agent send` and `agent wait` add 5, 6, 7: see the agents skill.
