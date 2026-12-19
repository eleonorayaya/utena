package e2e

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	openTaskJSON   = `[{"id":"ut-1.2","title":"The task","status":"open","issue_type":"task","labels":["project:alpha"]}]`
	pausedTaskJSON = `[{"id":"ut-1.2","title":"The task","status":"open","issue_type":"task","labels":["project:alpha"],"assignee":"ws.impl","dependencies":[{"id":"ut-g5","dependency_type":"blocks","status":"open"}]}]`
	pauseGateJSON  = `[{"id":"ut-g5","title":"waiting for the vendor","status":"open","issue_type":"gate","await_type":"pause"}]`
	humanGateJSON  = `[{"id":"ut-g5","title":"ask","status":"open","issue_type":"gate","await_type":"human"}]`
	goalOnlyJSON   = `[{"id":"ut-1","title":"Ship it","status":"open","issue_type":"epic","labels":["project:alpha"]}]`
	closedTaskJSON = `[{"id":"ut-1.2","title":"The task","status":"closed","issue_type":"task","labels":["project:alpha"]}]`
)

func init() {
	// Log: the gate shape; pausing a task under enforce runs in daily_flows_test.go.
	addLog("pause: a task is paused with one pause gate that blocks it", func(t *testing.T, e *env) {
		e.Shim.ReplyFor("show", openTaskJSON, "", 0)
		e.Shim.ReplyFor("gate", `{"id":"ut-g5"}`, "", 0)

		res := e.Run("work", "pause", "ut-1.2", "waiting for the vendor")

		require.Equal(t, 0, res.Code, res.Stderr)
		assert.Equal(t, "ut-g5\n", res.Stdout)
		assert.Equal(t, [][]string{
			e.BdCall(osActor(t), "show", "ut-1.2", "--json", "--readonly"),
			e.BdCall(osActor(t), "gate", "create", "--type", "pause", "--blocks", "ut-1.2", "--title=waiting for the vendor", "--json"),
		}, e.BdCalls())
	})

	// Log: the gate shape; pausing a goal under enforce runs in daily_flows_test.go.
	addLog("pause: a goal is paused the same way", func(t *testing.T, e *env) {
		e.Shim.ReplyFor("show", goalOnlyJSON, "", 0)
		e.Shim.ReplyFor("gate", `{"id":"ut-g6"}`, "", 0)

		res := e.Run("work", "pause", "ut-1", "freeze for the release")

		require.Equal(t, 0, res.Code, res.Stderr)
		assert.Equal(t, "ut-g6\n", res.Stdout)
		calls := e.BdCalls()
		require.Len(t, calls, 2)
		assert.Equal(t, e.BdCall(osActor(t), "gate", "create", "--type", "pause", "--blocks", "ut-1", "--title=freeze for the release", "--json"), calls[1])
	})

	add("pause: an agent the server does not know is refused before any bd call", func(t *testing.T, e *env) {
		e.Shim.ReplyFor("show", openTaskJSON, "", 0)
		e.Shim.ReplyFor("gate", `{"id":"ut-g5"}`, "", 0)
		e.Env("UTENA_WORKSPACE", "ws")
		e.Env("UTENA_AGENT", "impl")

		res := e.Run("work", "pause", "ut-1.2", "what is missing")

		assert.Equal(t, 3, res.Code, res.Stderr)
		assert.Contains(t, res.Stderr, "agent impl is not in workspace ws")
		assert.Empty(t, e.BdCalls())
	})

	// Log: the one-pause rule.
	addLog("pause: a paused item is paused once and a human wait does not count", func(t *testing.T, e *env) {
		e.Shim.ReplyFor("show", pausedTaskJSON, "", 0)
		e.Shim.ReplyWhen([]string{"show", "ut-g5"}, pauseGateJSON, "", 0)

		res := e.Run("work", "pause", "ut-1.2", "again")

		assert.Equal(t, 1, res.Code, res.Stderr)
		assert.Empty(t, res.Stdout)
		assert.Contains(t, res.Stderr, "already paused (ut-g5)")
		for _, c := range e.BdCalls() {
			assert.NotEqual(t, "gate", c[4], "no second gate is made")
		}

		e.Shim.ReplyWhen([]string{"show", "ut-g5"}, humanGateJSON, "", 0)
		e.Shim.ReplyFor("gate", `{"id":"ut-g7"}`, "", 0)

		res = e.Run("work", "pause", "ut-1.2", "now paused")

		require.Equal(t, 0, res.Code, res.Stderr)
		assert.Equal(t, "ut-g7\n", res.Stdout)
	})

	// Log: the closed and unknown item refusals.
	addLog("pause: a closed item and an unknown item are refused", func(t *testing.T, e *env) {
		e.Shim.ReplyFor("show", closedTaskJSON, "", 0)

		res := e.Run("work", "pause", "ut-1.2", "x")

		assert.Equal(t, 1, res.Code, res.Stderr)
		assert.Empty(t, res.Stdout)
		assert.Len(t, e.BdCalls(), 1, "one read, no gate")

		e.Shim.ReplyFor("show", "", "Error: no issue found matching \"ut-9\"", 1)

		res = e.Run("work", "pause", "ut-9", "x")

		assert.Equal(t, 3, res.Code, res.Stderr)
	})

	add("pause: a bad id or text exits 2 with no bd call", func(t *testing.T, e *env) {
		for _, args := range [][]string{
			{"work", "pause", "bad id", "x"},
			{"work", "pause", "ut-1.2", ""},
			{"work", "pause", "ut-1.2", "a\nb"},
			{"work", "pause", "ut-1.2"},
			{"work", "resume", "bad id"},
		} {
			res := e.Run(args...)

			assert.Equal(t, 2, res.Code, "%v: %s", args, res.Stderr)
		}
		assert.Empty(t, e.BdCalls())
	})

	add("pause: work show has a paused line before the holder", func(t *testing.T, e *env) {
		e.Shim.ReplyFor("show", pausedTaskJSON, "", 0)
		e.Shim.ReplyWhen([]string{"show", "ut-g5"}, pauseGateJSON, "", 0)
		e.Shim.ReplyFor("children", "[]", "", 0)

		res := e.Run("work", "show", "ut-1.2")

		require.Equal(t, 0, res.Code, res.Stderr)
		assert.Contains(t, res.Stdout, "paused: waiting for the vendor (ut-g5)\nholder: ws.impl\n")
	})

	add("pause: work ls --state blocked asks bd for the blocked items", func(t *testing.T, e *env) {
		e.Shim.ReplyFor("blocked", pausedTaskJSON, "", 0)

		res := e.Run("work", "ls", "--state", "blocked")

		require.Equal(t, 0, res.Code, res.Stderr)
		assert.Contains(t, res.Stdout, "ut-1.2")
		calls := e.BdCalls()
		require.NotEmpty(t, calls)
		assert.Equal(t, e.BdCall(osActor(t), "blocked", "--json", "--readonly"), calls[0])
	})

	// Log: the gate close; resume of a task and a goal under enforce runs in daily_flows_test.go.
	addLog("pause: resume closes the open pause gate with the reason", func(t *testing.T, e *env) {
		e.Shim.ReplyFor("show", pausedTaskJSON, "", 0)
		e.Shim.ReplyWhen([]string{"show", "ut-g5"}, pauseGateJSON, "", 0)

		res := e.Run("work", "resume", "ut-1.2", "--reason", "the vendor answered")

		require.Equal(t, 0, res.Code, res.Stderr)
		assert.Empty(t, res.Stdout)
		calls := e.BdCalls()
		assert.Equal(t, e.BdCall(osActor(t), "close", "ut-g5", "--reason=the vendor answered"), calls[len(calls)-1])
	})

	// Log: the not-paused refusal.
	addLog("pause: resume of an item that is not paused exits 1 and closes nothing", func(t *testing.T, e *env) {
		e.Shim.ReplyFor("show", openTaskJSON, "", 0)

		res := e.Run("work", "resume", "ut-1.2")

		assert.Equal(t, 1, res.Code, res.Stderr)
		assert.Empty(t, res.Stdout)
		assert.Contains(t, res.Stderr, "is not paused")
		assert.Len(t, e.BdCalls(), 1)
	})
}
