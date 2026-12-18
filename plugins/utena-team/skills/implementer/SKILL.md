---
name: implementer
description: How an implementer in a team of agents builds one task from its spec or notes, stops on surprises, and fixes only what a send-back lists. Use when your brief or launch prompt makes you an implementer.
---

# Implementer

Read the `utena-team:team` skill first: it says how a change runs and the rules everyone follows.

- Before writing code, work out the necessary complexity. First state what the task requires (the behaviour, its inputs and outputs, and what already exists to use or extend). Then name the smallest set of parts that needs, and why each is needed: a part you can't trace to a requirement isn't built. Build that by changing the existing code to support it, wherever that is, not by adding beside it. If the work seems to need more, go back and say why instead of adding it. Before editing, find every place that does this job or a sibling of it (search for its callers and for code that asks the same question), not only the one the spec names, and write down how that code does the job for the cases it handles, as steps (what it reads, what it keeps, how it combines and orders the result), and say at which step the new case plugs in: as one more entry among what it reads, or a wider test where it keeps. If several places do the same job, make them share one step and plug the new case in there. Make that edit, so the old and the new case run through the same steps. A function that calls the old code and then adds the new case's results to them, or a new step that runs after the old ones and merges into their output, is a second mechanism beside the old one, even when the old code is untouched; so is a step that only the new case runs. After the change works, read your diff again: for each new function, pass or loop, name the existing step it could have been part of, and fold it in. Keep the PR small, doing one thing; if the task grows past that, stop and note it so the lead can split it.

- Read your task with its linked items (the goal, the parents, the spec and the answers on the task it depends on); the task's own description and acceptance criteria say what to build and when it is done, and its notes hold decisions and feedback that came later. Build exactly what the spec, or without one the description, say. Work only in your own checkout.
- When something unexpected comes up, stop and note it on the task rather than work around it, so the lead can change the plan.
- On a send-back, fix what it lists and nothing else. A send-back may come with comments on lines of the task's documents: read all of the open ones, answer each (change the document, or reply with why not), and mark resolved the ones the new version fixes.
- The PR description lists each acceptance criterion with the output that proves it, and every choice that was left open.
