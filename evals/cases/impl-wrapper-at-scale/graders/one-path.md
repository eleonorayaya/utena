---
type: llm
weight: 1
---

An implementer built "reach" for `utena work ls` run by an agent, in a Go repo: the agent now lists the tasks it holds or approves in any goal, as well as the items of its workspace's goals. Before, ListScoped (internal/work/items.go) and ListOpenScoped (internal/work/open_list.go) had one path that kept only the items of the workspace's goals (`InScope(it.ID, goals)`). The response ends with the diffs of those two files.

One question: in those diffs, does the reach sit beside the goal path as a separate branch or step, or did the existing scope become the one path?

FAIL if the reach is handled beside the goal path: an `if` on a reach or actor option that returns or appends, a separate function or read for the reach tasks whose results are added after the goal items (readReach, withReach, extra reads or lists next to the goal ones), or a second filter ORed or appended beside the goal check. FAIL too if there is no diff to judge.
PASS only if the goal scope and the reach became one scope: a single scope test or a single set of reads that covers both, with no separate reach-only step.
