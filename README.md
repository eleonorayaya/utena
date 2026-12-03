# utena

`utena` is a small command-line tool on top of [Rex](https://www.superlogical.com/rex/docs/) for driving coding agents.

## Running the utena server

`utena server` needs a database URL (`server.database_url` in the config file, or `UTENA_DATABASE_URL`), and a token.

- Postgres: any URL that is not `sqlite:`, for example `postgres://USER:PASSWORD@HOST/DB`.
- SQLite: `sqlite:///ABSOLUTE/PATH`, or the bare `sqlite:`, which means `$HOME/utena/record.db` (the directory is created with mode 0700).

Copy `record.db` only with the server stopped: SQLite also keeps `record.db-wal` and `record.db-shm` next to it. See `docs/design.md`, "Utena server database".

## Docs

- [Design](docs/design.md)
- [Code standards](docs/code-standards.md)
- [Specs](docs/specs/)
