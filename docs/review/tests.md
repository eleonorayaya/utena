# Review: tests

- [ ] Tests use teatest and drive the model with key messages.
- [ ] Each case has one golden at one width; a 46-column golden only where the layout changes at that width.
- [ ] Themes are covered by one test, not by repeating every golden.
- [ ] A test of a single fact uses a plain assertion, not a golden.
- [ ] No test scans the source tree for conventions.
- [ ] Each package owns its tests.
