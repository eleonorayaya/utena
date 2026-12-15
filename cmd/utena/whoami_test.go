package main

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/exitcode"
)

func TestWhoami_APersonSeesPersonAndName(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.client = p.client.AsUser("ann")

	code, stdout, stderr := p.run("whoami")

	require.Equal(t, 0, code, stderr)
	assert.Equal(t, "person:ann\n", stdout)
}

func TestWhoami_JSONHasThePrincipal(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.client = p.client.AsUser("ann")

	code, stdout, stderr := p.run("whoami", "--json")

	require.Equal(t, 0, code, stderr)
	assert.JSONEq(t, `{"principal":"person:ann"}`, stdout)
}

func TestWhoami_AnAgentSeesWorkspaceDotName(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.withAgent("ws", "impl")

	code, stdout, stderr := p.runAs("ws", "impl", "whoami")

	require.Equal(t, 0, code, stderr)
	assert.Equal(t, "ws.impl\n", stdout)
}

func TestWhoami_HalfASessionIdentityIsBadUsage(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.env = withEnv(p.env, map[string]string{envWorkspace: "ws"})

	code, stdout, stderr := p.run("whoami")

	assert.Equal(t, exitcode.Usage, code)
	assert.Empty(t, stdout)
	assert.Contains(t, stderr, "utena: whoami:")
}

func TestWhoami_AnUnreachableServerExitsFour(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.client = newTestClient("http://127.0.0.1:1", time.Second)

	code, _, _ := p.run("whoami")

	assert.Equal(t, exitcode.Other, code)
}

func TestWhoami_AnArgumentIsBadUsage(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")

	code, _, _ := p.run("whoami", "extra")

	assert.Equal(t, exitcode.Usage, code)
}
