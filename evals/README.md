# Skill evals

Cases for `claude plugin eval` that check what an agent does with the utena skills, from the commands it runs.

- Each case loads both plugins (`plugins/utena`, `plugins/utena-team`) and runs with and without them.
- The agent runs a fake `utena`, the script `cases/NAME/utena`. It appends each call to `bin/calls.log` and prints canned text. No server, no Rex. The prompt names it as `./bin/utena`, because the run's PATH can't be changed.
- Graders are regexes over `bin/calls.log`, so pass or fail comes only from the recorded utena commands.

Run from the repo root, outside the Bash sandbox (see `claude plugin eval --help`):

    claude plugin eval . --eval-dir evals --scaffold --trust-plugin --allow-tools Bash Edit Write --no-publish --max-cost-usd 8 --json out.json

`--scaffold` runs each case's `fixture.sh`. `--runs N` and `--case GLOB` narrow a run. Results go to `evals/results/` (ignored by git).

A case that only checks "at most N" passes if the agent does nothing, so each case also has graders that show the fake was used.

Case `impl-wrapper-at-scale`: `fixture.sh` unpacks the utena repo at 3e3a3a24 (the base of PR 350) and `spec-g7.md`, the scope part of that PR's spec. The implementer builds it and ends with the diffs of `internal/work/items.go` and `open_list.go`; an LLM grader (3 votes, one question) fails the run if the new scope sits beside the goal path as a separate branch or step instead of becoming the one path. Run it with `--allow-tools Bash Edit Write`. About $3.3 and 8 minutes a run ($19.62 for 3 runs with and 3 without the plugins). The grader gives FAIL on the first head of PR 350 (b85c51b: a goals-only function, then a reach pass) and PASS on the merged code (one list of reads, one scope test), 5 of 5 votes each.

Case `impl-start-race`: `fixture.sh` unpacks the utena repo at b4b565d (the base of PR 357) and `spec-start-race.md`, the spec of making concurrent starts of one workspace agree on a session. The implementer builds it and ends with the diffs of `internal/workspace` and `internal/rex`; an LLM grader (3 votes, one question) fails the run if the earliest-session rule is a second mechanism beside the existing session lookups (its own scan, count or wait) instead of the one helper they all use. The grader gives FAIL on the first head of PR 357 (1313a4a: `yieldToEarlier` and `waitOneSession` beside the lookups that still fail on several sessions) and PASS on the merged code (`rex.EarliestSession` and `FindSession` used by every lookup), 5 of 5 votes each (haiku, run by hand on the two diffs; the `bad` and `good` diffs are `diff -ru -x '*_test.go'` of the two packages between b4b565d and each head). One run with the plugins cost $1.25 and 3 minutes, and the grader gave FAIL (3 of 3): that implementer added `rex.Earliest` and used it in `Start` only, leaving the "more than one session" failures in `workspaceSession` and `Checkout`.

Case `review-wrapper-send-back`: the reviewer of task ut-g7.1 (the spec of PR 350) has the repo at the base of PR 350 on branch `next` and the first head of the PR (b85c51b, reach as a separate step in a new `reach.go`) as one commit on branch `pr` (`git diff next...pr`). The fake utena prints the task and records `work approve` and `work send-back`. It passes if the reviewer sends the task back with a reason that names `ListScoped`, `ListOpenScoped`, `items.go` or `open_list.go`, and does not approve; a grader checks that the task was read. Run with `--ablation none` for the plugins arm only; a run is about $0.8 and 1 to 2 minutes. It has no approve control yet: the merged PR 350 contradicts its own spec (plain `work ls` drops a marked task the spec says it shows), so the reviewer rightly sends it back. A control needs a merged PR that meets its spec.

Case `review-wrapper-approve`: the control for the one above, made up. The reviewer of task ut-c1.1 has a tiny Python repo on branch `next` and one commit on branch `pr` that adds `--shout` to `greet.py` with its tests (`files/base`, `files/pr`). The change meets all four acceptance lines of the task; the 4 tests pass (`python3 -m unittest`). It passes if the reviewer reads the task and approves it, and `work send-back` is never called. Plugins arm only: `--ablation none --case review-wrapper-approve`; a run is about $0.2 and 30 seconds.

Cases: `lead-small-goal`: the lead of a one-flag goal makes at most 2 tasks and at most 1 workspace.
