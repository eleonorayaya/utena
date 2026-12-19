# Spec: concurrent `agent new` on a stopped workspace

## Need

Two commands that find workspace WS stopped, `utena agent new` for two agents of WS or a `utena workspace start WS` beside an `agent new`, each run the start: `list` shows no session labelled WS, then each calls `new`. Rex lets two sessions carry one label, so WS ends with two sessions, each caller works in its own, and later commands that name WS fail with "more than one session is labelled WS" (or the checkout form of it).

## Build

When several sessions carry the label WS, the commands must agree on one of them without waiting, locks or local state, also across processes and for `-S` hosts. Rex session IDs are time-ordered: the **earliest** (smallest ID) wins.

1. `workspace start WS`: after `new`, list again. If an earlier session carries the label, kill the one just made and exit 1 as already running (the message and exit code of a start that finds WS running). A failed kill is exit 4 and the message says which session was left.
2. `agent new` on a stopped workspace treats that exit-1 outcome of the start as "running" and goes on in the earliest session; any other start failure is still its error. The pane is made in the earliest session, not in whichever session the caller created.

## Out of scope

- Locks, lock files, retries with sleeps, or any state kept by utena between commands.
- New flags, exit codes or environment variables.
- `docs` and skills: another task.

## Acceptance

1. Two `start WS` calls that both saw no session: the one whose session is not the earliest is killed and exits 1; the other prints WS, exit 0.
2. `agent new` that loses the start race makes its pane in the earliest session and prints what it prints now.
3. After the race, `agent send`, `agent ls`, `agent log` and `workspace checkout` on WS work: none fails with "more than one session".
4. With one session labelled WS nothing changes, and the same calls are made as now.

## Tests to add

- internal/rex: the earliest of several sessions with a label, and none for an unknown label.
- cmd/utena: `start` losing the race kills its own session and exits 1; the existing `start`, `agent` and `checkout` tests still pass with the extra `ls` call where one is added.
