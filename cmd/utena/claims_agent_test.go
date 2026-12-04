package main

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/rex"
)

func (c *claimsWorld) agents(names ...string) {
	c.t.Helper()
	for _, n := range names {
		c.addAgent("demo", n, "claude", "c-"+n)
	}
}

func plainRunner() *rex.FakeRunner { return newWorld().runner() }

const serverDownText = "Error: failed to open database: Dolt server unreachable at 127.0.0.1:34567: dial tcp 127.0.0.1:34567: connect: connection refused"

func TestAgentLs_ShowsTheTasksEachAgentHoldsFromOneCall(t *testing.T) {
	c := newClaimsWorld(t, "host-a", "host-a")
	c.agents("a", "ab", "c")
	c.shim.ReplyFor("list", briefList(
		heldItem("ut-1.2", "demo.a"), heldItem("ut-1.10", "demo.a"), heldItem("ut-1.3", "demo.ab"),
		heldItem("ut-9.1", "demo-b.a"), heldItem("ut-9.2", "other.a"), heldItem("ut-9.3", "owner"),
	), "", 0)

	code, stdout, stderr := c.run(plainRunner(), "agent", "ls", "-w", "demo")

	assert.Equal(t, 0, code, stderr)
	assert.Empty(t, stderr)
	assert.Equal(t, "NAME  KIND    STATE    TASKS\na     claude  stopped  ut-1.10,ut-1.2\nab    claude  stopped  ut-1.3\nc     claude  stopped  -\n", stdout)
	assert.Equal(t, [][]string{c.inProgressCall()}, c.args())
}

func TestAgentLs_ShowsATaskOutsideTheWorkspacesPieces(t *testing.T) {
	c := newClaimsWorld(t, "host-a", "host-a")
	c.givePieces("ut-pj")
	c.agents("a1")
	c.shim.ReplyFor("list", briefList(heldItem("ut-zz.1", "demo.a1"), heldItem("ut-pj.1", "demo.a1")), "", 0)

	code, stdout, stderr := c.run(plainRunner(), "agent", "ls", "-w", "demo")

	assert.Equal(t, 0, code, stderr)
	lines := strings.Split(strings.TrimSpace(stdout), "\n")
	require.Len(t, lines, 2)
	assert.Equal(t, []string{"NAME", "KIND", "STATE", "TASKS"}, strings.Fields(lines[0]))
	assert.Equal(t, []string{"a1", "claude", "stopped", "ut-pj.1,ut-zz.1"}, strings.Fields(lines[1]))
}

func TestAgentRm_ReleasesATaskOutsideTheWorkspacesPieces(t *testing.T) {
	c := newClaimsWorld(t, "host-a", "host-a")
	c.givePieces("ut-pj")
	c.agents("a1")
	c.shim.ReplyFor("list", briefList(heldItem("ut-zz.1", "demo.a1")), "", 0)

	code, _, stderr := c.run(plainRunner(), "agent", "rm", "-w", "demo", "a1")

	assert.Equal(t, 0, code, stderr)
	assert.Equal(t, [][]string{c.heldByCall("demo.a1"), c.unclaim("demo.a1", "ut-zz.1")}, c.args())
	assert.Empty(t, c.agentNamesIn("demo"))
}

func TestAgentLs_NoAgentsMakesNoBdCall(t *testing.T) {
	c := newClaimsWorld(t, "host-a", "host-a")

	code, stdout, stderr := c.run(plainRunner(), "agent", "ls", "-w", "demo")

	assert.Equal(t, 0, code, stderr)
	assert.Empty(t, stdout)
	assert.Empty(t, c.args())
}

func TestAgentRm_ClosesThePaneThenReleasesEachTaskThenForgetsTheRow(t *testing.T) {
	c := newClaimsWorld(t, "host-a", "host-a")
	c.agents("a1", "a2")
	c.shim.ReplyFor("list", briefList(heldItem("ut-1.2", "demo.a1", "stuck"), heldItem("ut-1.1", "demo.a1", "role:impl")), "", 0)
	w := newWorld()
	w.blocks = blocksOf("shell", "block:sh", "a1", "block:a1")
	runner := w.runner()
	orig := runner.OnRun
	var atClose, atForget []int
	runner.OnRun = func(args []string) ([]byte, error) {
		if cmd, sub := commandOf(args); cmd == "block" && sub == "close" {
			atClose = append(atClose, len(c.shim.Calls()))
		}
		if scriptKind(args) == "delete" {
			atForget = append(atForget, len(c.shim.Calls()))
		}
		return orig(args)
	}

	code, stdout, stderr := c.run(runner, "agent", "rm", "-w", "demo", "a1")

	assert.Equal(t, 0, code, stderr)
	assert.Equal(t, "a1\n", stdout)
	assert.Equal(t, []int{0}, atClose, "the pane is closed before any bd call")
	assert.Equal(t, []int{4}, atForget, "the row is forgotten after the last release")
	assert.Equal(t, []string{"close:block:a1", "script:delete"}, w.operations())
	assert.Equal(t, [][]string{
		c.heldByCall("demo.a1"),
		c.unclaim("demo.a1", "ut-1.1"),
		c.unclaim("demo.a1", "ut-1.2"),
		c.call("owner", "label", "remove", "ut-1.2", "stuck"),
	}, c.args())
	assert.Equal(t, []string{"a2"}, c.agentNamesIn("demo"))
}

func TestAgentRm_WithNothingHeldOnlyTheListIsCalled(t *testing.T) {
	c := newClaimsWorld(t, "host-a", "host-a")
	c.agents("a1")
	c.shim.ReplyFor("list", "[]", "", 0)

	code, _, stderr := c.run(plainRunner(), "agent", "rm", "-w", "demo", "a1")

	assert.Equal(t, 0, code, stderr)
	assert.Equal(t, [][]string{c.heldByCall("demo.a1")}, c.args())
	assert.Empty(t, c.agentNamesIn("demo"))
}

func TestAgentRm_AnUnknownAgentExitsThreeWithNoBdCall(t *testing.T) {
	c := newClaimsWorld(t, "host-a", "host-a")
	c.agents("a1")

	code, _, stderr := c.run(plainRunner(), "agent", "rm", "-w", "demo", "zz")

	assert.Equal(t, 3, code, stderr)
	assert.Empty(t, c.args())
	assert.Equal(t, []string{"a1"}, c.agentNamesIn("demo"))
}

func TestAgentRm_FailsClosedAndARerunFinishes(t *testing.T) {
	for name, fail := range map[string]func(c *claimsWorld){
		"a refused unclaim": func(c *claimsWorld) { c.shim.ReplyFor("unclaim", "", "not the holder", 1) },
		"the server is down": func(c *claimsWorld) {
			c.shim.ReplyFor("list", "", serverDownText, 1)
		},
	} {
		t.Run(name, func(t *testing.T) {
			c := newClaimsWorld(t, "host-a", "host-a")
			c.agents("a1")
			c.shim.ReplyFor("list", briefList(heldItem("ut-1.1", "demo.a1"), heldItem("ut-1.2", "demo.a1")), "", 0)
			fail(c)
			w := newWorld()
			w.blocks = blocksOf("shell", "block:sh", "a1", "block:a1")

			code, stdout, stderr := c.run(w.runner(), "agent", "rm", "-w", "demo", "a1")

			assert.Equal(t, 4, code, stderr)
			assert.Empty(t, stdout)
			assert.Contains(t, stderr, "utena: release: ")
			assert.Contains(t, stderr, "the utena server's row for a1 was kept, run agent rm again")
			assert.Equal(t, []string{"close:block:a1"}, w.operations(), "the pane is closed")
			assert.Equal(t, []string{"a1"}, c.agentNamesIn("demo"), "its row on the utena server is kept")

			c.shim.ReplyFor("unclaim", "", "", 0)
			c.shim.ReplyFor("list", briefList(heldItem("ut-1.1", "demo.a1")), "", 0)
			w2 := newWorld()
			code, stdout, stderr = c.run(w2.runner(), "agent", "rm", "-w", "demo", "a1")

			assert.Equal(t, 0, code, stderr)
			assert.Equal(t, "a1\n", stdout)
			assert.Empty(t, c.agentNamesIn("demo"))
		})
	}
}

func TestAgentRm_FailsOnTheSecondUnclaimAndNamesIt(t *testing.T) {
	c := newClaimsWorld(t, "host-a", "host-a")
	c.agents("a1")
	c.shim.ReplyFor("list", briefList(heldItem("ut-1.1", "demo.a1"), heldItem("ut-1.2", "demo.a1")), "", 0)
	c.shim.ReplyWhen([]string{"unclaim", "ut-1.2"}, "", "boom", 1)

	code, _, stderr := c.run(plainRunner(), "agent", "rm", "-w", "demo", "a1")

	assert.Equal(t, 4, code, stderr)
	assert.Contains(t, stderr, "release ut-1.2: boom")
	assert.Len(t, c.callsOf("unclaim"), 2)
}

func TestAgentLs_WhenTheWorkDatabaseCannotBeReadTasksAreQuestionMarksAndTheMessageSaysWhy(t *testing.T) {
	c := newClaimsWorld(t, "host-a", "host-a")
	c.agents("a1")
	c.doltDown()

	code, stdout, stderr := c.run(plainRunner(), "agent", "ls", "-w", "demo")

	assert.Equal(t, 0, code, stderr)
	assert.Equal(t, "NAME  KIND    STATE    TASKS\na1    claude  stopped  ?\n", stdout)
	assert.Contains(t, stderr, "the work database was not read: ")
	assert.Contains(t, stderr, "the work database server is not reachable at 127.0.0.1:34567")
	assert.Contains(t, stderr, "TASKS shows ?")
	assert.NotContains(t, stderr, "bd dolt start")
}
