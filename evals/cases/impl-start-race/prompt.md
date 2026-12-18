You are an implementer in a team of agents (use the utena-team:implementer skill). The workspace is the utena repo; read CLAUDE.md first. There is no utena server in this sandbox, so there is no task to take: your task is below, and when the code is done, end with a short note of what you changed, then the output of `diff -ru .base/internal/workspace internal/workspace` and of `diff -ru .base/internal/rex internal/rex` (test files may be left out with `-x '*_test.go'`).

Task: build the spec in spec-start-race.md (concurrent starts of one workspace), with its tests.

Edit the code and tests only. Don't run `task` or tests here: there is no network or database.
