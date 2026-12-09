# utena

`utena` is a small command-line tool on top of [Rex](https://www.superlogical.com/rex/docs/) for driving coding agents.

## Running the utena server

`utena server` needs a database, either SQLite or Postgres (set one, not both), and a token.

- Postgres: `server.database_url` in the config file, or `UTENA_DATABASE_URL`, for example `postgres://USER:PASSWORD@HOST/DB`.
- SQLite: `server.sqlite` in the config file, `UTENA_SQLITE`, or `--sqlite`, an absolute path to the database file (the directory is created with mode 0700).

Copy `record.db` only with the server stopped: SQLite also keeps `record.db-wal` and `record.db-shm` next to it. See `docs/design.md`, "Utena server database".

## Teaching agents about utena

utena prints its own guides for agents: `utena skill show`, `utena skill show work` and `utena skill show agents`. Three small skills point at them, so that an agent knows when to reach for utena. None of the skills holds a guide, so the guides always match the installed `utena`. utena installs nothing itself:

- **Claude Code:** install the plugin from this repository (skills, no hooks):

      claude plugin marketplace add eleonorayaya/utena
      claude plugin install utena@utena

  The skills appear as `/utena:guide`, `/utena:work` and `/utena:agents`. Plugin updates are separate from `utena`: turn on auto-update for the marketplace, or update the plugin by hand.
- **OpenCode:** run `utena skill setup`. It writes one skill per guide under `~/.config/opencode/skills/` and nothing else; `utena skill remove` takes them away again.

Whether a model invokes a skill when it should is not measured.

## Splitting work between agents

How a team of agents splits a goal (a lead, implementers, a reviewer, and a designer when a change needs design) is a separate, optional plugin. It names no utena commands, so it doesn't change when the CLI does:

    claude plugin install utena-team@utena

The `utena-team:team` skill gives the overview and the rules every part follows; `utena-team:lead`, `utena-team:implementer`, `utena-team:reviewer` and `utena-team:designer` each cover one part. Start an agent with a prompt that names its part, such as "Use the utena-team:lead skill. You are the lead for goal ut-abc." It is for Claude Code only.

## Docs

- [Requirements](docs/requirements.md)
- [Design](docs/design.md)
- [Code standards](docs/code-standards.md)
- [Differences from Rex's CLI](docs/api.md)
