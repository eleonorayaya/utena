package e2e

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func init() {
	add("skills: the shipped guides never call a person the owner or teach a removed command", func(t *testing.T, e *env) {
		owner := regexp.MustCompile(`(?i)\bowner\b`)
		for _, args := range [][]string{{"skill", "show"}, {"skill", "show", "work"}, {"skill", "show", "agents"}} {
			res := e.Run(args...)

			require.Equal(t, 0, res.Code, "%v: %s", args, res.Stderr)
			assert.NotEmpty(t, res.Stdout, "%v", args)
			assert.False(t, owner.MatchString(res.Stdout), "%v calls a person the owner", args)
			for _, gone := range []string{"sign-off", "--answer"} {
				assert.NotContains(t, res.Stdout, gone, "%v", args)
			}
		}
		assert.Empty(t, e.BdCalls())
	})

	// Log: the flow's bd writes; the same flow under enforce, with the spec's grants, runs in daily_flows_test.go.
	addLog("skills: the finish-and-approve flow the work guide teaches runs", func(t *testing.T, e *env) {
		who := osActor(t)
		doc := filepath.Join(e.tmp, "result.md")
		require.NoError(t, os.WriteFile(doc, []byte("# Result\n"), 0o600))
		e.Shim.ReplyFor("show", approvalTask("ut-1.1", who, "utena:approver:"+who), "", 0)
		e.Shim.ReplyFor("children", "[]", "", 0)

		res := e.Run("artifact", "new", "ut-1.1", doc)
		require.Equal(t, 0, res.Code, res.Stderr)
		res = e.Run("work", "done", "ut-1.1", "--reason", "END")
		require.Equal(t, 0, res.Code, res.Stderr)
		calls := e.BdCalls()
		assert.Equal(t, e.BdCall(who, "label", "add", "ut-1.1", "utena:done"), calls[len(calls)-1], "done marks the task")

		marked := approvalTask("ut-1.1", who, "utena:approver:"+who, "utena:done")
		e.Shim.ReplyFor("show", marked, "", 0)
		e.Shim.ReplyFor("list", marked, "", 0)
		res = e.Run("work", "ls", "--approver", "me", "--state", "done")
		require.Equal(t, 0, res.Code, res.Stderr)
		assert.Contains(t, res.Stdout, "ut-1.1")

		writes := func() [][]string {
			var out [][]string
			for _, c := range e.BdCalls() {
				if slices.Contains([]string{"note", "label", "close", "update"}, c[4]) {
					out = append(out, c)
				}
			}
			return out
		}
		before := writes()
		res = e.Run("work", "send-back", "ut-1.1")
		assert.Equal(t, 2, res.Code, res.Stderr)
		assert.Equal(t, before, writes(), "a send-back with no reason writes nothing")
		res = e.Run("work", "send-back", "ut-1.1", "--reason", "add the tests")
		assert.Equal(t, 0, res.Code, res.Stderr)
		assert.Equal(t, [][]string{
			e.BdCall(who, "note", "ut-1.1", "--", "Sent back by "+who+": add the tests"),
			e.BdCall(who, "label", "remove", "ut-1.1", "utena:done"),
		}, writes()[len(before):])

		e.Shim.ReplyFor("show", approvalTask("ut-1.1", who, "utena:approver:"+who), "", 0)
		before = writes()
		res = e.Run("work", "approve", "ut-1.1")
		assert.Equal(t, 1, res.Code, res.Stderr)
		assert.Equal(t, before, writes(), "a refused approve writes nothing")
	})
}
