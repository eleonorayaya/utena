package e2e

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	linkA = "https://a.example/1"
	linkB = "https://a.example/2"
	linkC = "https://a.example/3"
)

const linkedTaskJSON = `[{"id":"ut-1.2","title":"The task","status":"open","issue_type":"task","labels":["project:alpha"],"metadata":{"links":["https://a.example/1","https://a.example/2"]}}]`

func init() {
	add("links: work new puts the links in the create metadata of a goal", func(t *testing.T, e *env) {
		e.Project("alpha")
		e.Shim.ReplyFor("create", "ut-1\n", "", 0)

		res := e.Run("work", "new", "-p", "alpha", "Ship it", "--link", linkA, "--link", linkB)

		require.Equal(t, 0, res.Code, res.Stderr)
		assert.Equal(t, "ut-1\n", res.Stdout)
		assert.Equal(t, [][]string{e.BdCall(osActor(t), "create", "--title=Ship it", "-t", "epic", "-l", "project:alpha,utena:approver:"+osActor(t), "--silent", "--metadata", `{"links":["https://a.example/1","https://a.example/2"]}`, "--id=ut-1")}, e.BdCalls())
	})

	// Log: the create metadata shape; work new --link under enforce runs in daily_flows_test.go.
	addLog("links: work new of a task puts the links in the create metadata", func(t *testing.T, e *env) {
		e.Shim.ReplyFor("show", `[{"id":"ut-1","title":"G","status":"open","issue_type":"epic","labels":["project:alpha"]}]`, "", 0)
		e.Shim.ReplyFor("create", "ut-1.1\n", "", 0)

		res := e.Run("work", "new", "T", "--parent", "ut-1", "--link", linkA)

		require.Equal(t, 0, res.Code, res.Stderr)
		calls := e.BdCalls()
		require.Len(t, calls, 2)
		assert.Equal(t, e.BdCall(osActor(t), "create", "--title=T", "-t", "task", "--parent", "ut-1", "-l", "project:alpha,utena:approver:"+osActor(t), "--silent", "--metadata", `{"links":["https://a.example/1"]}`), calls[1])
	})

	// Log: the one-update rule; work edit --link under enforce runs in daily_flows_test.go.
	addLog("links: work edit removes then adds and writes the whole array in one update", func(t *testing.T, e *env) {
		e.Shim.ReplyFor("show", linkedTaskJSON, "", 0)

		res := e.Run("work", "edit", "ut-1.2", "--no-link", linkA, "--link", linkC)

		require.Equal(t, 0, res.Code, res.Stderr)
		assert.Empty(t, res.Stdout)
		assert.Equal(t, [][]string{
			e.BdCall(osActor(t), "show", "ut-1.2", "--json", "--readonly"),
			e.BdCall(osActor(t), "update", "ut-1.2", "--metadata", `{"links":["https://a.example/2","https://a.example/3"]}`),
		}, e.BdCalls())
	})

	// Log: the duplicate and absent link rule.
	addLog("links: a duplicate link is ignored and removing an absent one is not an error", func(t *testing.T, e *env) {
		e.Shim.ReplyFor("show", linkedTaskJSON, "", 0)

		res := e.Run("work", "edit", "ut-1.2", "--link", linkA, "--no-link", "https://a.example/absent")

		require.Equal(t, 0, res.Code, res.Stderr)
		calls := e.BdCalls()
		require.Len(t, calls, 2)
		assert.Equal(t, e.BdCall(osActor(t), "update", "ut-1.2", "--metadata", `{"links":["https://a.example/1","https://a.example/2"]}`), calls[1])
	})

	add("links: work show prints the links block after the tags and --json has them in item", func(t *testing.T, e *env) {
		e.Shim.ReplyFor("show", linkedTaskJSON, "", 0)
		e.Shim.ReplyFor("children", "[]", "", 0)

		res := e.Run("work", "show", "ut-1.2")

		require.Equal(t, 0, res.Code, res.Stderr)
		assert.Contains(t, res.Stdout, "links:\n  https://a.example/1\n  https://a.example/2\n")

		res = e.Run("work", "show", "ut-1.2", "--json")

		require.Equal(t, 0, res.Code, res.Stderr)
		assert.Contains(t, res.Stdout, `"links":["https://a.example/1","https://a.example/2"]`)
	})

	add("links: an item with no links has no links block", func(t *testing.T, e *env) {
		e.Shim.ReplyFor("show", `[{"id":"ut-1.2","title":"T","status":"open","issue_type":"task","labels":["project:alpha"]}]`, "", 0)
		e.Shim.ReplyFor("children", "[]", "", 0)

		res := e.Run("work", "show", "ut-1.2")

		require.Equal(t, 0, res.Code, res.Stderr)
		assert.NotContains(t, res.Stdout, "links:")
	})

	add("links: a bad link exits 2 and no bd call is made", func(t *testing.T, e *env) {
		res := e.Run("work", "edit", "ut-1.2", "--link", "ftp://a.example")

		assert.Equal(t, 2, res.Code, res.Stderr)
		assert.Empty(t, res.Stdout)
		assert.Empty(t, e.BdCalls())

		res = e.Run("work", "edit", "ut-1.2")

		assert.Equal(t, 2, res.Code, res.Stderr)
		assert.Empty(t, e.BdCalls())
	})

	add("links: more than twenty on one command line exits 2", func(t *testing.T, e *env) {
		args := []string{"work", "edit", "ut-1.2"}
		for i := range 21 {
			args = append(args, "--link", fmt.Sprintf("https://a.example/%d", i))
		}

		res := e.Run(args...)

		assert.Equal(t, 2, res.Code, res.Stderr)
		assert.Contains(t, res.Stderr, "at most 20")
		assert.Empty(t, e.BdCalls())
	})

	add("links: work edit of an unknown item exits 3 and writes nothing", func(t *testing.T, e *env) {
		e.Shim.ReplyFor("show", "", "Error: no issue found matching \"ut-9\"", 1)

		res := e.Run("work", "edit", "ut-9", "--link", linkA)

		assert.Equal(t, 3, res.Code, res.Stderr)
		calls := e.BdCalls()
		require.Len(t, calls, 1)
		assert.Equal(t, "show", calls[0][4])
	})
}
