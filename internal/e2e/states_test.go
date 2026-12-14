package e2e

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func stateItem(id, typ, status, parent, assignee, after string) string {
	deps := ""
	if after != "" {
		deps = `,"dependencies":[{"depends_on_id":"` + after + `","type":"blocks","status":"open"}]`
	}
	p := ""
	if parent != "" {
		p = `,"parent":"` + parent + `"`
	}
	return `{"id":"` + id + `","title":"T ` + id + `","issue_type":"` + typ + `","status":"` + status + `","assignee":"` + assignee + `","labels":["project:alpha"]` + p + deps + "}"
}

// stateOf reads the STATE column of the row with this id from a work ls table.
func stateOf(t *testing.T, table, id string) string {
	t.Helper()
	for _, line := range strings.Split(table, "\n") {
		f := strings.Fields(line)
		if len(f) > 1 && f[len(f)-1] == id {
			return f[0]
		}
	}
	t.Fatalf("no row for %s in:\n%s", id, table)
	return ""
}

func init() {
	add("states: work ls gives every item, goals too, a real state", func(t *testing.T, e *env) {
		e.Project("alpha")
		e.Shim.ReplyFor("list", "["+strings.Join([]string{
			stateItem("ut-1", "epic", "open", "", "", ""),
			stateItem("ut-2", "epic", "open", "", "", ""),
			stateItem("ut-2.1", "task", "open", "ut-2", "", ""),
			stateItem("ut-3", "epic", "open", "", "", ""),
			stateItem("ut-3.1", "task", "in_progress", "ut-3", "ws.impl", ""),
			stateItem("ut-4", "epic", "open", "", "", "ut-1"),
			stateItem("ut-4.1", "task", "open", "ut-4", "", ""),
			stateItem("ut-5", "epic", "open", "", "", ""),
			stateItem("ut-5.1", "task", "open", "ut-5", "", "ut-1"),
		}, ",")+"]", "", 0)

		res := e.Run("work", "ls")

		require.Equal(t, 0, res.Code, res.Stderr)
		assert.Equal(t, "STATE", strings.Fields(res.Stdout)[0])
		want := map[string]string{
			"ut-1": "empty", "ut-2": "ready", "ut-2.1": "ready", "ut-3": "active", "ut-3.1": "active",
			"ut-4": "waiting", "ut-4.1": "waiting", "ut-5": "waiting", "ut-5.1": "waiting",
		}
		for id, state := range want {
			assert.Equal(t, state, stateOf(t, res.Stdout, id), id)
		}
		assert.NotRegexp(t, `(?m)^goal\b`, res.Stdout, "goal is a type, never a state")
		assert.Equal(t, [][]string{
			e.BdCall(osActor(t), "list", "--json", "--limit", "2000", "--include-gates", "--status", "open,in_progress,blocked,deferred,pinned,hooked", "--readonly"),
			e.BdCall(osActor(t), "children", "ut-1", "--json", "--readonly"),
		}, e.BdCalls(), "only a goal with no open task in the list is asked for its tasks")
	})

	add("states: an open goal whose tasks are all closed says so in work ls and work show, and a new task takes it away", func(t *testing.T, e *env) {
		e.Project("alpha")
		e.Shim.ReplyFor("list", "["+stateItem("ut-1", "epic", "open", "", "", "")+"]", "", 0)
		e.Shim.ReplyFor("show", "["+stateItem("ut-1", "epic", "open", "", "", "")+"]", "", 0)
		e.Shim.ReplyFor("children", "["+stateItem("ut-1.1", "task", "closed", "ut-1", "", "")+"]", "", 0)

		ls := e.Run("work", "ls")
		show := e.Run("work", "show", "ut-1")

		require.Equal(t, 0, ls.Code, ls.Stderr)
		require.Equal(t, 0, show.Code, show.Stderr)
		assert.Contains(t, ls.Stdout, "[all tasks closed]")
		assert.Contains(t, show.Stdout, "all tasks closed")

		e.Shim.ReplyFor("children", "["+stateItem("ut-1.1", "task", "closed", "ut-1", "", "")+","+stateItem("ut-1.2", "task", "open", "ut-1", "", "")+"]", "", 0)
		show = e.Run("work", "show", "ut-1")
		require.Equal(t, 0, show.Code, show.Stderr)
		assert.NotContains(t, show.Stdout, "all tasks closed")
	})

	add("states: a task under a waiting goal and a paused item are waiting", func(t *testing.T, e *env) {
		e.Project("alpha")
		e.Shim.ReplyFor("list", "["+strings.Join([]string{
			stateItem("ut-1", "epic", "open", "", "", ""),
			stateItem("ut-1.1", "task", "open", "ut-1", "", ""),
			stateItem("ut-2", "epic", "open", "", "", "ut-1"),
			stateItem("ut-2.1", "task", "open", "ut-2", "", ""),
			stateItem("ut-3", "epic", "open", "", "", ""),
			stateItem("ut-3.1", "task", "open", "ut-3", "", "ut-g9"),
			stateItem("ut-3.2", "task", "open", "ut-3", "", ""),
			`{"id":"ut-g9","title":"waiting for the vendor","status":"open","issue_type":"gate","await_type":"pause"}`,
		}, ",")+"]", "", 0)

		res := e.Run("work", "ls")

		require.Equal(t, 0, res.Code, res.Stderr)
		want := map[string]string{
			"ut-1": "ready", "ut-1.1": "ready",
			"ut-2": "waiting", "ut-2.1": "waiting",
			"ut-3": "ready", "ut-3.1": "waiting", "ut-3.2": "ready",
		}
		for id, state := range want {
			assert.Equal(t, state, stateOf(t, res.Stdout, id), id)
		}
		assert.Contains(t, res.Stdout, "waiting for the vendor", "the pause is named in WAITS ON")
	})

	add("states: work show prints state for a goal and a task, and --json has none", func(t *testing.T, e *env) {
		e.Shim.ReplyWhen([]string{"show", "ut-2"}, "["+stateItem("ut-2", "epic", "open", "", "", "")+"]", "", 0)
		e.Shim.ReplyWhen([]string{"show", "ut-2.1"}, "["+stateItem("ut-2.1", "task", "in_progress", "ut-2", "ws.impl", "")+"]", "", 0)
		e.Shim.ReplyWhen([]string{"children", "ut-2"}, "["+stateItem("ut-2.1", "task", "closed", "ut-2", "", "")+"]", "", 0)
		e.Shim.ReplyWhen([]string{"children", "ut-2.1"}, "[]", "", 0)

		goal := e.Run("work", "show", "ut-2")
		task := e.Run("work", "show", "ut-2.1")
		asJSON := e.Run("work", "show", "ut-2", "--json")

		require.Equal(t, 0, goal.Code, goal.Stderr)
		assert.Contains(t, goal.Stdout, "status: open\nstate: empty\n", "its only task is closed")
		require.Equal(t, 0, task.Code, task.Stderr)
		assert.Contains(t, task.Stdout, "status: in_progress\nstate: active\n")
		require.Equal(t, 0, asJSON.Code, asJSON.Stderr)
		assert.NotContains(t, asJSON.Stdout, `"state"`)
	})

	add("states: a bad --state is a usage error and bd is not called", func(t *testing.T, e *env) {
		res := e.Run("work", "ls", "--state", "goal")

		assert.Equal(t, 2, res.Code, res.Stderr)
		assert.Empty(t, res.Stdout)
		assert.Empty(t, e.Shim.Calls())
	})
}
