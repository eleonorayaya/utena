package workspace_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestClaudeScripts_RunClaudeQuietWithAnEmptyStrictMCPConfig(t *testing.T) {
	t.Parallel()
	for _, kind := range []string{"launch", "resume"} {
		t.Run(kind, func(t *testing.T) {
			t.Parallel()
			plan, starts := "run 0\n", 1
			if kind == "resume" {
				plan, starts = "run 1\nrun 0\n", 2
			}
			e := newWrapperEnv(t, plan, "0\n")
			script, args, _ := scriptFor(kind)

			assert.Equal(t, 0, e.run(script, args))

			got := e.launched(1)
			assert.True(t, got.strict)
			assert.Equal(t, []string{`{"mcpServers":{}}`}, got.mcp)
			assert.Contains(t, got.rest, "--x", "arguments after -- still reach claude")
			assert.Equal(t, starts, strings.Count(e.log(), "env 1 1 1\n"), "the env is set on every claude start, the fallback too")
		})
	}
}

func TestClaudeScripts_TheParkWakeStaysQuiet(t *testing.T) {
	t.Parallel()
	e := newWrapperEnv(t, "park 143\nrun 0\n", "0\n")
	script, args, _ := scriptFor("launch")

	assert.Equal(t, 0, e.run(script, args))

	assert.Equal(t, 2, strings.Count(e.log(), "env 1 1 1\n"))
	assert.Contains(t, e.claudeArgs(2), "--strict-mcp-config")
}
