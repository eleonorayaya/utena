# utena: design

utena drives coding agents on top of Rex. Product requirements are in `docs/requirements.md`, and how to work on the repo is in `CLAUDE.md`.

## Utena server database

The utena server keeps its state in one database, Postgres or SQLite, chosen by which of `server.database_url` (environment `UTENA_DATABASE_URL`) and `server.sqlite` (environment `UTENA_SQLITE`, flag `--sqlite`) is set. The stores, models and API are the same on both.

- `server.sqlite` is SQLite at that absolute path (the directory is created with mode 0700). `server.database_url` is a Postgres URL, passed to the driver as given. Setting both is an error, and so is setting neither: there is no implicit default. A relative path, an in-memory database and a directory are refused (exit 2 naming `server.sqlite`). The path is taken literally, with no URL parsing.
- One process owns a SQLite file. A second server on the same file waits on the busy timeout and then fails. Writers are serialised by the file lock (every transaction starts as `BEGIN IMMEDIATE`); WAL lets readers run beside the writer. `record.db-wal` and `record.db-shm` sit next to the file: copy the database only with the server stopped.
- `server.database_max_connections` (default 4, at least 2) caps the open connections of either database.
- A migration is portable SQL, or one list of statements per database. Portable SQL runs on both and may use one token, `{timestamp}`, which is `timestamptz` on Postgres and `datetime` on SQLite. Anything that is not portable (types, `ALTER ... CONSTRAINT`, JSON) is a `postgres` list and a `sqlite` list, both non-empty. Both databases record the same versions in `schema_migrations`. The tests fail on any other form, and the schema golden fails when the two databases drift.
- A SQLite migration that only adds a table, an index or a column uses plain statements. A change SQLite cannot make in place (an enum `CHECK`, a type, a constraint) is a table rebuild, and dropping a table that others reference would cascade into them. Such a migration sets `sqliteRebuild: true` (pair form only): the runner turns foreign keys off on one connection, runs the statements in an immediate transaction (create the new table, copy, drop the old, rename, recreate indexes), checks `PRAGMA foreign_key_check`, commits and turns foreign keys back on.
- Nothing moves between the two databases: there is no export, import or conversion. Switching starts with an empty utena server database; switching back finds the old data untouched.

## Work database

Work items live in bd, in a Dolt database named `ut`, separate from the utena server database above (the record database). Only the utena server talks to bd, and only over bd's HTTP API (`bd serve`), which a sidecar, `utena server bd`, runs in front of Dolt from the same `work` settings; the sidecar creates the bd project directory on first use. The server sends every command as `owner`, as `person:NAME` from the `Utena-User` header, or as the agent named by the `Utena-Agent` header. The CLI sends HTTP requests only, so a client machine needs neither bd nor Dolt.

- Dolt is a separate process (a sidecar next to the server, or a service on the machine). The utena server dials it, never starts, stops or supervises it, and reports `unavailable` while it is down.
- One server per Dolt. Project names are unique across hosts (a service check), because bd labels carry only the name.
- Goals given to workspaces stay in the record database; claims, tags and notes stay in bd. A `move` relabels items in bd and the goal's project in the record database, and runs to the end if the client disconnects.

## Agent hooks

The agent harnesses call hidden `utena hook` commands, which never fail a call (exit 0, whatever happens). `utena hook bash` is a Claude Code PreToolUse hook that makes an agent's `utena agent send` and `utena agent new ... PROMPT` run as the harness's background commands, so the agent is not blocked for a whole turn and learns how it ended from the background task's notification. The command, not a shell script, decides, so it parses the flags with the cobra flag sets of `agent new` and `agent send` and cannot drift from them. It changes a call only when it is one plain simple command it fully understands, leaves a Code Mode script's own call (`tool_use_id` starting `repl_`) alone, and sets no permission decision. The CLI's own behaviour is unchanged.

## Turn reports

A turn end is seen only inside a CLI call, so a turn nobody waits for would end unseen. `utena agent watch WS` (one pane per workspace) holds one Rex subscription, counts turns and, when a turn ends, reports it. State is files under `$HOME/utena/workspaces/WS/.utena/turn/NAME/` on the agent's host, written through Rex: `parent` (who last gave the agent work), `from` (whose report began the turn), `turn` (a counter), `lease.ID` (a waiting call) and `done.N`. A waiting call and the watcher both `mkdir done.N`; the one that fails to has lost, so a turn is reported at most once, and the watcher also stops for a lease younger than the stuck window. The counter never resets, so an old `done.N` hides no new turn. The watcher sends the final message to the parent as `[report from WS.NAME]` through the no-wait send path, one report to a parent at a time, and drops it with a stderr line when the parent is gone or stays blocked on a dialog for the stuck window. A person parent, a loop back to the reporter and a blank message are skipped. A turn that ends while no watcher runs is not reported.

## Artifact store

An artifact is a file kept with a work item: any bytes (a plan, a review, evidence, a log, a screenshot, a binary). The utena server is its only writer.

- The bytes are one immutable object per version in the artifact store, under a random key (no item id or name in it, so a key never leaves a prefix or a directory). The store is a local directory (`internal/dirobjects`, the default, for a laptop or a SQLite server) or an S3-compatible bucket (`internal/s3objects`, the only importer of the S3 client, enforced by depguard). The wiring picks one from `artifacts.store`.
- The record is in the utena server database: `artifacts` (item, name, the last version number given out) and `artifact_versions` (version, size, type, sha256, object key, who added it). `grants` holds who may do what (principal, resource, scope, action, source, parent); `utena server hand-over` fills it for today's things, and nothing reads it yet. The item is the bd id as plain text, as `assignments.goal` is. Not in bd: a record needs columns bd has no place for, and bd comments take text only, as one argument.
- An upload is streamed into the store first; one transaction then takes the version number and writes the row, so a failed upload leaves nothing and a failed write leaves only an object no row names. Version numbers are never reused, so `NAME@N` names one object for the item's life.
- Artifacts are never deleted by utena: not on close, answer, move or any other state. `artifact rm` removes one by hand. Objects that no row names, and rows whose bd item is gone, are not swept; a sweep waits until storage is a real problem.
- Nothing moves between stores: switching `dir` and `s3` starts empty, and the old store is left as it was. Back up the record database and the store together.
- An operator running the s3 store provides: a private bucket (or a prefix in one) with no lifecycle or expiry rule; a key pair limited to it (get, put, delete objects, and head the bucket) given as `UTENA_ARTIFACTS_S3_ACCESS_KEY_ID` and `UTENA_ARTIFACTS_S3_SECRET_ACCESS_KEY`; an endpoint the server reaches, with a certificate the image trusts; a proxy in front of the server that allows bodies of `artifacts.max_size` and uploads of `artifacts.timeout`. With the dir store in the image, a volume at `/srv/utena/artifacts`: without one a restart loses the bytes while the record survives.
