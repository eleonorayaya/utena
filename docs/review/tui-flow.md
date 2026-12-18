# Review: TUI flow

- [ ] Standard Bubble Tea only: every Update returns (Model, tea.Cmd), with no wrapper type over commands or messages. Why: any Bubble Tea reader can follow the flow.
- [ ] An overlay closes by sending a close message through its command. Why: the frame needs no special return type to learn it.
- [ ] The frame owns every store (one per data type) and applies the stores' answer messages. Why: one place changes data, so pages cannot disagree.
- [ ] A page gets the store pointers it reads at construction and only reads them; it never calls a store's Update, fetch or mutate methods. Why: the frame is the only caller, so every call and answer passes through it.
- [ ] A page asks for what it needs in Init, as a request message the frame runs when it opens the page. Why: the page needs no flag to ask once.
- [ ] To change or fetch data, a page sends a request message (for example, a request to approve an item) that the frame turns into the store call. Why: a page stays testable without a server.
- [ ] Key order in the frame: always-on keys (ctrl+c), then the top overlay, then the page's Focused(); q and ? only when the page is not focused; every other key goes to the page and its focused component. Why: a focused input must receive every key.
- [ ] components/form holds the fields, one type per field kind with no flag branching. Why: a new kind is a new type, not a new branch in every field.
- [ ] A piece of UI with its own state and behaviour (a form such as new task or new goal, a dialog, a list section) is its own model with Update/View; a page composes such models and opens them, and holds none of their building, validation or result code. Why: pages stay small, and each model can be tested and reused on its own.
- [ ] A form is inline in a page or inside the generic dialog, and reports its outcome after Update; commands are only for the runtime. Why: the caller and a test see the outcome without running a command.
- [ ] A page or flow test sends keys and asserts on stripped text and on the messages sent, never on a golden of the whole screen. Why: a golden of a page fails for every change to a component it draws, so its diffs are reviewed as noise and parallel PRs conflict on it.
- [ ] Only an irreversible action asks for a confirm, before it happens. Why: a confirm on a reversible action only slows the person down.
- [ ] A failed action (approve, send back, create) is a toast; a failed refresh is the error line with r to retry; neither overwrites the other. Why: they have different causes and different fixes.
- [ ] Agent state comes through Rex (workspace.Service, as utena agent ls), never a server endpoint. Why: utena reaches agents only through Rex, so it works on any host.
