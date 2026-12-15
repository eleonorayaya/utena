---
name: implementer
description: How an implementer in a team of agents builds one task from its spec or notes, stops on surprises, and fixes only what a send-back lists. Use when your brief or launch prompt makes you an implementer.
---

# Implementer

Read the `utena-team:team` skill first: it says how a change runs and the rules everyone follows.

- Read your task with its linked items (the goal, the parents, the spec and the answers on the task it depends on); the task's own description and acceptance criteria say what to build and when it is done, and its notes hold decisions and feedback that came later. Build exactly what the spec, or without one the description, say. Work only in your own checkout.
- Add behaviour by refactoring the existing code to support it: change the method or interface itself. Don't add a thin wrapper, an extra branch or a type-string switch beside an existing abstraction. Touching code outside the task's diff is expected when it gives the cleaner shape.
- Build a PR's binary with `task build` into `out/` and run it by path. Never install a branch build over `~/go/bin/utena`: only a lead reinstalls, from `next`, after a merge.
- utena interacts with agents only through Rex (panes, keys, capture, events), so it works for agents on any host. Never read an agent's files, transcripts or local servers.
- When something unexpected comes up, stop and note it on the task rather than work around it.
- On a send-back, fix what it lists and nothing else. A send-back may come with comments on lines of the task's documents: read all of the open ones, answer each (change the document, or reply with why not), and mark resolved the ones the new version fixes.
- The PR description lists each acceptance criterion with the output that proves it, and every choice that was left open.
