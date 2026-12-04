# utena

`utena` is a small command-line tool on top of [Rex](https://www.superlogical.com/rex/docs/) for driving coding agents.

## Running the utena server

`utena server` needs a database, either SQLite or Postgres (set one, not both), and a token.

- Postgres: `server.database_url` in the config file, or `UTENA_DATABASE_URL`, for example `postgres://USER:PASSWORD@HOST/DB`.
- SQLite: `server.sqlite` in the config file, `UTENA_SQLITE`, or `--sqlite`, an absolute path to the database file (the directory is created with mode 0700).

Copy `record.db` only with the server stopped: SQLite also keeps `record.db-wal` and `record.db-shm` next to it. See `docs/design.md`, "Utena server database".

## Teaching agents about utena

utena prints a guide for agents: `utena skill show`. Two small skills point at it, so that an agent knows when to reach for utena. Neither holds the guide, so it always matches the installed `utena`. utena installs nothing itself:

- **Claude Code:** install the plugin from this repository (a skill, no hooks):

      claude plugin marketplace add eleonorayaya/utena
      claude plugin install utena@utena

  The skill appears as `/utena:guide`. Plugin updates are separate from `utena`: turn on auto-update for the marketplace, or update the plugin by hand.
- **OpenCode:** run `utena skill setup`. It writes `~/.config/opencode/skills/utena/SKILL.md` and nothing else; `utena skill remove` takes it away again.

Whether a model invokes the skill when it should is not measured.

## Docs

- [Design](docs/design.md)
- [Code standards](docs/code-standards.md)
- [Specs](docs/specs/)
