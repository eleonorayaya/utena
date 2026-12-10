package e2e

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func init() {
	add("signoff removal: the sign-off flags are gone, exit 2 with what to use, and make no bd call", func(t *testing.T, e *env) {
		for _, tc := range []struct {
			args []string
			want string
		}{
			{[]string{"work", "wait", "ut-1.1", "Is it right?", "--sign-off"}, "attach the doc with artifact new TASK PATH, then run work done TASK"},
			{[]string{"work", "ls", "--sign-off"}, "use work ls --approver me --state done"},
			{[]string{"work", "close", "ut-1.1", "--answer", "approved"}, "use work approve ID, or work send-back ID --reason TEXT"},
		} {
			res := e.Run(tc.args...)

			assert.Equal(t, 2, res.Code, "%v: %s", tc.args, res.Stderr)
			assert.Contains(t, res.Stderr, tc.want, "%v", tc.args)
			assert.Empty(t, res.Stdout, "%v", tc.args)
		}
		assert.Empty(t, e.BdCalls(), "a refused flag reaches no store")
	})

	// Log: the attach, mark and close writes; the same under enforce runs in daily_flows_test.go.
	addLog("signoff removal: a doc attached to a task as an artifact, the task marked done, shows in to approve, and approve closes it", func(t *testing.T, e *env) {
		who := osActor(t)
		doc := filepath.Join(e.tmp, "plan.md")
		require.NoError(t, os.WriteFile(doc, []byte("# Plan\n\nIs this the plan?\n"), 0o600))
		mine := approvalTask("ut-1.1", who, "utena:approver:"+who)
		e.Shim.ReplyFor("show", mine, "", 0)
		e.Shim.ReplyFor("children", "[]", "", 0)

		res := e.Run("artifact", "new", "ut-1.1", doc)

		require.Equal(t, 0, res.Code, res.Stderr)
		res = e.Run("artifact", "show", "ut-1.1", "plan.md")
		require.Equal(t, 0, res.Code, res.Stderr)
		assert.Contains(t, res.Stdout, "text/markdown")

		res = e.Run("work", "done", "ut-1.1", "--reason", "ready for review")

		require.Equal(t, 0, res.Code, res.Stderr)
		var labelled bool
		for _, c := range e.BdCalls() {
			assert.NotEqual(t, "close", c[4], "done on a task with an approver does not close it")
			if c[4] == "label" {
				labelled = true
			}
		}
		assert.True(t, labelled, "the task is marked done")

		marked := approvalTask("ut-1.1", who, "utena:approver:"+who, "utena:done")
		e.Shim.ReplyFor("list", marked, "", 0)
		e.Shim.ReplyFor("show", marked, "", 0)
		res = e.Run("work", "ls", "--approver", "me", "--state", "done")

		require.Equal(t, 0, res.Code, res.Stderr)
		assert.Contains(t, res.Stdout, "ut-1.1")

		res = e.Run("work", "approve", "ut-1.1")

		require.Equal(t, 0, res.Code, res.Stderr)
		calls := e.BdCalls()
		assert.Equal(t, "close", calls[len(calls)-1][4], "approve closes the task")
		assert.Contains(t, calls[len(calls)-1], "ut-1.1")
	})
}
