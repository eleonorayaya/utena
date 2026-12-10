# utena agents: set up, start, drive, unblock, clean up

An agent here is a utena agent: a Claude Code or OpenCode pane that utena started in a workspace and recorded on the utena server. Names (WS, NAME): lowercase, digits, hyphens. `agent log` and `agent answer` work only on agents utena started; any other block: `"${UTENA_REX:-rex}" capture -s WS -b NAME` and `send-key`.

## Set up
Machine setup is the user's job; if a command fails for lack of it, tell them: `utena config set server URL`, `utena login` (or `utena config set token`, read from standard input), `utena host new NAME ENDPOINT` (ssh://, unix:// or http(s)://) then `utena config set host NAME`, `utena repo new NAME URL`, `utena project new NAME --repo REPO`. Check: `utena host ls`, `utena repo ls`, `utena project ls`.

One workspace per goal, named after it:
1. `utena workspace new WS` (no repo), or `utena workspace new WS REPO [--branch BRANCH] [--base BASE]` to check a repo out; `--host HOST` names a host. It prints the docs path.
2. More repos later: `utena workspace checkout WS REPO [--branch BRANCH] [--base BASE]`. REPO is a known repo name or a git URL; write the same URL the same way each time (else exit 4 "already used for another URL").
3. `utena workspace start WS` (exit 1: already running; exit 3: no row yet, run `workspace new`).
4. Start each agent (Claude Code by default; add `--kind opencode` only when the user wants OpenCode): `utena agent new WS.NAME ['PROMPT'] [--model MODEL] [--tag TAG]... [--task ID]`. `--task ID` assigns it before PROMPT; a refusal exits non-zero, agent stays up. Work reaches an agent only by `work assign`; a tag only filters `work watch --mine`. PROMPT is optional, can't start with `-`; build it from the template below as `utena skill show` prints it now, never from a saved copy, and don't restate command spellings in it (after a CLI rename, refresh the briefs of running agents); `new` does not wait for a turn, so to start work and learn when it ends use `new WS.NAME` then `agent send`.
5. Wait ~20 s; `utena agent ls WS` (STATE idle, working, done, blocked, error, stopped, unknown) and `utena agent log WS.NAME` for each: first-run dialogs show here (see Unblock).
6. Give the work, after step 4: `utena work assign GOAL WS.NAME`, then each task (`utena work assign TASK WS.NAME`, or `--task` in step 4) before any message about it.

## Give a task and wait without blocking
- Whoever starts an agent watches it with `agent send` or `agent wait` on it, as a background command so you keep working. It returns when the turn ends, is stuck or is blocked: `agent answer` it, or end your own turn so whoever waits on you sees it. Never watch by polling, pane scraping or note conventions.
- What the agent must do, and every change to it, goes in the task's notes. A message only names the item: "ID is assigned to you", "ID has new notes", never what changed. Text typed mid-turn sits in the input box and blocks a later permission dialog ("Send or clear your message to answer"). When the turn ends, read what the task produced (the file the notes name) and `utena work show ID` before reporting done; if you are its approver, `work approve ID` or `work send-back ID --reason ...`. Template:

    You are NAME, an agent of workspace WS. Your task is ID: utena work show ID (the notes say what to do and where).
    Done: attach what you made (utena artifact new ID PATH), run utena work done ID --reason 'END LINE', end your turn with that line.
    Blocked: utena work pause ID 'what is missing'; don't mark done.

- `utena agent send WS.NAME 'MESSAGE' [--timeout 20m]` waits for a running turn, types the message, waits for the new turn to end. Never start it twice; its output comes late. Never pipe it (the exit status is lost): use `; echo "exit=$?"`.
- Output: first line the state, then `kind:`, `msg:`, `typed: yes|unconfirmed|no`. Exit: 0 turn ended: read the reply (`utena agent log WS.NAME`) and `utena work show ID`. 1 it was blocked at the start, nothing typed: answer, then send again. 2 bad command line. 3 workspace not running, no such pane, or it closed. 4 Rex or server failure, or typed but no turn started within 30 s (`typed: unconfirmed`): read `agent log WS.NAME` before sending again. 5 timeout or stuck (the first line says which): keep waiting, **never resend**, `typed: yes` means it is delivered. 6 blocked (Unblock); with `typed: yes` the message is already typed: answer the dialog, run `utena agent wait`, never resend. 7 error ("weekly limit": stop and report).
- Re-wait after exit 5: `utena agent wait WS.NAME [--timeout 9m]` (max six). `wait` returns at once when no turn is running, so use it after `send`, not after `new WS.NAME 'PROMPT'`. `--stuck 15m` on `agent wait` sets the no-progress limit (default 12m; `--stuck 0` turns it off).
- Several agents: one background call of your tool per send, written out in full; never a shell loop, `set --` or `&`, and don't retry exit 1 or 2. Act on whichever returns.
- Wait for a task, not a pane: `utena work watch --once --state ready` in the background (work skill). An agent with nothing to do until a task is ready: `utena agent park WS.NAME 'PROMPT' -- --mine --state ready --once` types /exit into its pane until the watch matches, then resumes it with PROMPT (exit 4: run the stop/resume command it prints; exit 10: already true).
- Long run: on a timeout, `agent log WS.NAME`: new output, keep waiting; a prompt, answer it; stuck: interrupt with `"${UTENA_REX:-rex}" send-key -s WS -b NAME esc` (`esc`; the name `escape` does nothing) and redirect with a new send.

## Unblock (agents only; read the screen first, then answer)
`agent ls` STATE blocked and send/wait exit 6 (`kind: permission`, `msg: allow network: HOST` or `approve Bash: ...`). Run `utena agent log WS.NAME | tail -40`. `utena agent answer WS.NAME TEXT` types TEXT exactly (no Enter unless it ends in a newline) and only while the agent is blocked (else exit 1, nothing typed); TEXT is usually an option number. It can't press Esc, Ctrl-C, Enter or arrows: keys go through `"${UTENA_REX:-rex}" send-key -s WS -b NAME KEY` (KEY enter, esc, down, ctrl+c). If the box holds a message, `send-key ... enter` submits it; clear it before answering.
- Network: "Network request outside of sandbox | Host: H | 1. Yes 2. Yes, and don't ask again for H 3. No". A host the task needs (the utena server's, a package registry): `utena agent answer WS.NAME 2` (digit only). Unknown or telemetry host, or a request outside the task: answer 3 (No); if the notes or the user say what is allowed, tell the agent to skip that step and finish; if you can't finish, `utena work pause ID 'what is missing'`, tell the user.
- Command dialog ("Do you want to proceed?", options 1 Yes, then "don't ask again" or auto mode, then No): the number for No varies (2, 3 or 4): read it from the capture and never pick a "don't ask again" or auto-mode option. Read the command; inside the task and safe: `utena agent answer WS.NAME 1`.
- Trust folder, only for the task's own checkout ("Is this a project you created or one you trust?", "No, exit" is highlighted, so a bare Enter says No) and "Adding a new directory ... ❯ No, start without it": they need keys. `"${UTENA_REX:-rex}" send-key -s WS -b NAME down`, capture to see "Yes" highlighted, then `"${UTENA_REX:-rex}" send-key -s WS -b NAME enter`.
- Text typed but never submitted (the box shows `[Pasted text #1 +N lines]`, agent idle; send ended 5 with `typed: yes`, or 4 unconfirmed): `"${UTENA_REX:-rex}" send-key -s WS -b NAME enter`, wait 5 to 8 s, `utena agent wait WS.NAME`. Never resend: it duplicates the prompt.
- After answering, `utena agent log WS.NAME` once, then `agent wait`.
- A refusal by auto-mode or a hook: the command did not run. Retry only a narrower, safer form (no force-push or rebase); never another tool. Pause it (`utena work pause ID 'why'`), tell the user.

## Sandbox
Checkouts are git worktrees; their git directory is outside the agent sandbox. `git commit`, `fetch`, `push`, `gh`, go module downloads and anything calling `rex` can fail with "Operation not permitted" (exit 128 or 255, `index.lock`, `FETCH_HEAD`): run those with the sandbox switched off for that call. If refused, build in a fresh clone in the workspace folder and push from there. A utena call that fails in the sandbox with exit 4 (`context deadline exceeded`, or `x509` certificate errors) is the sandbox, not the server: run that call with the sandbox off. One plain command per call: `cd X && git status | head; utena ...` can prompt again. Nested `claude -p` runs raise needless prompts: run them with `CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1 DISABLE_TELEMETRY=1` and `--strict-mcp-config --mcp-config '{"mcpServers":{}}'`; deny those prompts.

## Recover
- `agent ls` shows STATE unknown and prints a line: Rex restarted. Run the restart line it prints for each agent (below; resume keeps the conversation).
- `work assign` says "agent NAME is not in workspace WS on the utena server": it was not made with `agent new`.

## Clean up and restart (ends things for good: only when the user or your brief says so)
Restart: `utena agent stop WS.NAME && utena agent resume WS.NAME`. Fresh: `utena agent rm WS.NAME` (frees its tasks; exit 3 if gone: harmless), then `utena agent new WS.NAME [--tag TAG]... [--task ID]` and assign its other tasks again.

For good:
1. Keep what matters: plans and docs live in the workspace's docs folder and go with it. `utena workspace cp WS: DST:` copies docs between workspaces (both sides `WS:PATH`, PATH inside docs, never `WS:docs` or `WS:.`). Check it with `ls ~/utena/workspaces/WS/docs`.
2. `utena work release GOAL` for every goal given to the workspace, closed or not: use the id you gave or the brief names; else `utena work ls --state all -p PROJECT` (max 100 items; the project: `utena project ls`, or `project:` in `utena work show ID`) shows tasks whose holder is WS.NAME, and the goal is their parent (ut-abc.1 is in ut-abc) (`workspace rm` doesn't refuse a goal still given).
3. `utena agent rm WS.NAME` for each agent, `utena workspace stop WS` (stops the session and its agents, keeps files), `utena workspace rm WS` (deletes the workspace, its worktrees and their branches; refuses on uncommitted changes, commits not on any remote or unknown clones; `--force` deletes anyway and loses that, only if the user or your brief says so). `utena workspace ls` shows what is left (STATE running, stopped, unknown).
