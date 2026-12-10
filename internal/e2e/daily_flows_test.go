package e2e

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/model"
)

// holdOnce gives principal work:SCOPE:ACTION unless it already holds it.
func holdOnce(t *testing.T, e *env, principal, scope, action string) {
	t.Helper()
	g := model.Grant{Principal: principal, Resource: "work", Scope: scope, Action: action, Source: model.GrantEvent}
	require.NoError(t, e.Server.DB.Gorm().Where("principal = ? AND resource = 'work' AND scope = ? AND action = ?", principal, scope, action).FirstOrCreate(&g).Error)
}

// lastWrite is the last bd call that writes, as its actor and arguments after the command name.
func lastWrite(t *testing.T, e *env) []string {
	t.Helper()
	w := bdWrites(e)
	require.NotEmpty(t, w)
	c := w[len(w)-1]
	return append([]string{c[1]}, c[4:]...)
}

func init() {
	add("park wake-up: a task assigned to an agent under another workspace's goal is found by its watch on --assignee, at the first poll", func(t *testing.T, e *env) {
		handedOver(t, e)
		seedAgent(t, e, "ws2", "lead")
		e.Shim.ReplyFor("update", "", "", 0)
		for _, g := range [][2]string{{"ut-1", "ws.impl"}, {"ut-2", "ws2.lead"}} {
			e.Shim.ReplyWhen([]string{"show", g[0]}, `[{"id":"`+g[0]+`","title":"G","status":"open","issue_type":"epic","labels":["project:alpha"]}]`, "", 0)
			res := e.Run("work", "assign", g[0], g[1])
			require.Equal(t, 0, res.Code, res.Stderr)
		}
		e.Shim.ReplyWhen([]string{"show", "ut-2.1"}, `[{"id":"ut-2.1","title":"Elsewhere","status":"open","issue_type":"task","parent":"ut-2","labels":["project:alpha"]}]`, "", 0)
		res := e.Run("work", "assign", "ut-2.1", "ws.impl")
		require.Equal(t, 0, res.Code, res.Stderr)
		held := `[{"id":"ut-2.1","title":"Elsewhere","status":"in_progress","issue_type":"task","parent":"ut-2","assignee":"ws.impl","labels":["project:alpha"]}]`
		e.Shim.ReplyFor("list", held, "", 0)

		asAgent(e)
		res = e.Run("work", "ls")
		require.Equal(t, 0, res.Code, res.Stderr)
		assert.NotContains(t, res.Stdout, "ut-2.1", "a plain list is scoped to the workspace's goals")

		res = e.Run("work", "watch", "--assignee", "ws.impl", "--once")
		require.Equal(t, 0, res.Code, res.Stderr)
		assert.Contains(t, res.Stdout, "ut-2.1\ttask\tin_progress\tws.impl\t")
		calls := callsOf(e, "list")
		assert.Contains(t, calls[len(calls)-1], "--assignee", "the watch reads what the agent holds, not its goals")
	})

	// The callers hold only the grants the spec gives them under enforce: the assignee work:T:work,
	// the named approver approve, the lead of a goal its three rows, a creator what create writes.
	addEnforce("daily flows in enforce: the assignee takes, notes, edits notes, attaches, pauses, resumes and marks done; the named approver sends back and approves", func(t *testing.T, e *env) {
		e.Project("alpha")
		seedAgent(t, e, "ws", "impl")
		seedAgent(t, e, "ws", "rev")
		holdOnce(t, e, "ws.impl", "ut-1.1", "work")
		holdOnce(t, e, "ws.rev", "ut-1.1", "approve")
		doc := filepath.Join(e.tmp, "result.md")
		require.NoError(t, os.WriteFile(doc, []byte("# Result\n"), 0o600))
		held := approvalTask("ut-1.1", "ws.impl", "utena:approver:ws.rev")
		e.Shim.ReplyFor("show", held, "", 0)
		e.Shim.ReplyFor("children", "[]", "", 0)
		e.Shim.ReplyFor("gate", `{"id":"ut-g5"}`, "", 0)

		asAgentNamed(e, "impl")
		res := e.Run("work", "take", "ut-1.1")
		require.Equal(t, 0, res.Code, res.Stderr)
		assert.Contains(t, res.Stdout, "ut-1.1\t")

		res = e.Run("work", "note", "ut-1.1", "started")
		require.Equal(t, 0, res.Code, res.Stderr)
		assert.Equal(t, []string{"ws.impl", "note", "ut-1.1", "--", "started"}, lastWrite(t, e))

		e.Shim.ReplyFor("show", held[:len(held)-2]+`,"notes":"first\nsecond"}]`, "", 0)
		res = e.Run("work", "note", "ut-1.1", "--edit", "2", "fixed")
		require.Equal(t, 0, res.Code, res.Stderr)
		assert.Equal(t, []string{"ws.impl", "update", "ut-1.1", "--notes=first\nfixed"}, lastWrite(t, e))
		res = e.Run("work", "note", "ut-1.1", "--rm", "1")
		require.Equal(t, 0, res.Code, res.Stderr)
		assert.Equal(t, []string{"ws.impl", "update", "ut-1.1", "--notes=second"}, lastWrite(t, e))

		e.Shim.ReplyFor("show", held, "", 0)
		res = e.Run("artifact", "new", "ut-1.1", doc)
		require.Equal(t, 0, res.Code, res.Stderr)
		assert.Equal(t, 1, versionsOf(t, e, "ut-1.1", "result.md"))

		res = e.Run("work", "pause", "ut-1.1", "waiting for the vendor")
		require.Equal(t, 0, res.Code, res.Stderr)
		assert.Equal(t, "ut-g5\n", res.Stdout)
		e.Shim.ReplyFor("show", held[:len(held)-2]+`,"dependencies":[{"id":"ut-g5","dependency_type":"blocks","status":"open"}]}]`, "", 0)
		e.Shim.ReplyWhen([]string{"show", "ut-g5"}, pauseGateJSON, "", 0)
		res = e.Run("work", "resume", "ut-1.1", "--reason", "the vendor answered")
		require.Equal(t, 0, res.Code, res.Stderr)
		assert.Equal(t, []string{"ws.impl", "close", "ut-g5", "--reason=the vendor answered"}, lastWrite(t, e))

		e.Shim.ReplyFor("show", held, "", 0)
		res = e.Run("work", "done", "ut-1.1", "--reason", "END")
		require.Equal(t, 0, res.Code, res.Stderr)
		assert.Equal(t, []string{"ws.impl", "label", "add", "ut-1.1", "utena:done"}, lastWrite(t, e))

		asAgentNamed(e, "rev")
		e.Shim.ReplyFor("show", approvalTask("ut-1.1", "ws.impl", "utena:approver:ws.rev", "utena:done"), "", 0)
		res = e.Run("work", "send-back", "ut-1.1", "--reason", "add the tests")
		require.Equal(t, 0, res.Code, res.Stderr)
		assert.Equal(t, []string{"ws.rev", "label", "remove", "ut-1.1", "utena:done"}, lastWrite(t, e))
		res = e.Run("work", "approve", "ut-1.1", "--reason", "good")
		require.Equal(t, 0, res.Code, res.Stderr)
		assert.Equal(t, "close", lastWrite(t, e)[1], "approve closes the task")
		assert.Zero(t, countRefused(e))
	})

	addEnforce("daily flows in enforce: the lead creates a task with links, notes it, edits its links, pauses and resumes it and the goal, and assigns to an agent and a known person", func(t *testing.T, e *env) {
		who := osActor(t)
		if who == "owner" {
			t.Skip("the OS user name is not a person name the server accepts")
		}
		seedAgent(t, e, "ws", "impl")
		know(t, e, "ann", "")
		require.Equal(t, 0, e.Run("project", "new", "alpha").Code)
		e.Shim.ReplyFor("create", "ut-1\n", "", 0)
		res := e.Run("work", "new", "G", "-p", "alpha")
		require.Equal(t, 0, res.Code, res.Stderr)
		giveLead(t, e, who)
		for _, row := range [][2]string{{"ut-1", "work"}, {"ut-1.*", "create"}, {"ut-1.*", "work"}} {
			holdOnce(t, e, "ws.lead", row[0], row[1])
		}
		e.Shim.ReplyFor("gate", `{"id":"ut-g6"}`, "", 0)

		asAgentNamed(e, "lead")
		goal := leadGoalJSON("ws.lead", who)
		e.Shim.ReplyFor("show", goal, "", 0)
		for _, id := range []string{"ut-1.1", "ut-1.2"} {
			e.Shim.ReplyFor("create", id+"\n", "", 0)
			res = e.Run("work", "new", "T", "--parent", "ut-1", "--link", linkA)
			require.Equal(t, 0, res.Code, res.Stderr)
			assert.Equal(t, id+"\n", res.Stdout)
		}
		assert.Contains(t, lastWrite(t, e), `{"links":["https://a.example/1"]}`)

		task := `[{"id":"ut-1.1","title":"T","status":"open","issue_type":"task","parent":"ut-1","created_by":"ws.lead","labels":["project:alpha"],"metadata":{"links":["https://a.example/1"]}}]`
		e.Shim.ReplyFor("show", task, "", 0)
		res = e.Run("work", "note", "ut-1.1", "what to build")
		require.Equal(t, 0, res.Code, res.Stderr)
		res = e.Run("work", "edit", "ut-1.1", "--link", linkB)
		require.Equal(t, 0, res.Code, res.Stderr)
		assert.Equal(t, []string{"ws.lead", "update", "ut-1.1", "--metadata", `{"links":["https://a.example/1","https://a.example/2"]}`}, lastWrite(t, e))

		res = e.Run("work", "pause", "ut-1.1", "hold on")
		require.Equal(t, 0, res.Code, res.Stderr)
		e.Shim.ReplyFor("show", goal, "", 0)
		res = e.Run("work", "pause", "ut-1", "freeze for the release")
		require.Equal(t, 0, res.Code, res.Stderr)
		assert.Equal(t, "ut-g6\n", res.Stdout)
		paused := goal[:len(goal)-2] + `,"dependencies":[{"id":"ut-g5","dependency_type":"blocks","status":"open"}]}]`
		e.Shim.ReplyFor("show", paused, "", 0)
		e.Shim.ReplyWhen([]string{"show", "ut-g5"}, pauseGateJSON, "", 0)
		res = e.Run("work", "resume", "ut-1", "--reason", "released")
		require.Equal(t, 0, res.Code, res.Stderr)
		assert.Equal(t, []string{"ws.lead", "close", "ut-g5", "--reason=released"}, lastWrite(t, e))

		e.Shim.ReplyFor("show", task, "", 0)
		res = e.Run("work", "assign", "ut-1.1", "ws.impl")
		require.Equal(t, 0, res.Code, res.Stderr)
		e.Shim.ReplyFor("show", `[{"id":"ut-1.2","title":"T","status":"open","issue_type":"task","parent":"ut-1","created_by":"ws.lead","labels":["project:alpha"]}]`, "", 0)
		res = e.Run("work", "assign", "ut-1.2", "person:ann")
		require.Equal(t, 0, res.Code, res.Stderr)
		assert.Equal(t, [][]string{{"ws.impl", "ut-1.1", "--claim"}, {"person:ann", "ut-1.2", "--claim"}}, callsOf(e, "update")[len(callsOf(e, "update"))-2:])
		assert.Zero(t, countRefused(e))
	})
}
