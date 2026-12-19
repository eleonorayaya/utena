# Review: suites

- [ ] A new test sits in the cheapest suite that can prove it: fast, then db, then integration.
- [ ] A test of a service or a command does not build a database; a test that does says why a fake would not do.
- [ ] A new fake of a store or other interface is in the owning package's `testing.go`, and a store's fake has a contract test that runs the same cases on the fake and on the real store.
- [ ] A test that needs a real database is in a store or migration package, and runs in `task test:db`.
- [ ] A test runs on Postgres too (its name starts with `TestStore_`, or it is in `internal/database`) only when it tests SQL or a migration: a constraint, a transaction, concurrency in SQL, ordering or a dialect difference. Logic that does not depend on the engine runs once, on SQLite.
