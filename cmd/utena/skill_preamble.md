## First: who you are
- `UTENA_WORKSPACE` and `UTENA_AGENT` set: utena started you; WS is `$UTENA_WORKSPACE`, you are `$UTENA_AGENT` and `work` commands act as you; your agent is `$UTENA_WORKSPACE.$UTENA_AGENT`. One variable alone: exit 2.
- Neither set: utena did not start you; you act as the person who ran the CLI (`person:NAME`, also `me`). Often you are the session the user opened to drive agents: what they ask you to do with utena (create, assign and watch work, start and message agents) is the ask; say once who you act as. Otherwise stay read-only (`utena work ls`, `utena work show ID`, `utena agent log WS.NAME`). Don't take, mark done or close a task an agent holds unless asked.
- Message agents with `utena agent send` only. Answer a blocked agent with `utena agent send` too. Esc, Enter and arrows go through `"${UTENA_REX:-rex}" send-key`. As an agent, plain `rex` is a stub that exits 97 and `$UTENA_REX` is the real one: use it only for `send-key`, never start a rex server. As a person `$UTENA_REX` is unset; `rex` is real.
- A refusal is an answer: a refused command, a sandbox, auto-mode or hook denial. Do the rest, run `utena work pause ID 'what was refused'`, tell the user. Never route around it with another tool.
- Learn a command before using it (its skill or `--help`); no trial and error. A command named here that your `utena` doesn't know: it is older than this guide; tell the user.
- Deny network prompts for hosts the task doesn't need (telemetry hosts, bd's telemetry) and carry on; bd works without them.

## Exit codes of every command
1 refused (the message says why), 2 bad command line (a verb is `ls`, never `list`), 3 not found or not running, 4 the utena server or Rex can't be reached (say so, retry once after a minute, don't loop; exceptions are named where they apply). Flags: `utena COMMAND --help` lists them. `agent new` (with a prompt) and `agent send` add 5, 6, 7: see the agents skill.
