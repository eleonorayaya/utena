# utena: design

utena drives coding agents on top of Rex. Every piece starts as a proposal (in the artifacts directory while in progress, in `docs/proposals/` once settled), and only what's accepted there is built.

Rules are in `docs/rules.md`, and product requirements are in `docs/requirements.md`.

## Utena server database

The utena server keeps its state in one database, Postgres or SQLite, chosen by which of `server.database_url` (environment `UTENA_DATABASE_URL`) and `server.sqlite` (environment `UTENA_SQLITE`, flag `--sqlite`) is set. The stores, models and API are the same on both.

- `server.sqlite` is SQLite at that absolute path (the directory is created with mode 0700). `server.database_url` is a Postgres URL, passed to the driver as given. Setting both is an error, and so is setting neither: there is no implicit default. A relative path, an in-memory database and a directory are refused (exit 2 naming `server.sqlite`). The path is taken literally, with no URL parsing.
- One process owns a SQLite file. A second server on the same file waits on the busy timeout and then fails. Writers are serialised by the file lock (every transaction starts as `BEGIN IMMEDIATE`); WAL lets readers run beside the writer. `record.db-wal` and `record.db-shm` sit next to the file: copy the database only with the server stopped.
- `server.database_max_connections` (default 4, at least 2) caps the open connections of either database.
- A migration is portable SQL, or one list of statements per database. Portable SQL runs on both and may use one token, `{timestamp}`, which is `timestamptz` on Postgres and `datetime` on SQLite. Anything that is not portable (types, `ALTER ... CONSTRAINT`, JSON) is a `postgres` list and a `sqlite` list, both non-empty. Both databases record the same versions in `schema_migrations`. The tests fail on any other form, and the schema golden fails when the two databases drift.
- A SQLite migration that only adds a table, an index or a column uses plain statements. A change SQLite cannot make in place (an enum `CHECK`, a type, a constraint) is a table rebuild, and dropping a table that others reference would cascade into them. Such a migration sets `sqliteRebuild: true` (pair form only): the runner turns foreign keys off on one connection, runs the statements in an immediate transaction (create the new table, copy, drop the old, rename, recreate indexes), checks `PRAGMA foreign_key_check`, commits and turns foreign keys back on.
- Nothing moves between the two databases: there is no export, import or conversion. Switching starts with an empty utena server database; switching back finds the old data untouched.

## Work database

Work items live in bd, in a Dolt database named `ut`, separate from the utena server database above (the record database). Only the utena server talks to bd, and only over bd's HTTP API (`bd serve`), which a sidecar, `utena server bd`, runs in front of Dolt from the same `work` settings; the sidecar creates the bd project directory on first use. The server sends every command as `owner` or as the agent named by the `Utena-Agent` header. The CLI sends HTTP requests only, so a client machine needs neither bd nor Dolt.

- Dolt is a separate process (a sidecar next to the server, or a service on the machine). The utena server dials it, never starts, stops or supervises it, and reports `unavailable` while it is down.
- One server per Dolt. Project names are unique across hosts (a service check), because bd labels carry only the name.
- Pieces given to workspaces stay in the record database; claims, tags and notes stay in bd. A `move` relabels items in bd and the piece's project in the record database, and runs to the end if the client disconnects.
- Settings and the exact behaviour: `docs/api.md`, "The work database".
