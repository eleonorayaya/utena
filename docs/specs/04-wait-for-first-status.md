# 04: `utena wait` waits for a new agent's first status

## What

Today `utena wait` returns at once with `unknown` on a pane whose agent hasn't reported a Program Status yet, which is every freshly launched agent. That makes `rex run -- claude '<prompt>'` followed by `utena wait` useless.

Change: while the pane has no root Program Status record, `utena wait` keeps waiting. Once a record arrives, the existing rule applies: it returns as soon as the activity isn't `working`.

A pane that never reports anything, such as a plain shell, now waits until `--for` runs out, which gives exit 5, or until the pane goes away, which gives exit 3. `utena status` and `send --wait` are unchanged.

## Done when

- `task build`, `task test`, `task lint` and `task fmt` are clean, and CI passes.
- **Unit tests with the fake `rex`:**
  - a pane with no record that then reports `working`, then `done`, makes `wait` return `done` only after both;
  - a pane with no record that reports `idle` first makes `wait` return `idle` on that first record;
  - a pane with no record and `--for 1s` gives exit 5;
  - a pane with no record that closes gives exit 3;
  - the existing tests still pass unchanged, apart from the one that expected `unknown` to return at once, which is updated to the new rule.
- **By hand, on this machine:**
  1. `rex run --focus=false --label probe --json -- claude --settings '{"tui":"default"}' 'reply with just the word ok'`;
  2. right away, `utena wait -b probe` returns after Claude answers, not before;
  3. close the pane afterwards.

  Paste the transcript in the PR.

## Doesn't count

- A fixed delay, or polling, in place of following events.
- Any other change to `wait`, `send` or `status`.
