# Skill evals

Cases for `claude plugin eval` that check what an agent does with the utena skills, from the commands it runs.

- Each case loads both plugins (`plugins/utena`, `plugins/utena-team`) and runs with and without them.
- The agent runs a fake `utena`, the script `cases/NAME/utena`. It appends each call to `bin/calls.log` and prints canned text. No server, no Rex. The prompt names it as `./bin/utena`, because the run's PATH can't be changed.
- Graders are regexes over `bin/calls.log`, so pass or fail comes only from the recorded utena commands.

Run from the repo root, outside the Bash sandbox (see `claude plugin eval --help`):

    claude plugin eval . --eval-dir evals --scaffold --trust-plugin --allow-tools Bash --no-publish --max-cost-usd 8 --json out.json

`--scaffold` runs each case's `fixture.sh`. `--runs N` and `--case GLOB` narrow a run. Results go to `evals/results/` (ignored by git).

A case that only checks "at most N" passes if the agent does nothing, so each case also has graders that show the fake was used.

Cases: `lead-small-goal`: the lead of a one-flag goal makes at most 2 tasks and at most 1 workspace. `impl-small-change`: the implementer of a one-flag task changes only `src/notes.py`, `src/store.py` and `tests/`, not `search.py` (a later task's), new source files or new top-level files; the fake utena logs the files changed since set-up as `changed: PATH` on `work done`.
