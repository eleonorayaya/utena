package main

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/eleonorayaya/utena/internal/workspace"
)

func TestGuessedForms_UntagIsTagRm(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")

	code, stdout, stderr := p.run("work", "untag", "ut-1", "stuck")

	assert.Equal(t, 0, code, stderr)
	assert.Empty(t, stdout)
	assert.Equal(t, [][]string{p.call("owner", "label", "remove", "ut-1", "stuck")}, p.args())
}

func TestGuessedForms_BareAgentLsSaysWSIsRequired(t *testing.T) {
	t.Parallel()
	code, _, stderr := runWith(t, newWorld().runner(), &workspace.FakeFiles{}, longLimit, "agent", "ls")

	assert.Equal(t, 2, code)
	assert.Contains(t, stderr, "WS is required, such as: utena agent ls WS")
	assert.NotContains(t, stderr, "must match")
}

func TestGuessedForms_BareCheckoutKeepsTheOperandCount(t *testing.T) {
	t.Parallel()
	code, _, stderr := runWith(t, newWorld().runner(), &workspace.FakeFiles{}, longLimit, "workspace", "checkout")

	assert.Equal(t, 2, code)
	assert.Contains(t, stderr, "expected 2 operand(s), got 0")
	assert.NotContains(t, stderr, "WS is required")
}

func TestGuessedForms_VersionFlagPrintsTheVersion(t *testing.T) {
	t.Parallel()
	code, stdout, stderr := runWith(t, newWorld().runner(), &workspace.FakeFiles{}, longLimit, "--version")

	assert.Equal(t, 0, code, stderr)
	assert.Equal(t, "utena version "+buildVersion()+"\n", stdout)
}
