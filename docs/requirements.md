# Product requirements

What utena has to do, as decided with the owner. The design and the specs follow from this file.

## Now

- Drive coding agents that run in Rex panes: give an agent work, and know when it has finished, is blocked or has failed.
- See the activity of every agent in a Rex session at once.
- Work for agents on any host Rex can reach, through Rex's own `-S` and `REX_SERVER`.
- Support the task process in `docs/rules.md`: each task's roles live in one Rex session, as panes labelled by role. The orchestrator drives them through utena.

## Wanted later, added only when a real need shows up

- Sessions that utena sets up itself, with their repo checkouts and branches, and removes when they're done.
- Stopping a session and starting it again, with its agents resumed in their conversations.
- Notifications on your own device when an agent somewhere is blocked or finished.
- A central record of sessions across hosts.
- A UI, most likely Rex command-palette actions that call utena.
