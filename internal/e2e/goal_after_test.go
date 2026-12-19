package e2e

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	goalOne = `[{"id":"ut-1","title":"First","issue_type":"epic","status":"open","labels":["project:alpha"]}]`
	// goalTwo waits for ut-1, still open.
	goalTwo = `[{"id":"ut-2","title":"Second","issue_type":"epic","status":"open","labels":["project:alpha"],"dependencies":[{"depends_on_id":"ut-1","type":"blocks","status":"open"}]}]`
	taskOne = `[{"id":"ut-2.1","title":"Child","issue_type":"task","status":"open","parent":"ut-2","labels":["project:alpha"]}]`
)

func init() {
	add("goal after: new and edit give a goal an after-list", func(t *testing.T, e *env) {
		e.Project("alpha")
		e.Shim.ReplyFor("create", "ut-2\n", "", 0)

		res := e.Run("work", "new", "Second", "-p", "alpha", "--after", "ut-1")

		require.Equal(t, 0, res.Code, res.Stderr)
		assert.Equal(t, "ut-2\n", res.Stdout)

		e.Shim.ReplyFor("show", goalTwo, "", 0)
		for _, args := range [][]string{{"--after", "ut-3"}, {"--no-after", "ut-1"}} {
			res = e.Run(append([]string{"work", "edit", "ut-2"}, args...)...)
			require.Equal(t, 0, res.Code, res.Stderr)
		}

		assert.Equal(t, [][]string{
			e.BdCall(osActor(t), "create", "--title=Second", "-t", "epic", "--deps", "ut-1", "-l", "project:alpha,utena:approver:"+osActor(t), "--silent", "--id=ut-1"),
			e.BdCall(osActor(t), "show", "ut-2", "--json", "--readonly"),
			e.BdCall(osActor(t), "dep", "add", "ut-2", "ut-3"),
			e.BdCall(osActor(t), "dep", "rm", "ut-2", "ut-1"),
		}, e.BdCalls())
	})

	// Log: the wait-for-itself refusals.
	addLog("goal after: a goal cannot wait for itself or its own tasks (exit 1) or a gate given an after (exit 2)", func(t *testing.T, e *env) {
		e.Shim.ReplyFor("show", goalTwo, "", 0)
		for _, own := range []string{"ut-2", "ut-2.1", "ut-2.1.4"} {
			res := e.Run("work", "edit", "ut-2", "--after", own)

			assert.Equal(t, 1, res.Code, own)
			assert.Contains(t, res.Stderr, own)
		}
		assert.Equal(t, [][]string{e.BdCall(osActor(t), "show", "ut-2", "--json", "--readonly"), e.BdCall(osActor(t), "show", "ut-2", "--json", "--readonly"), e.BdCall(osActor(t), "show", "ut-2", "--json", "--readonly")}, e.BdCalls(), "nothing but reads reached bd")

		e.Shim.ReplyFor("show", `[{"id":"ut-9","title":"Gate","issue_type":"gate","status":"open"}]`, "", 0)
		res := e.Run("work", "edit", "ut-9", "--after", "ut-1")

		assert.Equal(t, 2, res.Code, res.Stderr)
		assert.Contains(t, res.Stderr, "after goes with a task or a goal")
		for _, c := range e.BdCalls() {
			assert.NotContains(t, c, "dep")
		}
	})

	// Log: a bare take's order rule (enforce refuses a bare take by rule).
	addLog("goal after: a task of a waiting goal is not taken until the awaited goal closes", func(t *testing.T, e *env) {
		e.Shim.ReplyWhen([]string{"show", "ut-2.1"}, taskOne, "", 0)
		e.Shim.ReplyWhen([]string{"show", "ut-2"}, goalTwo, "", 0)
		e.Shim.ReplyFor("update", "", "", 0)

		res := e.Run("work", "take", "ut-2.1")

		assert.Equal(t, 1, res.Code, res.Stderr)
		assert.Contains(t, res.Stderr, "its goal ut-2 waits for ut-1 (open)")
		for _, c := range e.BdCalls() {
			assert.NotContains(t, c, "update", "no claim reached bd")
		}

		closed := strings.Replace(goalTwo, `"status":"open"}]`, `"status":"closed"}]`, 1)
		e.Shim.ReplyWhen([]string{"show", "ut-2"}, closed, "", 0)

		res = e.Run("work", "take", "ut-2.1")

		assert.Equal(t, 0, res.Code, res.Stderr)
		calls := e.BdCalls()
		assert.Equal(t, e.BdCall(osActor(t), "update", "ut-2.1", "--claim"), calls[len(calls)-1])
	})

	add("goal after: work ls --state blocked lists the waiting goal and work show names what it waits for", func(t *testing.T, e *env) {
		e.Project("alpha")
		e.Shim.ReplyFor("blocked", `[`+strings.Trim(goalTwo, "[]")+`,`+strings.Trim(taskOne, "[]")+`]`, "", 0)

		res := e.Run("work", "ls", "--state", "blocked")

		require.Equal(t, 0, res.Code, res.Stderr)
		assert.Regexp(t, `ut-2\s+goal\s+open`, res.Stdout)
		assert.Regexp(t, `ut-2.1\s+task\s+open`, res.Stdout)

		e.Shim.ReplyWhen([]string{"show", "ut-2"}, goalTwo, "", 0)
		e.Shim.ReplyWhen([]string{"show", "ut-1"}, goalOne, "", 0)
		e.Shim.ReplyFor("children", "[]", "", 0)

		res = e.Run("work", "show", "ut-2")

		require.Equal(t, 0, res.Code, res.Stderr)
		assert.Contains(t, res.Stdout, "after: ut-1 (First)")
	})
}
