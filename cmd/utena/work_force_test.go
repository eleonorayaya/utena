package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestWorkClose_ForceChecksTheItemIsATaskThenClosesWithForce(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.shim.ReplyFor("show", list(item("ut-1.1", "A task", "task", "open", "ws.impl", "ut-1", "project:alpha")), "", 0)

	code, stdout, stderr := p.run("work", "close", "ut-1.1", "--force", "--reason", "cancelled: not needed")

	assert.Equal(t, 0, code, stderr)
	assert.Empty(t, stdout)
	assert.Equal(t, [][]string{
		p.call("owner", "show", "ut-1.1", "--json", "--readonly"),
		p.call("owner", "close", "ut-1.1", "--force", "--reason=cancelled: not needed"),
	}, p.args())
}

func TestWorkClose_ForceWithoutAReasonStillCloses(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.shim.ReplyFor("show", list(item("ut-1.1", "A task", "task", "open", "", "ut-1", "project:alpha")), "", 0)

	code, _, stderr := p.run("work", "close", "ut-1.1", "--force")

	assert.Equal(t, 0, code, stderr)
	assert.Equal(t, [][]string{
		p.call("owner", "show", "ut-1.1", "--json", "--readonly"),
		p.call("owner", "close", "ut-1.1", "--force"),
	}, p.args())
}

func TestWorkClose_ForceIsRefusedForAnAgentCallerWithNoBdCall(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.withAgent("ws", "impl")

	code, stdout, stderr := p.run("work", "close", "ut-1.1", "--force", "-w", "ws", "--as", "impl")

	assert.Equal(t, 2, code)
	assert.Empty(t, stdout)
	assert.Contains(t, stderr, "--force is for the owner")
	assert.Empty(t, p.args())
}

func TestWorkClose_ForceOnAPieceIsRefusedBeforeAnyChange(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.shim.ReplyFor("show", list(item("ut-1", "A piece", "epic", "open", "", "", "project:alpha")), "", 0)

	code, stdout, stderr := p.run("work", "close", "ut-1", "--force")

	assert.Equal(t, 2, code)
	assert.Empty(t, stdout)
	assert.Contains(t, stderr, "close or cancel its tasks first")
	assert.Equal(t, [][]string{p.call("owner", "show", "ut-1", "--json", "--readonly")}, p.args())
}

func TestWorkClose_ForceWithABadReasonMakesNoBdCall(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")

	code, _, _ := p.run("work", "close", "ut-1.1", "--force", "--reason", "a\nb")

	assert.Equal(t, 2, code)
	assert.Empty(t, p.args())
}

func TestWorkClose_ABlockedTaskWithoutForceKeepsBdsRefusal(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	refusal := "cannot close blocked issue: ut-1.2 is blocked by [ut-1.1] (use --force to override)"
	p.shim.Reply("", refusal, 1)

	code, stdout, stderr := p.run("work", "close", "ut-1.2")

	assert.Equal(t, 1, code)
	assert.Empty(t, stdout)
	assert.Contains(t, stderr, refusal)
	assert.Equal(t, [][]string{p.call("owner", "close", "ut-1.2")}, p.args())
}

func TestWorkClose_AForcedCloseOfAHeldTaskIsRefusedByBdOnlyWhenBdRefuses(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.shim.ReplyFor("show", list(item("ut-1.1", "A task", "task", "in_progress", "ws.impl", "ut-1", "project:alpha")), "", 0)
	p.shim.ReplyFor("close", "", "dolt exploded", 1)

	code, _, stderr := p.run("work", "close", "ut-1.1", "--force")

	assert.Equal(t, 1, code)
	assert.Contains(t, stderr, "utena: work close: ")
	assert.Contains(t, stderr, "dolt exploded")
}
