# utena

`utena` is a small command-line tool on top of [Rex](https://www.superlogical.com/rex/docs/) for driving coding agents.

## Running the utena server

`utena server` needs a database, either SQLite or Postgres (set one, not both), and a token.

- Postgres: `server.database_url` in the config file, or `UTENA_DATABASE_URL`, for example `postgres://USER:PASSWORD@HOST/DB`.
- SQLite: `server.sqlite` in the config file, `UTENA_SQLITE`, or `--sqlite`, an absolute path to the database file (the directory is created with mode 0700).

Copy `record.db` only with the server stopped: SQLite also keeps `record.db-wal` and `record.db-shm` next to it. See `docs/design.md`, "Utena server database".

## Docs

- [Design](docs/design.md)
- [Code standards](docs/code-standards.md)
- [Specs](docs/specs/)
