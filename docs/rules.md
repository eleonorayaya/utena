# Rules

Every rule we've decided, in one place. A new rule is added here as soon as it's decided. The rules enforcer checks each spec against this file before it goes to an implementer.

## Working with the owner

- Create or change files only after an explicit go-ahead for that specific work. An answer to a narrow question isn't approval of a plan.
- Everything goes into artifacts: files in the repo or on a PR, not chat. A decision that isn't written down hasn't been made.
- When something unexpected comes up, stop before working around it, and write down:
  - the new fact;
  - which assumption it breaks;
  - the options, including deleting or redesigning finished work, judged by how simple the result would be.

  Finished work counts for nothing when choosing. "Zoom out" from the owner forces this at any point.
- Never state something as fact without checking it first. Claims about how Rex behaves are checked on a throwaway Rex server before anything relies on them.
- No package outside the standard library without the owner's explicit approval. Approved so far: chi, GORM, testify, OpenTelemetry, golangci-lint, `gorm.io/driver/postgres` and `jackc/pgx`.

## Growing utena

- A piece is added only for a real need that came up while using utena. Its spec names the moment that need came from, with evidence: a PR, a transcript or a `gaps.md` entry.
- A spec covers only what that need requires. Anything utena is still useful without is left out.
- Gaps found along the way go in `docs/gaps.md`. A gap is fixed only once it actually gets in the way.

## Tasks

- Each task has a directory, `docs/tasks/NN-name/`, holding its spec and every artifact produced for it.
- Before a spec goes to an implementer, the design auditor and the rules enforcer must both sign it off, each in their own artifact. A spec without both sign-offs isn't sent.
- Roles are one-shot agents. Each one gets its brief from `docs/roles/`, writes its artifact, and is done. Every role in a task runs as a labelled pane, named after its role, in that task's Rex session.
- Role agents run Claude Code with `--settings '{"tui":"default"}'`, so their output stays in Rex's scrollback.
- The orchestrator starts each role, waits for it with `utena send --wait`, reads its artifact, and decides the next step. Results come from artifacts, not from reading an agent's screen or conversation.
- A review finding blocks only with evidence: a failing command, a counterexample or a reproduction. Anything else is a note. After two review rounds that don't resolve a blocking finding, it goes to the owner.
- Once a review passes, the orchestrator merges the PR into `next`, then removes the task's Rex session, worktree and branch.
- The orchestrator supervises every agent it starts and answers their prompts. It never hands that to the owner.

## Design

- Use Rex as the transport, runtime and supervisor wherever it can do the job, rather than reinventing it. Tight coupling to Rex is fine.
- The CLI mirrors Rex's command structure, flags, target rules and exit codes as closely as possible, unless that causes a problem. Any difference is written down, with why.
- Agents are addressed by pane label. A role's label is its role name.
- All product code reaches Rex only through `internal/rex`, which always passes `--autostart=false`. Test setup may run `rex` directly, for example to start a throwaway Rex server.
- While the old utena is installed, `next` uses `utena-next` in every default path.

## Code

- Use `task <target>` for everything, and never run `go` directly.
- No code comments.
- `docs/code-standards.md` has the rest. Its sections about things the code doesn't have yet, such as HTTP or a database, don't apply.
