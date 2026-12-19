package e2e

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/model"
)

// seedAgent makes the workspace ws (when it is not there) and the agent name in it on the server, so
// that an agent caller and an assignment to ws.name are known to it.
func seedAgent(t *testing.T, e *env, ws, name string) {
	t.Helper()
	db := e.Server.DB.Gorm()
	var host model.Host
	require.NoError(t, db.Where("name = ?", hostName).First(&host).Error)
	var w model.Workspace
	require.NoError(t, db.Where(model.Workspace{Name: ws, HostID: host.ID}).FirstOrCreate(&w).Error)
	require.NoError(t, db.Create(&model.Agent{WorkspaceID: w.ID, Name: name, Kind: "claude"}).Error)
}

// approvalTask is a task in progress, held by assignee, with the labels given.
func approvalTask(id, assignee string, labels ...string) string {
	all := append([]string{"project:alpha"}, labels...)
	return fmt.Sprintf(`[{"id":%q,"title":"T %s","status":"in_progress","issue_type":"task","assignee":%q,"parent":"ut-1","created_by":"owner","labels":[%s]}]`,
		id, id, assignee, quoteAll(all))
}

// joinItems makes one list of the lists of one item each.
func joinItems(lists ...string) string {
	items := make([]string, len(lists))
	for i, l := range lists {
		items[i] = strings.TrimSuffix(strings.TrimPrefix(l, "["), "]")
	}
	return "[" + strings.Join(items, ",") + "]"
}

func quoteAll(in []string) string {
	q := make([]string, len(in))
	for i, s := range in {
		q[i] = fmt.Sprintf("%q", s)
	}
	return strings.Join(q, ",")
}

func asImpl(t *testing.T, e *env) {
	t.Helper()
	seedAgent(t, e, "ws", "impl")
	e.Env("UTENA_WORKSPACE", "ws")
	e.Env("UTENA_AGENT", "impl")
}

func init() {
	// Log: the approver labels at create; create under enforce runs in daily_flows_test.go.
	addLog("approval: a task made with no approver names its creator, and none and a person are labels too", func(t *testing.T, e *env) {
		who := osActor(t)
		e.Shim.ReplyFor("show", `[{"id":"ut-1","title":"G","status":"open","issue_type":"epic","labels":["project:alpha"]}]`, "", 0)
		e.Shim.ReplyFor("create", "ut-1.1\n", "", 0)

		for _, tc := range []struct {
			args  []string
			label string
		}{
			{nil, "utena:approver:" + who},
			{[]string{"--approver", "none"}, "utena:approver:none"},
			{[]string{"--approver", "person:ann"}, "utena:approver:person:ann"},
		} {
			res := e.Run(append([]string{"work", "new", "T", "--parent", "ut-1"}, tc.args...)...)

			require.Equal(t, 0, res.Code, res.Stderr)
			assert.Equal(t, "ut-1.1\n", res.Stdout)
			calls := e.BdCalls()
			assert.Equal(t, e.BdCall(who, "create", "--title=T", "-t", "task", "--parent", "ut-1", "-l", "project:alpha,"+tc.label, "--silent"), calls[len(calls)-1])
		}
	})

	add("approval: a bad approver exits 2, an unknown agent exits 3, and neither makes a bd call", func(t *testing.T, e *env) {
		e.Project("alpha")

		res := e.Run("work", "new", "G", "-p", "alpha", "--approver", "bob")

		assert.Equal(t, 2, res.Code, res.Stderr)
		assert.Contains(t, res.Stderr, "--approver")

		res = e.Run("work", "new", "G", "-p", "alpha", "--approver", "ws.ghost")

		assert.Equal(t, 3, res.Code, res.Stderr)
		assert.Contains(t, res.Stderr, "agent ghost is not in workspace ws")
		assert.Empty(t, e.BdCalls())
	})

	// Log: done marks and does not close; done under enforce runs in daily_flows_test.go.
	addLog("approval: the assignee marks a task done and it waits for the approver, not closed", func(t *testing.T, e *env) {
		who := osActor(t)
		asImpl(t, e)
		e.Shim.ReplyFor("show", approvalTask("ut-1.1", "ws.impl", "utena:approver:"+who), "", 0)
		e.Shim.ReplyFor("children", "[]", "", 0)

		res := e.Run("work", "done", "ut-1.1", "--reason", "shipped")

		require.Equal(t, 0, res.Code, res.Stderr)
		assert.Empty(t, res.Stdout)
		for _, c := range e.BdCalls() {
			assert.NotEqual(t, "close", c[4], "a marked task is not closed")
		}
		var writes [][]string
		for _, c := range e.BdCalls() {
			if c[4] == "label" || c[4] == "note" || c[4] == "close" {
				writes = append(writes, c)
			}
		}
		assert.Equal(t, [][]string{
			e.BdCall("ws.impl", "note", "ut-1.1", "--", "Done by ws.impl: shipped"),
			e.BdCall("ws.impl", "label", "add", "ut-1.1", "utena:done"),
		}, writes)
	})

	add("approval: the approver finds it in the to-approve list as awaiting approval, not as closed", func(t *testing.T, e *env) {
		who := osActor(t)
		e.Shim.ReplyFor("list", approvalTask("ut-1.1", "ws.impl", "utena:approver:"+who, "utena:done"), "", 0)

		res := e.Run("work", "ls", "--approver", "me", "--state", "done")

		require.Equal(t, 0, res.Code, res.Stderr)
		assert.Contains(t, res.Stdout, "ut-1.1")
		assert.NotContains(t, res.Stdout, "closed")
		assert.Contains(t, res.Stdout, "in_progress", "the status is not closed")
		calls := e.BdCalls()
		require.Len(t, calls, 1)
		assert.Equal(t, e.BdCall(who, "list", "--json", "--limit", "100", "-l", "utena:approver:"+who, "-l", "utena:done", "--readonly"), calls[0])

		// The tree of the whole list names its state: approval, ahead of active.
		res = e.Run("work", "ls", "--state", "all")

		require.Equal(t, 0, res.Code, res.Stderr)
		assert.Equal(t, "approval", stateOf(t, res.Stdout, "ut-1.1"))
	})

	add("approval: work show says who the approver is and that it awaits approval", func(t *testing.T, e *env) {
		who := osActor(t)
		e.Shim.ReplyFor("show", approvalTask("ut-1.1", "ws.impl", "utena:approver:"+who, "utena:done"), "", 0)
		e.Shim.ReplyFor("children", "[]", "", 0)

		res := e.Run("work", "show", "ut-1.1")

		require.Equal(t, 0, res.Code, res.Stderr)
		assert.Contains(t, res.Stdout, "approver: "+who+"\nawaiting approval by "+who+"\nholder: ws.impl\n")
		assert.Contains(t, res.Stdout, "status: in_progress\n")
	})

	// Log: the close reason; approve under enforce runs in daily_flows_test.go.
	addLog("approval: approve closes the task with the reason", func(t *testing.T, e *env) {
		who := osActor(t)
		e.Shim.ReplyFor("show", approvalTask("ut-1.1", "ws.impl", "utena:approver:"+who, "utena:done"), "", 0)

		res := e.Run("work", "approve", "ut-1.1", "--reason", "good")

		require.Equal(t, 0, res.Code, res.Stderr)
		calls := e.BdCalls()
		assert.Equal(t, e.BdCall(who, "close", "ut-1.1", "--force", "--reason=approved by "+who+": good"), calls[len(calls)-1])
	})

	// Log: a long reason kept whole; send-back under enforce runs in daily_flows_test.go.
	addLog("approval: send-back keeps a long reason whole and reopens the task for its assignee", func(t *testing.T, e *env) {
		who := osActor(t)
		e.Shim.ReplyFor("show", approvalTask("ut-1.1", "ws.impl", "utena:approver:"+who, "utena:done"), "", 0)
		reason := strings.Repeat("the tests for the retry path are missing; ", 12) + "end"

		res := e.Run("work", "send-back", "ut-1.1", "--reason", reason)

		require.Equal(t, 0, res.Code, res.Stderr)
		var writes [][]string
		for _, c := range e.BdCalls() {
			if c[4] != "show" {
				writes = append(writes, c)
			}
		}
		assert.Equal(t, [][]string{
			e.BdCall(who, "note", "ut-1.1", "--", "Sent back by "+who+": "+reason),
			e.BdCall(who, "label", "remove", "ut-1.1", "utena:done"),
		}, writes)
		assert.Greater(t, len(reason), 400)
	})

	// Log: the approver label rule, which enforce replaces by the grant (checks_test.go).
	addLog("approval: the assignee cannot approve its own task (exit 1) and nothing is written", func(t *testing.T, e *env) {
		who := osActor(t)
		asImpl(t, e)
		e.Shim.ReplyFor("show", approvalTask("ut-1.1", "ws.impl", "utena:approver:"+who, "utena:done"), "", 0)

		res := e.Run("work", "approve", "ut-1.1")

		assert.Equal(t, 1, res.Code, res.Stderr)
		assert.Empty(t, res.Stdout)
		assert.Contains(t, res.Stderr, "awaits approval by "+who+", not ws.impl")
		for _, c := range e.BdCalls() {
			assert.Equal(t, "show", c[4], "only reads")
		}
	})

	// Log: approver none closes at once.
	addLog("approval: with no approver done closes the task at once", func(t *testing.T, e *env) {
		asImpl(t, e)
		e.Shim.ReplyFor("show", approvalTask("ut-1.1", "ws.impl", "utena:approver:none"), "", 0)
		e.Shim.ReplyFor("children", "[]", "", 0)

		res := e.Run("work", "done", "ut-1.1", "--reason", "shipped")

		require.Equal(t, 0, res.Code, res.Stderr)
		calls := e.BdCalls()
		assert.Equal(t, e.BdCall("ws.impl", "close", "ut-1.1", "--reason=done by ws.impl: shipped"), calls[len(calls)-1])
	})

	// Log: the not-holder and not-marked refusals.
	addLog("approval: done by someone who does not hold the task, and approve of an unmarked task, exit 1", func(t *testing.T, e *env) {
		who := osActor(t)
		e.Shim.ReplyFor("children", "[]", "", 0)
		e.Shim.ReplyFor("show", approvalTask("ut-1.1", "ws.impl", "utena:approver:"+who), "", 0)

		res := e.Run("work", "done", "ut-1.1")

		assert.Equal(t, 1, res.Code, res.Stderr)
		assert.Contains(t, res.Stderr, "held by ws.impl, not "+who)

		res = e.Run("work", "approve", "ut-1.1")

		assert.Equal(t, 1, res.Code, res.Stderr)
		assert.Contains(t, res.Stderr, "nothing awaits approval")
		for _, c := range e.BdCalls() {
			assert.NotContains(t, []string{"close", "label", "note"}, c[4])
		}
	})

	add("approval: my to-do list is what is assigned to me and leaves out what awaits approval", func(t *testing.T, e *env) {
		who := osActor(t)
		e.Shim.ReplyFor("list", joinItems(approvalTask("ut-1.2", who, "utena:approver:"+who), approvalTask("ut-1.1", who, "utena:approver:"+who, "utena:done")), "", 0)

		res := e.Run("work", "ls", "--assignee", "me")

		require.Equal(t, 0, res.Code, res.Stderr)
		assert.Contains(t, res.Stdout, "ut-1.2")
		assert.NotContains(t, res.Stdout, "ut-1.1")
		assert.Equal(t, [][]string{e.BdCall(who, "list", "--json", "--limit", "100", "--assignee", who, "--readonly")}, e.BdCalls())
	})

	// Log: the one claim as the agent; assign under enforce runs in daily_flows_test.go.
	addLog("approval: work assign gives a task to WS.NAME with one claim as that agent", func(t *testing.T, e *env) {
		seedAgent(t, e, "ws", "impl")
		e.Shim.ReplyFor("show", `[{"id":"ut-1.2","title":"T","status":"open","issue_type":"task","parent":"ut-1","labels":["project:alpha"]}]`, "", 0)
		e.Shim.ReplyFor("update", "", "", 0)

		res := e.Run("work", "assign", "ut-1.2", "ws.impl")

		require.Equal(t, 0, res.Code, res.Stderr)
		assert.Empty(t, res.Stdout)
		calls := e.BdCalls()
		assert.Equal(t, e.BdCall("ws.impl", "update", "ut-1.2", "--claim"), calls[len(calls)-1])
	})

	add("approval: work assign of a goal to WS.NAME sets the goal's bd assignee, and a bad principal exits 2", func(t *testing.T, e *env) {
		e.Project("alpha")
		seedAgent(t, e, "ws", "impl")
		e.Shim.ReplyFor("show", `[{"id":"ut-1","title":"G","status":"open","issue_type":"epic","labels":["project:alpha"]}]`, "", 0)
		e.Shim.ReplyFor("update", "", "", 0)

		res := e.Run("work", "assign", "ut-1", "ws.impl")

		require.Equal(t, 0, res.Code, res.Stderr)
		calls := e.BdCalls()
		assert.Equal(t, e.BdCall("owner", "update", "ut-1", "--assignee", "ws.impl"), calls[len(calls)-1])
		n := len(calls)

		res = e.Run("work", "assign", "ut-1", "bob")

		assert.Equal(t, 2, res.Code, res.Stderr)
		assert.Len(t, e.BdCalls(), n, "no bd call for a bad principal")
	})
}
