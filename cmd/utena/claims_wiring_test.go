package main

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func (c *claimsWorld) throughTheSource(dial func() error) (workSource, *atomic.Int32) {
	var dials atomic.Int32
	env := c.env
	env.userHomeDir = func() (string, error) { return c.t.TempDir(), nil }
	env.lookPath = func(string) (string, error) { return c.shim.Path(), nil }
	env.dial = func(_ context.Context, _ string) error {
		dials.Add(1)
		if dial != nil {
			return dial()
		}
		return nil
	}
	return newWorkSource(env, []string{"PATH=" + os.Getenv("PATH")}), &dials
}

func TestClaims_ThroughTheProductionSourceAgentLsShowsAClaimAndWorkspaceRmCallsTheHook(t *testing.T) {
	c := newClaimsWorld(t, "host-a", "host-a")
	c.prepare()
	c.agents("a1")
	c.givePieces("ut-pj")
	src, dials := c.throughTheSource(nil)
	c.src = src
	c.shim.ReplyWhen([]string{"list", "--status", "in_progress"}, briefList(heldItem("ut-pj.1", "demo.a1")), "", 0)
	c.shim.ReplyWhen([]string{"list", "-l", "ready-to-merge"}, "[]", "", 0)

	code, stdout, stderr := c.run(plainRunner(), "agent", "ls", "-w", "demo")
	assert.Equal(t, 0, code, stderr)
	assert.Equal(t, "a1\tclaude\tstopped\tut-pj.1\n", stdout)

	code, _, stderr = c.run(rmFake{}.runner(), "workspace", "rm", "demo")
	assert.Equal(t, 0, code, stderr)
	assert.Contains(t, c.callsOf("unclaim"), c.unclaim("demo.a1", "ut-pj.1"))
	assert.EqualValues(t, 0, dials.Load(), "a prepared directory is never probed")
	for _, call := range c.args() {
		assert.NotContains(t, call, "init")
	}
}

func TestClaims_AnUnpreparedDirectoryIsNeverInitialisedProbedOrCreatedEvenWithAListener(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = ln.Close() })
	c := newClaimsWorld(t, "host-a", "host-a")
	missing := filepath.Join(t.TempDir(), "never")
	c.setWork(map[string]any{"dir": missing, "shared_dir": c.work.SharedDir, "port": ln.Addr().(*net.TCPAddr).Port})
	c.agents("a1")
	c.givePieces("ut-pj")
	src, dials := c.throughTheSource(dialTCPTo(ln))
	c.src = src

	code, stdout, stderr := c.run(plainRunner(), "agent", "ls", "-w", "demo")
	assert.Equal(t, 0, code, stderr)
	assert.Equal(t, "a1\tclaude\tstopped\t-\n", stdout)
	code, _, stderr = c.run(rmFake{}.runner(), "workspace", "rm", "demo")
	assert.Equal(t, 0, code, stderr)

	assert.Empty(t, c.args())
	assert.EqualValues(t, 0, dials.Load())
	assert.NoDirExists(t, missing)
	assert.Empty(t, c.piecesLeft())
}

func dialTCPTo(ln net.Listener) func() error {
	return func() error {
		conn, err := net.Dial("tcp", ln.Addr().String())
		if err != nil {
			return err
		}
		return conn.Close()
	}
}

func TestClaims_AConfigWithNoDirAndNoHomeCountsAsNotPrepared(t *testing.T) {
	c := newClaimsWorld(t, "host-a", "host-a")
	c.agents("a1")
	env := c.env
	env.userHomeDir = nil
	hook := &claimHook{record: c.client, source: c.src, lookup: hostLookup{env: env}, env: env}

	held, mark, err := hook.AgentClaims(context.Background(), "demo", []string{"a1"})

	require.NoError(t, err)
	assert.Equal(t, "-", mark)
	assert.Empty(t, held)
	env.userHomeDir = func() (string, error) { return "", os.ErrNotExist }
	hook.env = env
	_, mark, err = hook.AgentClaims(context.Background(), "demo", []string{"a1"})
	require.NoError(t, err)
	assert.Equal(t, "-", mark)
	assert.EqualValues(t, 0, c.srcCalls.Load())
}

func TestClaims_ADirSetWithNoHomeFunctionIsJudgedByThatDirectoryAlone(t *testing.T) {
	c := newClaimsWorld(t, "host-a", "host-a")
	c.prepare()
	c.agents("a1")
	c.shim.ReplyFor("list", briefList(heldItem("ut-1.1", "demo.a1")), "", 0)
	env := c.env
	env.userHomeDir = nil
	hook := &claimHook{record: c.client, source: c.src, lookup: hostLookup{env: env}, env: env}

	held, mark, err := hook.AgentClaims(context.Background(), "demo", []string{"a1"})

	require.NoError(t, err)
	assert.Equal(t, "", mark)
	assert.Equal(t, []string{"ut-1.1"}, held["a1"])
}
