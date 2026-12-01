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
