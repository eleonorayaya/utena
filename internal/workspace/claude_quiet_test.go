package workspace_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// The quiet env vars are in the workspace's settings file (merge_test.go), not set by the launch.
func TestClaudeScripts_AddNoMCPFlagAndLeaveMCPToTheUser(t *testing.T) {
	t.Parallel()
	for _, kind := range []string{"launch", "resume"} {
		t.Run(kind, func(t *testing.T) {
			t.Parallel()
			plan := "run 0\n"
			if kind == "resume" {
				plan = "run 1\nrun 0\n"
			}
			e := newWrapperEnv(t, plan, "0\n")
			script, args, _ := scriptFor(kind)

			assert.Equal(t, 0, e.run(script, args))

			assert.NotContains(t, e.claudeArgs(1), "--strict-mcp-config")
			assert.NotContains(t, e.claudeArgs(1), "--mcp-config")
			assert.Contains(t, e.claudeArgs(1), "--x", "arguments after -- still reach claude")
		})
	}
}
