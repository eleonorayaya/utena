# utena: design

utena drives coding agents on top of Rex. Every piece starts as a proposal (in the artifacts directory while in progress, in `docs/proposals/` once settled), and only what's accepted there is built.

Rules are in `docs/rules.md`, and product requirements are in `docs/requirements.md`.

## Utena server database

The utena server keeps its state in one database, Postgres or SQLite, chosen by `server.database_url` (environment `UTENA_DATABASE_URL`). The stores, models and API are the same on both.

- A value starting with `sqlite:` is SQLite: `sqlite:///ABSOLUTE/PATH`, or the bare `sqlite:`, which means `$HOME/utena/record.db`. Every other value is a Postgres URL, passed to the driver as given. There is no implicit default: an empty value is an error. A relative path, a host, a query string, a fragment and an in-memory database are refused (exit 2 naming `server.database_url`).
- One process owns a SQLite file. A second server on the same file waits on the busy timeout and then fails. Writers are serialised by the file lock (every transaction starts as `BEGIN IMMEDIATE`); WAL lets readers run beside the writer. `record.db-wal` and `record.db-shm` sit next to the file: copy the database only with the server stopped.
- `server.database_max_connections` (default 4, at least 2) caps the open connections of either database.
- A migration is portable SQL, or one list of statements per database. Portable SQL runs on both and may use one token, `{timestamp}`, which is `timestamptz` on Postgres and `datetime` on SQLite. Anything that is not portable (types, `ALTER ... CONSTRAINT`, JSON) is a `postgres` list and a `sqlite` list, both non-empty. Both databases record the same versions in `schema_migrations`. The tests fail on any other form, and the schema golden fails when the two databases drift.
- A SQLite migration that only adds a table, an index or a column uses plain statements. A change SQLite cannot make in place (an enum `CHECK`, a type, a constraint) is a table rebuild, and dropping a table that others reference would cascade into them. Such a migration sets `sqliteRebuild: true` (pair form only): the runner turns foreign keys off on one connection, runs the statements in an immediate transaction (create the new table, copy, drop the old, rename, recreate indexes), checks `PRAGMA foreign_key_check`, commits and turns foreign keys back on.
- Nothing moves between the two databases: there is no export, import or conversion. Switching starts with an empty utena server database; switching back finds the old data untouched.
