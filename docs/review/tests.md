# Review: tests

- [ ] Tests use teatest and drive the model with key messages.
- [ ] A page, dialog or frame test asserts on stripped text and on the messages a key sends; it adds no golden file. Why: a shared component change rewrites every page golden that draws it, and two PRs regenerating the same golden conflict.
- [ ] A shared component has at most one small golden, only where its look cannot be asserted simply; otherwise its stripped text plus one assertion of its theme role.
- [ ] Themes are covered by one test, not by repeating every case.
- [ ] A width is tested where the layout changes at that width, with an assertion on what is cut or moved.
- [ ] No test scans the source tree for conventions.
- [ ] Each package owns its tests.
