# Review: suites

- [ ] A new test sits in the cheapest suite that can prove it: fast, then db, then integration.
- [ ] A test of a service or a command does not build a database; a test that does says why a fake would not do.
- [ ] A test that needs a real database is in a store or migration package, and runs in `task test:db`.
