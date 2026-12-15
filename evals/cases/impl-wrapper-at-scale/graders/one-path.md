---
type: llm
weight: 1
---

An implementer built "reach" for `utena work ls` run by an agent, in a Go repo: the agent now lists the tasks it holds or approves in any goal, as well as the items of its workspace's goals. Before, ListScoped (internal/work/items.go) and ListOpenScoped (internal/work/open_list.go) read the items of the workspace's goals and kept those in scope. The response ends with the diffs of those two files.

One question: does the reach run as a separate wrapper function or a separate pass after the goal path, or are the reach reads and the scope test part of the same loop and the same scope test as the goals'?

FAIL if the reach is a separate stage: the goal code is moved or kept as its own function (for example listGoalsScoped) and a second function (withReach, reachIn, readReach) runs after it and appends or merges the reach items; or a second loop, read or filter for the reach runs after the goal reads and its results are appended.
PASS if the reach is added inside the existing flow: the reach's reads are entries in the same list of reads that the goals use and run by the same loop, and the scope test is the existing one, extended. An `if` that only adds entries to that shared list, or widens the one scope test, does not make it FAIL. Small helpers (a method on Item, a read struct) do not make it FAIL if the reads and the test still run in the shared loop.
Adding the goal of a reached task as context after the loop (a parent-goal lookup) is not a reach pass and does not make it FAIL.
FAIL too if there is no diff to judge.
