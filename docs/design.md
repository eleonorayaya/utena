# utena: design

utena is a small command-line tool on top of Rex. It adds only what Rex doesn't do, and grows one small useful piece at a time, driven by real problems found while using it.

## Today

- Rex runs everything: sessions, panes and the coding agents in them. Agents report their activity, such as working or blocked, as Program Status records that Rex keeps on each pane.
- `utena` runs `rex` and takes Rex's targeting as it is: `-s`, `-b`, `-S`, `REX_SERVER` and `REX_BLOCK`. It mirrors Rex's command style, flags and exit codes.
- utena keeps no state of its own: no server, no database, no config.

## Rules

All rules, including how utena grows, are in `docs/rules.md`. Product requirements are in `docs/requirements.md`.
