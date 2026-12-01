# UI Standards

These apply to any client of the utena server. The code standards in `code-standards.md` also apply.

- A client talks to the server only through its HTTP API, using the shared API client.
- The screen is built from child components. Each one owns its own state, input handling and rendering, and the parent only routes to them.
- Each component defines its keybindings in one keymap, and the help view is generated from it.
- Updates arrive through the server's wait streams, scoped to what the client is waiting on. After a reconnect, the client reads the current state again.
- Views get data through providers that wrap the API client. Tests fake the providers.
- The UI holds no business rules. If the UI needs a rule, the server exposes it.
