# Review: stores

- [ ] A store holds one data type.
- [ ] It holds its data, its loading, loaded or failed state, when it was last refreshed, its last error, its actions in flight, and its own server calls.
- [ ] It knows nothing about other stores.
- [ ] It keeps data in the form that suits the data, not any one screen's use of it.
- [ ] Methods return the store and a tea.Cmd; each call has one concrete result message; Update is a plain switch.
- [ ] No marker interfaces, and no Verb or Target helpers.
- [ ] No optimistic updates and no undo: an action shows in flight until the server confirms.
- [ ] One refresh is one call of the store's client. The client may read several sources for it, in parallel, and skips what is known to be stopped.
- [ ] Request ordering is handled only where a test shows the race.
- [ ] A store imports no TUI package but store/fetch. It reaches the server through its own Client interface and its own client; only the work store and the fake import api, and the agents client also imports workspace, which reads agent state through Rex.
