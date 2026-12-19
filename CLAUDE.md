# CLAUDE.md

utena drives coding agents that run in Rex panes. Read before changing anything:

- `docs/requirements.md`: what utena has to do. It is imported here, so you have it already:

@docs/requirements.md

- `docs/design.md`: the design. The code follows it.
- `docs/code-standards.md`: how the code is written.
- utena interacts with agents only through Rex (panes, keys, capture, events), so it works for agents on any host. Never read an agent's files, transcripts or local servers. Reviewers send back anything that does.
- Build a PR's binary with `task build` into `out/` and run it by path. Never install a branch build over `~/go/bin/utena`: only a lead reinstalls, from `main`, after a merge.

## Building

- Use `task <target>` from the repo root for everything. Never run `go` directly.
- Run `task test` (the fast suite, no database) while you work and before you hand over. Run `task test:db` only when the change touches a store, migration or SQL, and `task test:integration` only when it changes CLI behaviour end to end. CI runs every suite on the PR, so you don't run them to be sure. Why: the whole suite takes 10 to 15 minutes, and running it two or three times per task made agents slow.
- Tests may run from several workspaces at once on one shared Postgres container (`task test:db:postgres`, which runs only `internal/database` and the `TestStore_` tests): never run `task postgres:down`.
- A change that adds, renames or removes a command, flag, exit code or environment variable is not done until the skills in `plugins/utena/skills` say so, and the plugin version in `plugins/utena/.claude-plugin/plugin.json` is raised. The skill tests fail on a command or flag a skill names that doesn't exist, and on a new command no skill owns. Mark a command that deletes, stops or moves something with `markDestructive`.
- The utena skills teach how to use utena and nothing about how a team splits work. That lives in the `utena-team` plugin (`plugins/utena-team`), which names no utena commands.

## Changes and merging

- PRs go into `main`, and nobody pushes to it directly. eleonora merges them: an agent never merges a PR. Why: she wants to see everything that lands on `main`.
- While eleonora is away the facilitator says so, and then leads branch from `dev` (`--base dev`) and PRs target `dev`. Only the facilitator session merges reviewed PRs into `dev`, and only once the review passes on the current head, its CI checks pass, and `dev` hasn't moved since. When she is back she merges `dev` into `main`, and open PRs go back to `main`. Without that word from the facilitator, branch from `main` and target `main`.
- Don't add a module to go.mod, direct or indirect, without the person's approval (`docs/requirements.md`).
- `docs/requirements.md` changes only with the person's approval.
- Reviewers check a PR against the checklists in `docs/review` that apply to what it touches.
- Use utena to build utena. Where it can't yet do something, do it by hand.
- Only create or change files after an explicit go-ahead for that specific work. An answer to a narrow question isn't approval of a plan.
