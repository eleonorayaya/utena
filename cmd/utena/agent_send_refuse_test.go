package main

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/eleonorayaya/utena/internal/api"
)

const refuseBlocks = `{"blocks":[{"block_id":"block:pane1","label":"a1"},{"block_id":"block:fac","label":"facilitator"},{"block_id":"block:lead","label":"boss"},{"block_id":"block:person","label":"eleonora"}]}`

func TestAgentSend_RefusesTheFacilitatorAndAPersonsPane(t *testing.T) {
	t.Parallel()

	roster := rosterOf(
		api.Agent{Name: "a1", Kind: "stub"},
		api.Agent{Name: "facilitator", Kind: "stub"},
		api.Agent{Name: "boss", Kind: "stub", Tags: []string{"facilitator"}},
	)
	tests := []struct {
		name, target, want string
	}{
		{"the facilitator by its name", "demo.facilitator", "facilitator's pane"},
		{"the facilitator by its tag", "demo.boss", "facilitator's pane"},
		{"a person's session, which is no agent of the roster", "demo.eleonora", "person's session"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			w := agentWorld("idle", "claude", "")
			w.blocks = refuseBlocks
			runner := w.runner()
			code, stdout, stderr := runAgentSubOn(t, roster, runner, "send", tc.target, "x")
			assert.Equal(t, 2, code)
			assert.Empty(t, stdout)
			assert.Contains(t, stderr, tc.want)
			assert.Contains(t, stderr, "put the decision on the task")
			for _, call := range runner.Calls() {
				assert.False(t, strings.Contains(strings.Join(call, " "), "block call") || strings.Contains(strings.Join(call, " "), "send"), "typed into the pane: %q", call)
			}
		})
	}
}

func TestAgentSend_StillSendsToAnAgentOfTheRoster(t *testing.T) {
	t.Parallel()

	w := agentWorld("idle", "claude", "")
	w.blocks = refuseBlocks
	code, _, stderr := runAgentSubOn(t, rosterOf(api.Agent{Name: "a1", Kind: "stub"}, api.Agent{Name: "facilitator", Kind: "stub"}), w.runner(), "send", "--no-wait", "demo.a1", "x")
	assert.NotEqual(t, 2, code, stderr)
	assert.NotContains(t, stderr, "put the decision on the task")
}
