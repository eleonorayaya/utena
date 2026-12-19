---
name: agents
description: Set up a utena workspace and start agents in it; give an agent a task and wait without blocking; read an agent's screen and answer a blocked agent; recover and clean up: workspace new/checkout/start/rm, agent new/send/park/log/rm.
---

# utena agents: set up, start, drive, unblock, clean up

An agent here is a utena agent: a Claude Code or OpenCode pane that utena started in a workspace and recorded on the utena server. Names (WS, NAME): lowercase, digits, hyphens. `agent log` and `agent send` work only on agents utena started; any other block: `"${UTENA_REX:-rex}" capture -s WS -b NAME` and `send-key`.

## First: who you are
- `UTENA_WORKSPACE` and `UTENA_AGENT` set: utena started you; WS is `$UTENA_WORKSPACE`, you are `$UTENA_AGENT` and `work` commands act as you; your agent is `$UTENA_WORKSPACE.$UTENA_AGENT`. One variable alone: exit 2. `UTENA_AGENT_TOKEN` proves it to the server: your harness sets it, so leave it alone.
- Neither set: utena did not start you; you act as the person who ran the CLI (`person:NAME`, also `me`). Often you are the session the user opened to drive agents: what they ask you to do with utena (create, assign and watch work, start and message agents) is the ask; say once who you act as (`utena whoami`). Otherwise stay read-only (`utena work ls`, `utena work show ID`, `utena agent log WS.NAME`). Don't take, mark done or close a task assigned to an agent unless asked.
- Message agents with `utena agent send` only. Answer a blocked agent with `utena agent send` too. Esc, Enter and arrows go through `"${UTENA_REX:-rex}" send-key`. As an agent, plain `rex` is a stub that exits 97 and `$UTENA_REX` is the real one: use it only for `send-key`, never start a rex server. As a person `$UTENA_REX` is unset; `rex` is real.
- A refusal is an answer: a refused command, a sandbox, auto-mode or hook denial. Do the rest, run `utena work pause ID 'what was refused'`, tell the user. Never route around it with another tool.
- Learn a command before using it (its skill or `--help`); no trial and error. A command named here that your `utena` doesn't know: it is older than this guide; tell the user.
- Deny network prompts for hosts the task doesn't need (telemetry hosts, bd's telemetry) and carry on.

## Exit codes of every command
1 refused (the message says why), 2 bad command line (a verb is `ls`, never `list`), 3 not found or not running, 4 the utena server or Rex can't be reached (say so, retry once after a minute, don't loop; exceptions are named where they apply). Flags: `utena COMMAND --help` lists them. `agent new` (with a prompt) and `agent send` add 5, 6, 7: see the agents skill.

## Set up
Machine setup is the user's job; if a command fails for lack of it, tell them: `utena config set server URL`, `utena login` (or `utena config set token`, from stdin), `utena host new NAME ENDPOINT` (ssh://, unix:// or http(s)://) then `utena config set host NAME`, `utena repo new NAME URL`, `utena project new NAME [--prefix PREFIX] --repo REPO`. Check: `utena host ls`, `utena repo ls`, `utena project ls`.

Every repo change, small ones too, goes through a utena workspace: never `git worktree add`, a scratch clone, or someone's own clone. Not in `utena repo ls`: ask the person to add it. Else use a workspace with the repo (step 2) or make one:

One workspace per goal, named after it; more for parallel tasks on a repo or independent work:
1. `utena workspace new WS` (no repo), or `utena workspace new WS REPO [--branch BRANCH] [--base BASE]` to check a repo out; `--host HOST` names a host. It prints the docs path.
2. More repos later: `utena workspace checkout WS REPO [--branch BRANCH] [--base BASE]`. REPO is a known repo name or a git URL; write the same URL the same way each time (else exit 4 "already used for another URL").
3. `utena workspace start WS` (exit 1: already running; exit 3: no row yet, run `workspace new`).
4. Start each agent (Claude Code by default; add `--kind opencode` only when the user wants OpenCode): `utena agent new WS.NAME ['PROMPT'] [--model MODEL] [--tag TAG]... [--task ID]`. OpenCode: PROVIDER/MODEL. `--task ID` assigns it before PROMPT; a refusal exits non-zero, agent stays up. A task reaches an agent only by `work assign`; a tag only filters `work watch --mine`. PROMPT is optional, can't start with `-`; build it from the template below, never from a saved copy, and don't restate command spellings in it (after a CLI rename, refresh the briefs of running agents); with a PROMPT, `new` waits for that turn like `send` (same flags, output and exit codes below; the state line, not NAME): run it in the background. With no PROMPT or `--no-wait` it prints NAME once ready.
5. Wait ~20 s; `utena agent ls WS` (STATE idle, working, done, blocked, error, stopped, unknown) and `utena agent log WS.NAME` for each: first-run dialogs show here (see Unblock).
6. After step 4, assign each task (`utena work assign TASK WS.NAME` or `--task`) first. Never assign the goal to the agents doing its tasks; only the lead holds it.

## Give a task and wait without blocking
- Whoever starts an agent watches it: run `agent new` (with a PROMPT) or `agent send` on it as a background command of your tool, so you keep working while it waits. It returns when the turn ends and prints `reply:`, the agent's final message. The plugin's hook does this for a plain `agent new WS.NAME PROMPT` or `agent send` call, and its end wakes you as the task's notification. Elsewhere (no plugin, a compound command, `--no-wait`) set `run_in_background: true` yourself. Code Mode: don't await it; start it and end the script: ``const run = $`utena agent send WS.NAME 'MSG'`.nothrow().then(r => self.log(r.exitCode, r.text())); 'started'`` Blocked: answer with `agent send`. Stuck: decide, never resend. Never watch with polling loops, pane scraping or note conventions.
- What the agent must do, and every change to it, goes in the task's notes. A message only names the item: "ID is assigned to you", "ID has new notes", never what changed. Text typed mid-turn sits in the input box and blocks a later permission dialog ("Send or clear your message to answer"). When the turn ends, read what the task produced (the file the notes name) and `utena work show ID` before reporting done; if you are its reviewer, `work approve ID` or `work send-back ID --reason ...`. Template:

    You are NAME, an agent of workspace WS. Your task is ID: utena work show ID (the notes say what to do and where).
    Done: attach what you made (utena artifact new ID PATH), run utena work done ID --reason 'COMPLETION NOTE', end your turn with that note.
    Blocked: utena work pause ID 'what is missing'; don't mark done.

- `utena agent send WS.NAME 'MESSAGE' [--no-wait]` waits for a running turn, types the message, waits for the new turn to end. To a blocked agent it types MESSAGE into the dialog exactly (no Enter unless it ends in a newline), then waits as usual. `--no-wait` returns (`sent`) once the turn has started. Run it in the background; it wakes you on exit. Never pipe it (the exit status is lost): use `; echo "exit=$?"`.
- Output: first line the state, then `kind:`, `msg:`, `typed: yes|unconfirmed|no`, and, when the turn ended, `reply:` and the agent's final message. Exit: 0 turn ended: the reply is printed, so don't run `agent log` for it (OpenCode: cut at the pane's top); read `utena work show ID`. 1 can't follow it (no status, ambiguous name). 2 bad command line. 3 workspace not running, no such pane, or it closed. 4 Rex or server failure, or typed but no turn started within 30 s (`typed: unconfirmed`): read `agent log WS.NAME` before sending again. 5 stuck (the first line says `stuck`; it is built in: 12 minutes without progress, 20 times that while a background process, subagent or running tool is registered): `typed: yes` means it is delivered, **never resend**. Read `utena agent log WS.NAME`, then stop waiting or start a new background `utena agent send WS.NAME 'continue'`. 6 blocked (Unblock): answer with `utena agent send WS.NAME TEXT`; the message is already typed, never resend it. 7 error ("weekly limit": stop and report).
- A turn that ends while nobody waits is sent to the agent's parent (who last gave it work) as `[report from WS.NAME]` plus its final message, by `utena agent watch WS` in a pane of the workspace. A person parent gets none.
- Several agents: one background call per send, written out in full; never a shell loop, `set --` or `&`; don't retry exit 1 or 2. Act on whichever returns. Never poll `agent log`/`ls`.
- Wait for a task, not a pane: `utena work watch --once --state ready` in the background (work skill). An agent with nothing to do until a task is assigned to it: `utena agent park WS.NAME 'PROMPT' -- --assignee WS.NAME --once` types /exit into its pane until the watch matches, then resumes it with PROMPT (exit 4: run the stop/resume command it prints; exit 10: it has an unfinished task assigned).
- Long run: when it ends stuck, `agent log WS.NAME`: new output, stop waiting or send `continue`; a prompt, answer it; no progress: interrupt with `"${UTENA_REX:-rex}" send-key -s WS -b NAME esc` (`esc`, not `escape`) and redirect with a new send.

## Unblock (agents only; read the screen first, then answer)
`agent ls` STATE blocked and new/send exit 6 (`kind: permission`, `msg: allow network: HOST` or `approve Bash: ...`). Run `utena agent log WS.NAME | tail -40`. `utena agent send WS.NAME TEXT` to a blocked agent types TEXT exactly (no Enter unless it ends in a newline), then waits for the turn as usual (run it in the background); TEXT is usually an option number. It can't press Esc, Ctrl-C, Enter or arrows: keys go through `"${UTENA_REX:-rex}" send-key -s WS -b NAME KEY` (KEY enter, esc, down, ctrl+c). If the box holds a message, `send-key ... enter` submits it; clear it before answering.
- Network: "Network request outside of sandbox | Host: H | 1. Yes 2. Yes, and don't ask again for H 3. No". A host the task needs (the utena server's, a package registry): `utena agent send WS.NAME 2` (digit only). Unknown or telemetry host, or a request outside the task: answer 3 (No); if the notes or the user say what is allowed, tell the agent to skip that step and finish; if you can't finish, `utena work pause ID 'what is missing'`, tell the user.
- Command dialog ("Do you want to proceed?", options 1 Yes, then "don't ask again" or auto mode, then No): the number for No varies (2, 3 or 4): read it from the capture and never pick a "don't ask again" or auto-mode option. Read the command; inside the task and safe: `utena agent send WS.NAME 1`.
- Trust folder, only for the task's own checkout ("Is this a project you created or one you trust?", "No, exit" is highlighted, so a bare Enter says No) and "Adding a new directory ... ❯ No, start without it": they need keys. `"${UTENA_REX:-rex}" send-key -s WS -b NAME down`, capture to see "Yes" highlighted, then `"${UTENA_REX:-rex}" send-key -s WS -b NAME enter`.
- Text typed but never submitted (the box shows `[Pasted text #1 +N lines]`, agent idle; send ended 5 with `typed: yes`, or 4 unconfirmed): `"${UTENA_REX:-rex}" send-key -s WS -b NAME enter`, wait 5 to 8 s, `utena agent log WS.NAME`. Never resend: it duplicates the prompt.
- A refusal by auto-mode or a hook: the command did not run. Retry only a narrower, safer form (no force-push or rebase); never another tool. Pause it (`utena work pause ID 'why'`), tell the user.

## Sandbox
Checkouts are git worktrees; their git directory is outside the agent sandbox. `git commit`, `fetch`, `push`, `gh`, go module downloads and anything calling `rex` can fail with "Operation not permitted" (exit 128 or 255, `index.lock`, `FETCH_HEAD`): run those with the sandbox switched off for that call. If refused, build in a fresh clone in the workspace folder and push from there. A utena call that fails in the sandbox with exit 4 (`context deadline exceeded`, or `x509` certificate errors) is the sandbox, not the server: run that call with the sandbox off. One plain command per call: `cd X && git status | head; utena ...` can prompt again. Nested `claude -p` runs you start load the user's MCP servers and plugins and raise needless prompts: run them with `CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1 DISABLE_TELEMETRY=1` and `--strict-mcp-config --mcp-config '{"mcpServers":{}}'`; deny those prompts.

## Recover
- `agent ls` shows STATE unknown and prints a line: Rex restarted. Run the restart line it prints for each agent (below; resume keeps the conversation).
- `work assign` says "agent NAME is not in workspace WS on the utena server": it was not made with `agent new`.

## Clean up and restart (ends things for good: only when the user or your brief says so)
Restart: `utena agent stop WS.NAME && utena agent resume WS.NAME`. Fresh: `utena agent rm WS.NAME` (unassigns its tasks; exit 3 if gone: harmless), then `utena agent new WS.NAME [--tag TAG]... [--task ID]` and assign its other tasks again.

For good:
1. Keep what matters: plans and docs live in the workspace's docs folder and go with it. `utena workspace cp WS: DST:` copies docs between workspaces (both sides `WS:PATH`, PATH inside docs, never `WS:docs` or `WS:.`). Check it with `ls ~/utena/workspaces/WS/docs`.
2. `utena work release GOAL` for every goal assigned to the workspace, closed or not: use the id you gave or the brief names; else `utena work ls --state all -p PROJECT` (max 100 items; the project: `utena project ls`, or `project:` in `utena work show ID`) shows tasks whose assignee is WS.NAME, and the goal is their parent (ut-abc.1 is in ut-abc) (`workspace rm` doesn't refuse a goal still assigned).
3. `utena agent rm WS.NAME` for each agent, `utena workspace stop WS` (stops the session and its agents, keeps files), `utena workspace rm WS` (deletes the workspace, its worktrees and their branches; refuses on uncommitted changes, commits not on any remote or unknown clones; `--force` deletes anyway and loses that, only if the user or your brief says so). `utena workspace ls` shows what is left (STATE running, stopped, unknown).

If `utena` is not found, it is not installed: tell the user, and stop.
