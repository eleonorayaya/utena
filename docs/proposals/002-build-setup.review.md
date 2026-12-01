# Review: 002 the minimum to build and test Go code

## Verdict

**ACCEPT SIMPLIFIED**

The simplified version:

1. `go.mod` with no dependencies, and a Taskfile with `build`, `test`, `install`, `fmt` and `lint`. `test` runs with the race detector, as `docs/code-standards.md` says.
2. golangci-lint pinned with `go tool` in `tools/go.mod`, with a minimal `.golangci.yml`: gofumpt and goimports for `fmt`, and the default linters for `lint`. No depguard rules, custom linters or banned-call lists yet. Add each when there is code it would check.
3. `task install` installs only the one binary that proposal 001 builds, under its `utena-next` name (requirements: while the old utena is installed, `next` uses `utena-next` in every default path). `utena-server` waits until there is a server.
4. **No CI in this change.** Defer it, with the condition: add the workflow when the first real code PR is open, or the first time a failing check merges unnoticed. Record the deferral in `docs/code-standards.md`, since that file currently says "CI runs `task lint` and `task test` on every PR".

## Reasons

**Valid requirement.** Partly. `fmt` and `lint` as tasks are required by an existing rule: "Task is the only way to build, run, test, format and lint. Nobody runs `go` directly." With the code deleted, proposal 001 can't be implemented, or even compiled, without `go.mod` and a Taskfile. That need is real and immediate. CI is different. It serves no goal in `docs/requirements.md`, and no need for it has come up yet, because there is no code to break.

**Nothing.** Doing nothing blocks 001 outright, so `go.mod` and the Taskfile are not optional. Doing nothing about CI costs little today: the reviewer roles and the orchestrator are the check before merge into `next`, and `task lint` and `task test` can be run by hand. The proposal's own point that "nothing checks a PR before merge except the reviewer" is true, but the reviewer is a real check at this size.

**Alternatives.**
- *`gofmt` and `go vet` instead of golangci-lint:* the proposal doesn't justify rejecting this. The justification is that golangci-lint is already decided and approved (`docs/requirements.md`, `docs/code-standards.md`), and the planned depguard and import rules need it later. Setting it up now, with a pinned `tools/go.mod`, avoids a rewrite of `fmt` and `lint` later. That is enough, and the proposal should say so instead of leaving it as "the question".
- *Makefile:* rejected by rule. Fine.
- *Running `go` directly:* rejected by rule. Fine.
- *Tools beyond Task:* none needed.

**Simplification.** See the verdict. Dropped: CI, `utena-server` install, and any lint configuration beyond defaults. Kept because a rule demands them: the Taskfile with all five targets and the golangci-lint pin.

**Assumptions not checked** (I read the docs and repo only; I ran nothing):
- That `task` is installed on every machine that will run the agents, including remote hosts reached through Rex. The proposal doesn't say how Task or the Go toolchain gets there.
- That `go tool` with a separate `tools/go.mod` works with the Go version we pin, and that `task lint` can actually run golangci-lint from it. This is how the standards say to do it, but nobody has shown it working here.
- That `task lint` and `task test` pass on an empty or near-empty module, since "no Go files" is an error for some commands. It matters for the first PR.
- That CI on PRs into `next` is possible at all: the repo has no `.github` directory now, and the proposal doesn't say what runner or how Task and Go get installed there. (Moot if CI is deferred.)
- `code-standards.md` mentions a Rex-backed test target on a throwaway server. This proposal leaves it out, which I agree with. It belongs in the proposal that first needs it.

## Questions for the proposer

1. Why does the first PR need CI instead of the reviewer and a hand-run `task lint` and `task test`? Name a failure that has already happened or is likely before proposal 001 merges. If there isn't one, accept the deferral and the condition above.
2. How do Task and the Go toolchain get installed, and which Go version is pinned in `go.mod`? Where is it written down?
3. What is the module path, and does it fit the `utena-next` naming rule?
4. What does `task install` install, and where, given the old utena may be installed?
5. Show `task lint` and `task test` passing on the committed result, including on a module with a single trivial package.
