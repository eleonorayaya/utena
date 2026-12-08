# utena agents: set up, start, drive, unblock, clean up

An agent is a Claude Code or OpenCode pane that utena started in a workspace and recorded on the utena server. Names (workspace WS, agent NAME) are lowercase letters, digits and hyphens.

## Set up
First time on a machine is the user's job; if a command fails because nothing is set up, tell them: `utena config set server URL`, `utena login` (or `utena config set token`, read from standard input), `utena host add NAME ENDPOINT` (ssh://, unix:// or http(s)://) then `utena config set host NAME`, `utena repo add NAME URL`, `utena project new NAME --repo REPO`. Check: `utena host ls`, `utena repo ls`, `utena project ls`.

One workspace per goal, named after it:
1. `utena workspace new WS` (`-S HOST` names a host); it prints the docs folder path.
2. `utena workspace checkout -w WS REPO --branch BRANCH --base BASE`: REPO is a known repo name or a git URL; write the same URL the same way each time (else exit 4 "already used for another URL"). Shared files go in the workspace's docs folder, outside git (`utena workspace new` prints its path).
3. `utena workspace start WS` (exit 1: already running; exit 3: no row yet, run `workspace new`).
4. Start each agent (`--kind opencode` for OpenCode): `utena agent run -w WS --model MODEL --tag TAG NAME 'PROMPT'`. `utena agent run -w WS --tag TAG --tag TAG2 NAME` tags it (repeatable); a bare `utena work take` needs a tag. PROMPT is optional, can't start with `-`; `run` does not wait for a turn, so to start work and learn when it ends use `run NAME` then `agent send`. Arguments after `--` go to the program.
5. Wait about 20 s, then `utena agent ls -w WS` (STATE idle, working, done, blocked, error, parked, stopped, unknown) and `utena pane capture -w WS -b NAME` for each: first-run dialogs show here (see Unblock).
6. Give the work: `utena work assign GOAL -w WS`, then tasks to agents (work skill). Keep two or three workspaces running; stop finished ones.

## Give a task and wait without blocking
- Put what the agent must do in notes on its task; the message is only the nudge. Message an agent only with `utena agent send`, which waits for its turn to end. `utena pane send` types into the input box: mid-turn the text just sits there, and if a permission dialog then appears Claude says "Send or clear your message to answer" and the dialog can't be answered. Message template (one task, one agent):

    You are NAME, an agent of workspace WS. Your task is ID: utena work show ID (the notes say what to do and where).
    Work only inside PATH. Write only PATH2. Don't commit or push unless the notes say so.
    Done: end your turn with one line and run utena work close ID --reason 'END LINE'.
    Blocked: utena work note ID 'what is missing', then utena work tag ID blocked; don't close.

- `utena agent send -w WS --for 20m NAME 'MESSAGE'` waits for any running turn to end, types the message, waits for the new turn to end. Run it as a background command of your tool (the Bash tool stops waiting at 10 minutes and moves it to the background anyway); you are woken when it exits. One per agent; don't start it twice; its output arrives late. Never pipe it into `tail` or `head` (the exit status is lost): use `; echo "exit=$?"`.
- Output: first line the state, then `kind:`, `msg:`, `typed: yes|unconfirmed|no`. Exit: 0 turn ended: read the reply (`utena pane capture -w WS -b NAME`) and `utena work show ID`. 1 it was blocked at the start, nothing typed: answer, then send again. 2 bad command line. 3 workspace not running, no such pane, or it closed. 4 Rex or server failure, or typed but no turn started within 30 s (`typed: unconfirmed`): capture before sending again. 5 timeout or stuck (the first line says which): keep waiting, **never resend**, `typed: yes` means it is delivered. 6 blocked (Unblock); with `typed: yes` the message is already typed: answer the dialog, run `utena agent wait`, never resend. 7 error (`msg:`; "weekly limit": report it, don't retry).
- Re-wait after exit 5: `utena agent wait -w WS --for 9m NAME` (up to six times). `wait` returns at once when no turn is running, so use it after `send`, not after `run NAME 'PROMPT'`. `utena agent wait -w WS --stuck 15m NAME` sets the no-progress limit (default 12m, 20 times that while a background process runs; `utena agent wait -w WS --stuck 0 NAME` turns it off). A stuck send tags the agent's claimed tasks `stuck`: clear with `utena work tag ID stuck --rm`.
- A short nudge is fine: `utena agent send -w WS --for 1m NAME 'Read the new note on ID.'` exits 5 `typed: yes`; the work is in the notes.
- Several agents: one background send each; act on whichever returns. Don't poll with `pane capture` or `agent ls` loops, and never loop on a command that failed with exit 2 or 1: it will fail the same way every time.
- Wait for a task to be ready or closed instead of for a pane: `utena work watch --once` in the background (work skill). An agent with nothing to do until a task is ready: `utena agent park -w WS NAME --then 'PROMPT' -- --mine --ready --once` types /exit into its pane until the watch matches, then resumes it with PROMPT (exit 4: it prints the stop and resume command to run; exit 10: already true).
- Read a long run: when a send times out, capture the screen. New output or a moving token count: keep waiting. A prompt: answer it. Stuck: Escape (`"${UTENA_REX:-rex}" send-key -s WS -b NAME escape`) and redirect with a new send.

## Unblock: read the screen first, then answer
`agent ls` STATE blocked and send/wait exit 6 (`kind: permission`, `msg: allow network: HOST` or `approve Bash: ...`). Run `utena pane capture -w WS -b NAME | tail -40`. Never answer a dialog you haven't read. `utena pane send` only types text: an option number works when the input box is empty; Escape, Ctrl-C and Enter can't be sent that way (a newline only adds a line). Keys: `"${UTENA_REX:-rex}" send-key -s WS -b NAME KEY` (NAME from `utena pane ls -w WS`; KEY enter, escape, down, ctrl+c). If the box holds a message, `send-key -b NAME enter` submits it or clear it first, then answer.
- Network: "Network request outside of sandbox | Host: H | 1. Yes 2. Yes, and don't ask again for H 3. No". A host the task needs (the utena server's own, a package registry): `utena pane send -w WS -b NAME 2` (digit only, no Enter). Unknown host or a request outside the task: don't answer; `utena work note` and `utena work tag ID blocked`, tell the user. A task can ask several times ("1 of 3"): answer each. A host that is bd or tool telemetry: answer 3 (No).
- "Do you want to proceed? 1. Yes 2. No" for a command: read the command; inside the task and safe: `utena pane send -w WS -b NAME 1`. It auto-blocks after a countdown (about two minutes).
- Trust folder ("Is this a project you created or one you trust?", "No, exit" is highlighted, so a bare Enter says No) and "Adding a new directory ... ❯ No, start without it": they need keys. `"${UTENA_REX:-rex}" send-key -s WS -b NAME down`, capture to see "Yes" highlighted, then `"${UTENA_REX:-rex}" send-key -s WS -b NAME enter`. Only for the task's own checkout. `agent run` writes the trust record itself, so you see this mainly in a new folder (`ready: timed out waiting for NAME`, or `trust: the dialog is still showing`).
- Text typed but never submitted (the input box shows `[Pasted text #1 +N lines]`, the agent is idle, send ended 5 with `typed: yes`, or 4 unconfirmed): `"${UTENA_REX:-rex}" send-key -s WS -b NAME enter` (verified to submit a stuck input), wait 5 to 8 s, `utena agent wait -w WS NAME`. Never resend: it duplicates the prompt.
- After answering, `utena pane capture` again (the dialog may repeat), then `agent wait`. `agent send` to an agent still blocked exits 1 and types nothing.
- A refusal by auto-mode or a hook: the command did not run. Retry only a narrower, safer form (no force-push or rebase: merge and push normally); never another tool for the same effect. Note it, tag it blocked, tell the user.
- Weekly limit (exit 7): stop, report.

## Sandbox
Checkouts are git worktrees; their git directory sits outside the agent sandbox. `git commit`, `fetch`, `push`, `gh`, go module downloads and anything calling `rex` can fail with "Operation not permitted" (exit 128 or 255, `index.lock`, `FETCH_HEAD`): run those with the sandbox switched off for that call. If that is refused, build in a fresh clone inside the workspace folder and push from there; leave the checkout read-only. A utena call that times out in the sandbox (exit 4 `context deadline exceeded`) works outside it. One plain command per call: `cd X && git status | head; utena ...` can prompt again. Nested `claude -p` runs load the user's MCP servers and plugins and raise prompts for hosts you don't need: run them with `CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1 DISABLE_TELEMETRY=1` and `--strict-mcp-config --mcp-config '{"mcpServers":{}}'`, and deny those prompts.

## Recover
- `agent ls` shows STATE unknown and prints a line: Rex restarted. Run the restart line it prints for each agent (below; resume keeps the conversation).
- `work assign` says "agent NAME is not in workspace WS on the utena server": it was not made with `agent run`. `pane run` panes are shells, not agents.

## Clean up and restart (ends things for good: only when the user or your brief says so)
Restart: `utena agent stop -w WS NAME && utena agent resume -w WS NAME` (the unknown-STATE fix). Fresh start (empty context, or a missing tag): `utena agent rm -w WS NAME` (frees its tasks, forgets it; exit 3 if gone: harmless), then `utena agent run -w WS --tag TAG NAME`.

For good:
1. Keep what matters: plans and docs live in the workspace's docs folder and go with the workspace. `utena workspace cp WS:PATH DST:PATH` copies docs between workspaces; attach plans to their goal.
2. `utena work release GOAL` for every goal given to the workspace, closed or not (`workspace rm` refuses while any is; closing a goal doesn't release it: read from the code, not run).
3. `utena agent rm -w WS NAME` for each agent, `utena workspace stop WS` (stops the session and its agents, keeps files), `utena workspace rm WS` (deletes the workspace, its worktrees and their branches). `utena workspace ls` shows what is left (STATE running, stopped, unknown).
