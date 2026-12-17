# Review: models

- [ ] The top-level model.go is only a container and dispatcher.
- [ ] It changes a sub-model only through that sub-model's Update().
- [ ] It does not set component fields or work out what a component shows.
- [ ] Size goes down as a tea.WindowSizeMsg with the chrome already subtracted.
- [ ] It passes stores and messages down and lays out the parts.
