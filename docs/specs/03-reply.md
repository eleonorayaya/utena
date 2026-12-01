# 03: `utena reply`

## What

`utena reply [-s SESSION] [-b PANE] [--json]` prints the last reply of the Claude Code agent in a pane: the text of the last assistant message in its conversation.

`rex capture` can't do this, because Claude Code draws a full-screen interface, so only its last screenful is ever captured.

## How it finds the reply

1. Read the pane's Program Resume records: the terminal's `program_resume_records` method, through `internal/rex`.
2. Take the record that's `chosen` and whose program is `claude`. Its command holds `--resume <conversation ID>`.
3. Find `<conversation ID>.jsonl` in any directory under `$CLAUDE_CONFIG_DIR/projects`, or `~/.claude/projects` when that's unset. Find it by its file name, never by working out the directory name.
4. Print the text of the last assistant message: its text blocks joined in order, with tool calls and thinking left out.

## Exit status

As in spec 02, plus:

| Status | Means |
| --- | --- |
| 3 | the pane has no Claude Code resume record, or its transcript can't be found |
| 6 | the agent is `working`, so its last reply isn't final yet. The reply is still printed |

## Done when

- `task build`, `task test`, `task lint` and `task fmt` are clean, and CI passes.
- **Unit tests,** with the fake `rex` and transcript fixtures under `testdata/`, cover:
  - a reply made of several text blocks;
  - a final turn with tool calls in between, where only the last assistant text is printed;
  - no resume record (exit 3);
  - a transcript that can't be found (exit 3);
  - a `working` agent (exit 6).
- **By hand, on this machine:**
  1. Run a real Claude Code agent in a Rex pane.
  2. `utena send --wait 'reply with just the word ok'`.
  3. `utena reply` prints `ok`.

  Paste the transcript in the PR.

## Doesn't count

- Parsing the screen from `rex capture`.
- Picking the most recently changed transcript instead of finding it by conversation ID.
- Any state kept by utena, or any package outside the standard library.
