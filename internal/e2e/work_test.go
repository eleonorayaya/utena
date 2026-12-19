package e2e

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func init() {
	add("work new then show", func(t *testing.T, e *env) {
		e.Project("alpha")
		e.Shim.ReplyFor("create", "ut-1\n", "", 0)

		res := e.Run("work", "new", "Ship it", "-p", "alpha")

		require.Equal(t, 0, res.Code, res.Stderr)
		assert.Equal(t, "ut-1\n", res.Stdout)
		assert.Equal(t, [][]string{e.BdCall(osActor(t), "create", "--title=Ship it", "-t", "epic", "-l", "project:alpha,utena:approver:"+osActor(t), "--silent", "--id=ut-1")}, e.BdCalls())

		e.Shim.ReplyFor("show", `[{"id":"ut-1","title":"Ship it","issue_type":"epic","status":"open","labels":["project:alpha"]}]`, "", 0)
		e.Shim.ReplyFor("children", "[]", "", 0)

		res = e.Run("work", "show", "ut-1")

		require.Equal(t, 0, res.Code, res.Stderr)
		assert.Contains(t, res.Stdout, "ut-1\tShip it\n")
		assert.Contains(t, res.Stdout, "type: goal\n")
		assert.Contains(t, res.Stdout, "project: alpha\n")
		assert.Contains(t, res.Stdout, "status: open\n")

		res = e.Run("work", "show", "ut-1", "--json")

		require.Equal(t, 0, res.Code, res.Stderr)
		assert.Contains(t, res.Stdout, `"id":"ut-1"`)
	})

	// Log: the note numbering; --edit and --rm under enforce run in daily_flows_test.go.
	addLog("work note edits and removes a note by its number in work show", func(t *testing.T, e *env) {
		e.Shim.ReplyFor("show", `[{"id":"ut-1.1","title":"T","issue_type":"task","status":"open","notes":"first\nsecond\nthird"}]`, "", 0)

		res := e.Run("work", "show", "ut-1.1")

		require.Equal(t, 0, res.Code, res.Stderr)
		assert.Contains(t, res.Stdout, "notes:\n  1. first\n  2. second\n  3. third\n")

		res = e.Run("work", "note", "ut-1.1", "--edit", "2", "fixed")
		require.Equal(t, 0, res.Code, res.Stderr)
		res = e.Run("work", "note", "ut-1.1", "--rm", "1")
		require.Equal(t, 0, res.Code, res.Stderr)
		res = e.Run("work", "note", "ut-1.1", "--rm", "4")
		assert.Equal(t, 2, res.Code, res.Stderr)
		assert.Contains(t, res.Stderr, "has 3 notes")

		var updates [][]string
		for _, c := range e.BdCalls() {
			if c[4] == "update" {
				updates = append(updates, c[4:])
			}
		}
		assert.Equal(t, [][]string{{"update", "ut-1.1", "--notes=first\nfixed\nthird"}, {"update", "ut-1.1", "--notes=second\nthird"}}, updates)
	})

	add("work show of an unknown id exits 3", func(t *testing.T, e *env) {
		e.Shim.ReplyFor("show", "", "Error: no issue found matching \"ut-9\"", 1)

		res := e.Run("work", "show", "ut-9")

		assert.Equal(t, 3, res.Code, res.Stderr)
		assert.Empty(t, res.Stdout)
	})
}
