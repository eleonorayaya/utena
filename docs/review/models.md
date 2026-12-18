# Review: models

- [ ] The top-level model.go is only a container and dispatcher.
- [ ] It changes a sub-model only through that sub-model's Update().
- [ ] It does not set component fields or work out what a component shows.
- [ ] Size goes down as a tea.WindowSizeMsg with the chrome already subtracted.
- [ ] A message type lives with the store or component that handles it; common holds only the page-frame contract (Page, OpenMsg, PushMsg, PopMsg), no feature messages. A page gets what it reads (theme, a store) at construction, and common imports no store.
- [ ] It passes stores and messages down and lays out the parts.
