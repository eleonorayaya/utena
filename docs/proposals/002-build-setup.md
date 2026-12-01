# 002: The minimum to build and test Go code

## Need

Proposal 001 is a Go CLI. Building it needs a Go module, a way to build, test and install it, and the checks the rules expect. The rules say to use `task` rather than running `go` directly, and the code standards name golangci-lint and CI. Everything was deleted, so none of this exists now.

## Proposal

- `go.mod`, with no dependencies.
- A Taskfile with `build`, `test` and `install`.
- `fmt` and `lint` through golangci-lint, pinned in `tools/go.mod` so its dependencies stay out of the main module.
- CI on PRs into `next`, running lint and test.

## Alternatives

- **Nothing:** run `go` directly. That breaks the rule.
- **Only `go.mod` and a Taskfile, without lint or CI:** less to build. Then formatting and lint depend on each implementer remembering, and nothing checks a PR before merge except the reviewer.
- **`gofmt` and `go vet` instead of golangci-lint:** standard tools with no pinned module, but fewer checks.
- **A Makefile instead of Task:** the rules name Task.

## Why

The code standards already decided Task, golangci-lint and CI. The question is whether lint and CI are needed for a first, tiny CLI, or can wait.

## Answers to the review

1. **CI:** no failure needs it before 001 merges. I accept the deferral. CI is added the first time a failing check gets merged unnoticed. I dropped the reviewer's other condition, "when the first real code PR is open", because this task's own PR would meet it at once.
2. **Task and Go:** both are installed on the orchestrator's machine. `go.mod` pins that machine's Go version. Hosts reached through Rex don't need Go or Task, because the CLI only runs on the orchestrator's machine and talks to hosts with `rex -S`.
3. **The module path** is `github.com/eleonorayaya/utena`, which is the repo's path. The `utena-next` rule is about default paths on disk, not the module path.
4. **`task install`** installs one binary, named `utena-next`, into `$GOBIN`. That keeps it from being confused with the old `utena`, which comes first on `PATH`.
5. **`task lint` and `task test` passing** is shown in the task's PR, on the real code from 001.
