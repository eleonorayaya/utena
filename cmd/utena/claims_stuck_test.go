package main

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func (c *claimsWorld) stuckRun(tw *timeoutWorld, sub string, extra ...string) (int, string, string) {
	c.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	return c.runIn(ctx, tw, sub, extra...)
}

func (c *claimsWorld) runIn(ctx context.Context, tw *timeoutWorld, sub string, extra ...string) (int, string, string) {
	return c.runCtx(ctx, tw.runner, append([]string{"agent", sub}, subArgs(sub, extra...)...)...)
}

const stuckStdout = "stuck\nmsg: no progress on the pane for 100ms\n"

func stuckStdoutFor(sub string) string {
	if sub == "send" {
		return stuckStdout + "typed: no\n"
	}
	return stuckStdout
}

func TestAgentSendWait_AStuckTurnTagsAndNotesEachHeldTaskWithoutTouchingAClaim(t *testing.T) {
	for _, sub := range []string{"wait", "send"} {
		t.Run(sub, func(t *testing.T) {
			c := newClaimsWorld(t, "host-a", "host-a")
			c.prepare()
			c.agents("a1")
			c.shim.ReplyFor("list", briefList(heldItem("ut-1.1", "demo.a1"), heldItem("ut-1.2", "demo.a1", "stuck"), heldItem("ut-1.3", "demo.a1", "role:impl")), "", 0)
			tw := newTimeoutWorld("working", appClaude, e3Screen)

			code, stdout, stderr := c.stuckRun(tw, sub, "--stuck", "100ms")

			assert.Equal(t, 9, code, stderr)
			assert.Equal(t, stuckStdoutFor(sub), stdout)
			assert.Equal(t, "utena: agent "+sub+": tagged ut-1.1 ut-1.3 stuck\n", stderr)
			note := "stuck: no progress on the pane for 100ms (agent a1)"
			assert.Equal(t, [][]string{
				c.heldByCall("demo.a1"),
				c.call("owner", "label", "add", "ut-1.1", "stuck"),
				c.call("owner", "note", "ut-1.1", "--", note),
				c.call("owner", "label", "add", "ut-1.3", "stuck"),
				c.call("owner", "note", "ut-1.3", "--", note),
			}, c.args())
			assert.Empty(t, c.callsOf("unclaim"))
			assert.Empty(t, c.callsOf("update"))
		})
	}
}

func TestAgentSendWait_AStuckTurnWithNothingToTagPrintsNothingExtra(t *testing.T) {
	c := newClaimsWorld(t, "host-a", "host-a")
	c.prepare()
	c.agents("a1")
	c.shim.ReplyFor("list", briefList(heldItem("ut-1.2", "demo.a1", "stuck")), "", 0)
	tw := newTimeoutWorld("working", appClaude, e3Screen)

	code, stdout, stderr := c.stuckRun(tw, "wait", "--stuck", "100ms")

	assert.Equal(t, 9, code, stderr)
	assert.Equal(t, stuckStdout, stdout)
	assert.Empty(t, stderr)
	assert.Equal(t, [][]string{c.heldByCall("demo.a1")}, c.args())
}

func TestAgentSendWait_AFailingMarkingNeverChangesTheResult(t *testing.T) {
	setups := map[string]func(c *claimsWorld){
		"the server is down": func(c *claimsWorld) { c.shim.ReplyFor("list", "", serverDownText, 1) },
		"a refused tag": func(c *claimsWorld) {
			c.shim.ReplyFor("list", briefList(heldItem("ut-1.1", "demo.a1")), "", 0)
			c.shim.ReplyFor("label", "", "no", 1)
		},
		"bd that never ends": func(c *claimsWorld) {
			c.work.Timeout = "300ms"
			c.prepare()
			c.shim.BlockUntilKilled()
		},
	}
	for name, setup := range setups {
		for _, sub := range []string{"wait", "send"} {
			t.Run(name+"/"+sub, func(t *testing.T) {
				c := newClaimsWorld(t, "host-a", "host-a")
				c.prepare()
				c.agents("a1")
				setup(c)
				tw := newTimeoutWorld("working", appClaude, e3Screen)

				start := time.Now()
				code, stdout, stderr := c.stuckRun(tw, sub, "--stuck", "100ms")

				assert.Equal(t, 9, code, stderr)
				assert.Equal(t, stuckStdoutFor(sub), stdout)
				assert.Contains(t, stderr, "utena: agent "+sub+": the stuck agent's claimed tasks were not tagged: ")
				assert.Equal(t, 1, countLines(stderr))
				assert.Less(t, time.Since(start), 15*time.Second)
				assert.Empty(t, c.callsOf("unclaim"))
			})
		}
	}
}

func countLines(s string) int {
	n := 0
	for _, r := range s {
		if r == '\n' {
			n++
		}
	}
	return n
}

func TestAgentSendWait_OnlyAStuckTurnCallsBd(t *testing.T) {
	turns := map[string]func() *timeoutWorld{
		"done":    func() *timeoutWorld { return newTimeoutWorld("idle", appClaude, nil) },
		"blocked": func() *timeoutWorld { return newTimeoutWorld("blocked", appClaude, nil) },
		"error":   func() *timeoutWorld { return newTimeoutWorld("error", appClaude, nil) },
	}
	for name, mk := range turns {
		t.Run(name, func(t *testing.T) {
			c := newClaimsWorld(t, "host-a", "host-a")
			c.prepare()
			c.agents("a1")
			c.shim.ReplyFor("list", briefList(heldItem("ut-1.1", "demo.a1")), "", 0)

			code, _, stderr := c.stuckRun(mk(), "wait", "--stuck", "0")

			assert.NotEqual(t, 9, code, stderr)
			assert.Empty(t, c.args())
			assert.EqualValues(t, 0, c.srcCalls.Load())
		})
	}
	t.Run("timeout", func(t *testing.T) {
		c := newClaimsWorld(t, "host-a", "host-a")
		c.prepare()
		c.agents("a1")
		tw := newTimeoutWorld("working", appClaude, e2Screen)

		code, _, stderr := c.stuckRun(tw, "wait", "--for", "300ms", "--stuck", "0")

		assert.NotEqual(t, 9, code, stderr)
		assert.Empty(t, c.args())
	})
}

func TestAgentSendWait_WhereNoClaimCanBeReachedAStuckTurnCallsNothingAndSaysNothing(t *testing.T) {
	setups := map[string]func(t *testing.T) *claimsWorld{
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
		"another host": func(t *testing.T) *claimsWorld {
			c := newClaimsWorld(t, "host-a", "host-b")
			c.prepare()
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
			c.agents("a1")
			tw := newTimeoutWorld("working", appClaude, e3Screen)

			code, stdout, stderr := c.stuckRun(tw, "wait", "--stuck", "100ms")

			assert.Equal(t, 9, code, stderr)
			assert.Equal(t, stuckStdout, stdout)
			assert.Empty(t, stderr)
			assert.Empty(t, c.args())
			if name != "bd missing" {
				assert.EqualValues(t, 0, c.srcCalls.Load())
			}
		})
	}
}

func TestAgentSendWait_ACancelledCommandSkipsTheMarking(t *testing.T) {
	c := newClaimsWorld(t, "host-a", "host-a")
	c.prepare()
	c.agents("a1")
	c.shim.ReplyFor("list", briefList(heldItem("ut-1.1", "demo.a1")), "", 0)
	tw := newTimeoutWorld("working", appClaude, e3Screen)
	ctx, cancel := context.WithCancel(context.Background())
	tw.hook = func(_ context.Context, args []string) ([]byte, bool, error) {
		if cmd, _ := commandOf(args); cmd == "capture" {
			cancel()
		}
		return nil, false, nil
	}

	_, _, stderr := c.runIn(ctx, tw, "wait", "--stuck", "100ms")

	assert.NotContains(t, stderr, "tagged")
	assert.Empty(t, c.args())
	require.Error(t, ctx.Err())
}
