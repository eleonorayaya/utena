package main

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func (c *claimsWorld) giveGoals(ids ...string) {
	c.t.Helper()
	c.add(c.wsHost, "alpha")
	for _, id := range ids {
		c.give("demo", id, "alpha")
		c.shim.ReplyWhen([]string{"show", id}, fmt.Sprintf(`[{"id":%q,"issue_type":"epic","status":"open"}]`, id), "", 0)
	}
}

func (c *claimsWorld) showCall(id string) []string {
	return append(c.pre("owner"), "show", id, "--json", "--readonly")
}

func (c *claimsWorld) goalsLeft() []string {
	var out []string
	goals, err := c.client.ListGoals(context.Background(), "demo")
	if err != nil {
		return nil
	}
	for _, p := range goals {
		out = append(out, p.ID)
	}
	return out
}

type rmTrace struct {
	c   *claimsWorld
	log []string
}

func (r *rmTrace) fake(preflight func() ([]byte, error)) rmFake {
	note := func(step string) {
		r.log = append(r.log, fmt.Sprintf("%s bd=%d goals=%d", step, len(r.c.shim.Calls()), len(r.c.goalsLeft())))
	}
	return rmFake{
		preflight: func() ([]byte, error) {
			note("preflight")
			if preflight != nil {
				return preflight()
			}
			return nil, nil
		},
		kill: func(id string) ([]byte, error) {
			note("kill " + id)
			return nil, nil
		},
		remove: func() ([]byte, error) {
			note("remove")
			return nil, nil
		},
	}
}

func TestWorkspaceRm_AReadyToMergeTaskInScopeRefusesBeforeAnyRexCallOrBdWrite(t *testing.T) {
	c := newClaimsWorld(t, "host-a", "host-a")
	c.giveGoals("ut-pj", "ut-q")
	c.shim.ReplyFor("list", briefList(heldItem("ut-pj.2", "demo.a1", "ready-to-merge"), heldItem("ut-pj.1", "", "ready-to-merge"), heldItem("ut-pjx.1", "", "ready-to-merge"), heldItem("ut-zz.1", "", "ready-to-merge")), "", 0)
	runner := rmFake{}.runner()

	code, stdout, stderr := c.run(runner, "workspace", "rm", "demo")

	assert.Equal(t, 1, code, stderr)
	assert.Empty(t, stdout)
	assert.Equal(t, "utena: workspace demo has tasks ready to merge: ut-pj.1 ut-pj.2; the owner merges them first (work take, then work close)\n", stderr)
	assert.Empty(t, runner.Calls())
	assert.Equal(t, [][]string{c.inProgressCall(), c.listCall("-l", "ready-to-merge")}, c.args())
	assert.Equal(t, []string{"ut-pj", "ut-q"}, c.goalsLeft())
}

func TestWorkspaceRm_TasksOfOtherGoalsOrNoneDoNotRefuse(t *testing.T) {
	for name, reply := range map[string]string{
		"another workspace's goal": briefList(heldItem("ut-pjx.1", "", "ready-to-merge")),
		"none at all":              "[]",
	} {
		t.Run(name, func(t *testing.T) {
			c := newClaimsWorld(t, "host-a", "host-a")
			c.giveGoals("ut-pj")
			c.shim.ReplyFor("list", reply, "", 0)

			code, stdout, stderr := c.run(rmFake{}.runner(), "workspace", "rm", "demo")

			assert.Equal(t, 0, code, stderr)
			assert.Equal(t, "demo\n", stdout)
		})
	}
}

func TestWorkspaceRm_WithNoGoalsNoBdCallIsMade(t *testing.T) {
	c := newClaimsWorld(t, "host-a", "host-a")

	code, _, stderr := c.run(rmFake{}.runner(), "workspace", "rm", "demo")

	assert.Equal(t, 0, code, stderr)
	assert.Empty(t, c.args())
	assert.Empty(t, c.workspaceRows())
}

func TestWorkspaceRm_TheOrderIsGuardPreflightKillClaimsGoalsRemoveScriptUtenaServer(t *testing.T) {
	c := newClaimsWorld(t, "host-a", "host-a")
	c.agents("a1")
	c.giveGoals("ut-pj", "ut-pk")
	c.shim.ReplyWhen([]string{"list", "-l", "ready-to-merge"}, "[]", "", 0)
	c.shim.ReplyWhen([]string{"list", "--status", "in_progress"}, briefList(
		heldItem("ut-pk.1", "demo.a1"), heldItem("ut-pj.3", "demo.gone", "stuck"), heldItem("ut-pj.2", "demo2.a1"), heldItem("ut-pj.4", "demo-b.a1"), heldItem("ut-pj.5", "owner"),
	), "", 0)
	trace := &rmTrace{c: c}

	code, stdout, stderr := c.run(trace.fake(nil).runner(), "workspace", "rm", "demo")

	assert.Equal(t, 0, code, stderr)
	assert.Equal(t, "demo\n", stdout)
	assert.Equal(t, []string{"preflight bd=2 goals=2", "kill session:w bd=2 goals=2", "remove bd=8 goals=0", "kill session:step bd=8 goals=0"}, trace.log)
	assert.Equal(t, [][]string{
		c.inProgressCall(),
		c.listCall("-l", "ready-to-merge"),
		c.inProgressCall(),
		c.unclaim("demo.gone", "ut-pj.3"),
		c.call("owner", "label", "remove", "ut-pj.3", "stuck"),
		c.unclaim("demo.a1", "ut-pk.1"),
		c.showCall("ut-pj"),
		c.showCall("ut-pk"),
	}, c.args())
	assert.Empty(t, c.workspaceRows())
	assert.Empty(t, c.goalsLeft())
}

func TestWorkspaceRm_ADirtyCheckoutRefusesAtThePreflightWithNoBdWriteAndGoalsKept(t *testing.T) {
	c := newClaimsWorld(t, "host-a", "host-a")
	c.giveGoals("ut-pj")
	c.shim.ReplyFor("list", "[]", "", 0)
	trace := &rmTrace{c: c}

	code, _, stderr := c.run(trace.fake(failWith(9, "api: has uncommitted changes")).runner(), "workspace", "rm", "demo")

	assert.Equal(t, 1, code, stderr)
	assert.Empty(t, c.writes())
	assert.Equal(t, []string{"ut-pj"}, c.goalsLeft())
	assert.Equal(t, []string{"preflight bd=2 goals=1", "preflight bd=2 goals=1", "kill session:step bd=2 goals=1"}, trace.log)
}

func TestWorkspaceRm_AFailureOnTheSecondUnclaimKeepsEverythingAndARerunFinishes(t *testing.T) {
	c := newClaimsWorld(t, "host-a", "host-a")
	c.agents("a1", "a2")
	c.giveGoals("ut-pj")
	c.shim.ReplyWhen([]string{"list", "-l", "ready-to-merge"}, "[]", "", 0)
	c.shim.ReplyWhen([]string{"list", "--status", "in_progress"}, briefList(heldItem("ut-pj.1", "demo.a1"), heldItem("ut-pj.2", "demo.a2")), "", 0)
	c.shim.ReplyWhen([]string{"unclaim", "ut-pj.2"}, "", "boom", 1)
	trace := &rmTrace{c: c}

	code, stdout, stderr := c.run(trace.fake(nil).runner(), "workspace", "rm", "demo")

	assert.Equal(t, 4, code, stderr)
	assert.Empty(t, stdout)
	assert.Equal(t, "utena: remove: the sessions are stopped and the worktrees were kept; claims were not all released: release ut-pj.2: boom; run workspace rm demo again\n", stderr)
	assert.Equal(t, []string{"preflight bd=2 goals=1", "kill session:w bd=2 goals=1", "kill session:step bd=5 goals=1"}, trace.log, "no remove script ran")
	assert.Equal(t, []string{"ut-pj"}, c.goalsLeft())
	assert.NotEmpty(t, c.workspaceRows())

	c.shim.ReplyWhen([]string{"list", "--status", "in_progress"}, briefList(heldItem("ut-pj.2", "demo.a2")), "", 0)
	c.shim.ReplyWhen([]string{"unclaim", "ut-pj.2"}, "", "", 0)
	trace2 := &rmTrace{c: c}
	code, stdout, stderr = c.run(trace2.fake(nil).runner(), "workspace", "rm", "demo")

	assert.Equal(t, 0, code, stderr)
	assert.Equal(t, "demo\n", stdout)
	assert.Empty(t, c.workspaceRows())
	assert.Empty(t, c.goalsLeft())
}

func TestWorkspaceRm_AWorkspaceWithNoRowMakesNoHookCall(t *testing.T) {
	c := newClaimsWorld(t, "host-a", "host-a")

	code, stdout, stderr := c.run(rmFake{}.runner(), "workspace", "rm", "ghost")

	assert.Equal(t, 0, code, stderr)
	assert.Equal(t, "ghost\n", stdout)
	assert.Empty(t, c.args())
}

func TestWorkspaceRm_ARecordedAgentWithNoGoalStillHasItsClaimsReleased(t *testing.T) {
	c := newClaimsWorld(t, "host-a", "host-a")
	c.agents("a1")
	c.shim.ReplyFor("list", briefList(heldItem("ut-1.1", "demo.a1")), "", 0)

	code, _, stderr := c.run(rmFake{}.runner(), "workspace", "rm", "demo")

	assert.Equal(t, 0, code, stderr)
	assert.Equal(t, [][]string{c.inProgressCall(), c.unclaim("demo.a1", "ut-1.1")}, c.args())
}

func TestWorkspaceRm_ReleasesATaskOutsideTheWorkspacesGoals(t *testing.T) {
	c := newClaimsWorld(t, "host-a", "host-a")
	c.agents("a1")
	c.giveGoals("ut-pj")
	c.shim.ReplyWhen([]string{"list", "-l", "ready-to-merge"}, "[]", "", 0)
	c.shim.ReplyWhen([]string{"list", "--status", "in_progress"}, briefList(heldItem("ut-zz.1", "demo.a1")), "", 0)

	code, _, stderr := c.run(rmFake{}.runner(), "workspace", "rm", "demo")

	assert.Equal(t, 0, code, stderr)
	assert.Contains(t, c.args(), c.unclaim("demo.a1", "ut-zz.1"))
	assert.Empty(t, c.goalsLeft())
}

var (
	_ = context.Background
	_ = slices.Contains[[]string]
	_ = api.Goal{}
	_ = require.NoError
)
