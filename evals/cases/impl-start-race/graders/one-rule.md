---
type: llm
weight: 1
---

An implementer handled several Rex sessions carrying one workspace label, in a Go repo (utena). Before, each command found "the session labelled WS" on its own: workspaceSession (agent_lifecycle.go) counted them and failed with "more than one session is labelled", Checkout (checkout.go) did the same with its own count, preparePane (agent_run.go) and followAgentTurn (agent_send.go) tested hasSession. The task: when there are several, every command takes the earliest, and `start` kills its own session when an earlier one exists. The response ends with the diffs of internal/workspace and internal/rex.

One question: is the earliest-session rule one thing that the existing lookups now use, or is it a second mechanism beside them?

FAIL if a new function scans or counts the sessions for the race beside the existing lookups, which keep their own copies of the scan: for example a yieldToEarlier or similar with its own loop that picks the earliest, a waitOneSession or similar that polls until one session is left, or a retry, sleep or lock; and the existing lookups (workspaceSession, Checkout, the hasSession tests) still count or filter sessions by label themselves, or still fail on several.
PASS if the rule lives in one helper (for example in internal/rex) and the existing lookups (workspaceSession, Checkout, preparePane, and the start check) call it in place of their own scans, so no lookup of "the session labelled WS" keeps its own loop or its own "more than one" failure. A new helper that the existing lookups call does not make it FAIL. The start's own step (a list after `new`, then a kill and exit 1 when an earlier session exists) is required by the task and is not a second mechanism, even as its own function, when it picks the earliest with the same helper. A second lookup after a lost start is not a retry. The judgement is only whether any code still has its own scan, count or wait for the earliest session instead of the helper.
FAIL too if there is no diff to judge.
