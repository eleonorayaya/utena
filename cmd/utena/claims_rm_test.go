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

func (c *claimsWorld) givePieces(ids ...string) {
	c.t.Helper()
	c.add(c.wsHost, "alpha")
	for _, id := range ids {
		c.give("demo", id, "alpha")
	}
}

func (c *claimsWorld) piecesLeft() []string {
	var out []string
	pieces, err := c.client.ListPieces(context.Background(), "demo")
	if err != nil {
		return nil
	}
	for _, p := range pieces {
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
		r.log = append(r.log, fmt.Sprintf("%s bd=%d pieces=%d", step, len(r.c.shim.Calls()), len(r.c.piecesLeft())))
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
	c.prepare()
	c.givePieces("ut-pj", "ut-q")
	c.shim.ReplyFor("list", briefList(heldItem("ut-pj.2", "demo.a1", "ready-to-merge"), heldItem("ut-pj.1", "", "ready-to-merge"), heldItem("ut-pjx.1", "", "ready-to-merge"), heldItem("ut-zz.1", "", "ready-to-merge")), "", 0)
	runner := rmFake{}.runner()

	code, stdout, stderr := c.run(runner, "workspace", "rm", "demo")

	assert.Equal(t, 1, code, stderr)
	assert.Empty(t, stdout)
	assert.Equal(t, "utena: workspace demo has tasks ready to merge: ut-pj.1 ut-pj.2; the owner merges them first (work take, then work close)\n", stderr)
	assert.Empty(t, runner.Calls())
	assert.Equal(t, [][]string{c.listCall("-l", "ready-to-merge")}, c.args())
	assert.Equal(t, []string{"ut-pj", "ut-q"}, c.piecesLeft())
}

func TestWorkspaceRm_TasksOfOtherPiecesOrNoneDoNotRefuse(t *testing.T) {
	for name, reply := range map[string]string{
		"another workspace's piece": briefList(heldItem("ut-pjx.1", "", "ready-to-merge")),
		"none at all":               "[]",
	} {
		t.Run(name, func(t *testing.T) {
			c := newClaimsWorld(t, "host-a", "host-a")
			c.prepare()
			c.givePieces("ut-pj")
			c.shim.ReplyFor("list", reply, "", 0)

			code, stdout, stderr := c.run(rmFake{}.runner(), "workspace", "rm", "demo")

			assert.Equal(t, 0, code, stderr)
			assert.Equal(t, "demo\n", stdout)
		})
	}
}

func TestWorkspaceRm_WithNoPiecesNoBdCallIsMade(t *testing.T) {
	c := newClaimsWorld(t, "host-a", "host-a")
	c.prepare()

	code, _, stderr := c.run(rmFake{}.runner(), "workspace", "rm", "demo")

	assert.Equal(t, 0, code, stderr)
	assert.Empty(t, c.args())
	assert.Empty(t, c.workspaceRows())
}

func TestWorkspaceRm_TheOrderIsGuardPreflightKillClaimsPiecesRemoveScriptUtenaServer(t *testing.T) {
	c := newClaimsWorld(t, "host-a", "host-a")
	c.prepare()
	c.agents("a1")
	c.givePieces("ut-pj", "ut-pk")
	c.shim.ReplyWhen([]string{"list", "-l", "ready-to-merge"}, "[]", "", 0)
	c.shim.ReplyWhen([]string{"list", "--status", "in_progress"}, briefList(
		heldItem("ut-pk.1", "demo.a1"), heldItem("ut-pj.3", "demo.gone", "stuck"), heldItem("ut-pj.2", "demo2.a1"), heldItem("ut-pj.4", "demo-b.a1"), heldItem("ut-pj.5", "owner"),
	), "", 0)
	trace := &rmTrace{c: c}

	code, stdout, stderr := c.run(trace.fake(nil).runner(), "workspace", "rm", "demo")

	assert.Equal(t, 0, code, stderr)
	assert.Equal(t, "demo\n", stdout)
	assert.Equal(t, []string{"preflight bd=1 pieces=2", "kill session:w bd=1 pieces=2", "remove bd=5 pieces=0", "kill session:step bd=5 pieces=0"}, trace.log)
	assert.Equal(t, [][]string{
		c.listCall("-l", "ready-to-merge"),
		c.inProgressCall(),
		c.unclaim("demo.gone", "ut-pj.3"),
		c.call("owner", "label", "remove", "ut-pj.3", "stuck"),
		c.unclaim("demo.a1", "ut-pk.1"),
	}, c.args())
	assert.Empty(t, c.workspaceRows())
	assert.Empty(t, c.piecesLeft())
}

func TestWorkspaceRm_ADirtyCheckoutRefusesAtThePreflightWithNoBdWriteAndPiecesKept(t *testing.T) {
	c := newClaimsWorld(t, "host-a", "host-a")
	c.prepare()
	c.givePieces("ut-pj")
	c.shim.ReplyFor("list", "[]", "", 0)
	trace := &rmTrace{c: c}

	code, _, stderr := c.run(trace.fake(failWith(9, "api: has uncommitted changes")).runner(), "workspace", "rm", "demo")

	assert.Equal(t, 1, code, stderr)
	assert.Empty(t, c.writes())
	assert.Equal(t, []string{"ut-pj"}, c.piecesLeft())
	assert.Equal(t, []string{"preflight bd=1 pieces=1", "kill session:step bd=1 pieces=1"}, trace.log)
}

func TestWorkspaceRm_AFailureOnTheSecondUnclaimKeepsEverythingAndARerunFinishes(t *testing.T) {
	c := newClaimsWorld(t, "host-a", "host-a")
	c.prepare()
	c.agents("a1", "a2")
	c.givePieces("ut-pj")
	c.shim.ReplyWhen([]string{"list", "-l", "ready-to-merge"}, "[]", "", 0)
	c.shim.ReplyWhen([]string{"list", "--status", "in_progress"}, briefList(heldItem("ut-pj.1", "demo.a1"), heldItem("ut-pj.2", "demo.a2")), "", 0)
	c.shim.ReplyWhen([]string{"unclaim", "ut-pj.2"}, "", "boom", 1)
	trace := &rmTrace{c: c}

	code, stdout, stderr := c.run(trace.fake(nil).runner(), "workspace", "rm", "demo")

	assert.Equal(t, 4, code, stderr)
	assert.Empty(t, stdout)
	assert.Equal(t, "utena: remove: the sessions are stopped and the worktrees were kept; claims were not all released: release ut-pj.2: boom; run workspace rm demo again\n", stderr)
	assert.Equal(t, []string{"preflight bd=1 pieces=1", "kill session:w bd=1 pieces=1", "kill session:step bd=4 pieces=1"}, trace.log, "no remove script ran")
	assert.Equal(t, []string{"ut-pj"}, c.piecesLeft())
	assert.NotEmpty(t, c.workspaceRows())

	c.shim.ReplyWhen([]string{"list", "--status", "in_progress"}, briefList(heldItem("ut-pj.2", "demo.a2")), "", 0)
	c.shim.ReplyWhen([]string{"unclaim", "ut-pj.2"}, "", "", 0)
	trace2 := &rmTrace{c: c}
	code, stdout, stderr = c.run(trace2.fake(nil).runner(), "workspace", "rm", "demo")

	assert.Equal(t, 0, code, stderr)
	assert.Equal(t, "demo\n", stdout)
	assert.Empty(t, c.workspaceRows())
	assert.Empty(t, c.piecesLeft())
}

func TestWorkspaceRm_WhereNoClaimCanBeReachedThePiecesAreStillHandedBackBeforeTheRemoveScript(t *testing.T) {
	setups := map[string]func(t *testing.T) *claimsWorld{
		"another host": func(t *testing.T) *claimsWorld {
			c := newClaimsWorld(t, "host-a", "host-b")
			c.prepare()
			return c
		},
		"host unset": func(t *testing.T) *claimsWorld {
			c := newClaimsWorld(t, "", "host-a")
			c.prepare()
			return c
		},
		"not prepared": func(t *testing.T) *claimsWorld {
			c := newClaimsWorld(t, "host-a", "host-a")
			c.configure()
			return c
		},
		"bd missing": func(t *testing.T) *claimsWorld {
			c := newClaimsWorld(t, "host-a", "host-a")
			c.prepare()
			c.missingBd()
			return c
		},
	}
	for name, setup := range setups {
		t.Run(name, func(t *testing.T) {
			c := setup(t)
			c.givePieces("ut-pj", "ut-pk")
			trace := &rmTrace{c: c}

			code, stdout, stderr := c.run(trace.fake(nil).runner(), "workspace", "rm", "demo")

			assert.Equal(t, 0, code, stderr)
			assert.Equal(t, "demo\n", stdout)
			assert.Equal(t, []string{"preflight bd=0 pieces=2", "kill session:w bd=0 pieces=2", "remove bd=0 pieces=0", "kill session:step bd=0 pieces=0"}, trace.log)
			assert.Empty(t, c.args())
			assert.Empty(t, c.workspaceRows())
			assert.Empty(t, c.piecesLeft())
			if name == "another host" {
				assert.Equal(t, "utena: demo is on host host-b; its work database is not reachable from here, claims there were not touched\n", stderr)
			} else {
				assert.Empty(t, stderr)
			}
		})
	}
}

func TestWorkspaceRm_AWorkspaceWithNoRowMakesNoHookCall(t *testing.T) {
	c := newClaimsWorld(t, "host-a", "host-a")
	c.prepare()

	code, stdout, stderr := c.run(rmFake{}.runner(), "workspace", "rm", "ghost")

	assert.Equal(t, 0, code, stderr)
	assert.Equal(t, "ghost\n", stdout)
	assert.Empty(t, c.args())
	assert.EqualValues(t, 0, c.srcCalls.Load())
}

func TestWorkspaceRm_ARecordedAgentWithNoPieceStillHasItsClaimsReleased(t *testing.T) {
	c := newClaimsWorld(t, "host-a", "host-a")
	c.prepare()
	c.agents("a1")
	c.shim.ReplyFor("list", briefList(heldItem("ut-1.1", "demo.a1")), "", 0)

	code, _, stderr := c.run(rmFake{}.runner(), "workspace", "rm", "demo")

	assert.Equal(t, 0, code, stderr)
	assert.Equal(t, [][]string{c.inProgressCall(), c.unclaim("demo.a1", "ut-1.1")}, c.args())
}

var (
	_ = context.Background
	_ = slices.Contains[[]string]
	_ = api.Piece{}
	_ = require.NoError
)
