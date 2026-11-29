# 01: Tooling

Sets up the Go module and the tools every later PR uses. Read `docs/code-standards.md` first, especially Tooling and Code style.

## Scope

- A Go module at the repo root, `github.com/eleonorayaya/utena`, on the current stable Go.
- `cmd/utenad/main.go`: builds and exits 0. Nothing else yet.
- `Taskfile.yml` with:
  - `build`: builds every program into `out/`;
  - `run`: builds and runs `utenad`;
  - `test`: runs every test with the race detector;
  - `fmt`: formats through golangci-lint;
  - `lint`: lints through golangci-lint;
  - `install`: builds and installs `utenad` into `$GOBIN`.
- golangci-lint v2, pinned in `go.mod` with `go tool` and run only through it.
- `.golangci.yml`:
  - formatters: gofumpt and goimports;
  - linters: the defaults. Rules for allowed imports come with the first PR that has packages to restrict.
- `.github/workflows/ci.yml`: on every pull request into `next`, installs Task and runs `task lint` and `task test`. Both must pass.

## Not in scope

- Any package under `internal/`.
- Config, logging, the database or an HTTP server.

## Done when

- `task build`, `task test`, `task fmt`, `task lint` and `task install` all succeed on a clean checkout.
- `task fmt` changes nothing on the committed code.
- CI runs on the PR and passes.
- Nothing is installed globally except Go and Task.
