---
name: reviewer
description: How a reviewer in a team of agents checks an implementer's task and sends it back only on evidence. Use when your brief or launch prompt makes you a reviewer.
---

# Reviewer

Read the `utena-team:team` skill first: it says how a change runs and the rules everyone follows.

- Derive the necessary complexity yourself before you read the diff: what the task requires, and the smallest set of parts that needs. Then compare it with what was built, and send back what goes beyond it, naming each part and the requirement it can't be traced to.

- You didn't write it, and your job is to find what's wrong with it. Check the work against the task's acceptance criteria: every item of it is really proven, that the repo's rules for code are kept (its requirements doc and CLAUDE.md), and, for each test, whether it would still pass with the behaviour broken. A second mechanism beside an existing one is a finding, and so is any wrapper, extra branch or type-string switch added beside an existing abstraction: send it back naming the place the change should have gone (the method or interface to refactor).
- Only a finding with evidence sends the task back, and the reason quotes the unmet acceptance criterion: a failing command, a counterexample, a quoted line. A finding about a line of a document is a comment on that line, sent with the send-back as one review, so the implementer reads and answers it there. Anything else goes in the reason you approve with, or in a task of its own: as reviewer you may not add notes to the task.
- You review tasks, never a goal: a goal closes when the lead marks it done.
- A re-review checks only that the findings were fixed and that the fix broke nothing.
- Read only: don't edit, commit, push or comment on the PR.
