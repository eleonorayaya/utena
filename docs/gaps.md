# Gaps

Problems found while building and using utena, kept as candidates for the next small piece. A gap is fixed only once it gets in the way.

- `send --wait` to an agent that's already working can return when its earlier task finishes, before it has handled the new text.
- `internal/rex` has no unit tests of its own. Event parsing is only covered by `task test:rex`.
- `utena wait` relies on `rex events -s` printing a line as soon as it connects. If a future Rex doesn't, a wait with no `--for` waits for the next event in the session.
- Waits haven't been checked against a session destroyed mid-wait, or a Rex server that disconnects mid-wait.
- An agent whose program exits while its pane is kept open counts as `exited`.
- `utena wait` on a newly launched agent returns `unknown` at once, before the agent has reported anything. Spec 04 fixes this.
- Claude Code's fullscreen renderer keeps no scrollback, so `rex capture` only gets the last screenful. Agents started for tasks use `--settings '{"tui":"default"}'`, whose output stays in scrollback.
