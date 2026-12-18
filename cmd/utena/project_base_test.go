package main

import (
	"bytes"
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/testsupport"
	"github.com/eleonorayaya/utena/internal/workspace"
)

func TestProjectBase_NewAndEditSetItAndLsShowsIt(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")

	code, _, stderr := p.run("project", "new", "alpha", "--base", "next", "--repo", "api")
	assert.Equal(t, 0, code, stderr)
	code, _, stderr = p.run("project", "new", "tools")
	assert.Equal(t, 0, code, stderr)
	code, _, stderr = p.run("project", "edit", "tools", "--base", "dev")
	assert.Equal(t, 0, code, stderr)
	p.reply(countReply, itemsReply, noneReply)

	_, stdout, _ := p.run("project", "ls")
	assert.Contains(t, stdout, "BASE")
	assert.Regexp(t, `alpha .*api\s+next`, stdout)
	assert.Regexp(t, `tools .*-\s+dev`, stdout)

	code, _, stderr = p.run("project", "edit", "tools", "--base", "")
	assert.Equal(t, 0, code, stderr)
	list, err := p.client.ListProjects(context.Background(), "host-a")
	require.NoError(t, err)
	assert.Equal(t, "next", list[0].Base)
	assert.Empty(t, list[1].Base)
}

func TestProjectBase_RefusesABadBaseAndAnEditWithNothingToChange(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.add("host-a", "alpha")

	code, _, stderr := p.run("project", "new", "beta", "--base", "a..b")
	assert.NotEqual(t, 0, code)
	assert.Contains(t, stderr, "BASE")
	code, _, _ = p.run("project", "edit", "alpha", "--base", "x y")
	assert.NotEqual(t, 0, code)
	code, _, _ = p.run("project", "edit", "alpha")
	assert.NotEqual(t, 0, code)
	code, _, _ = p.run("project", "edit", "nope", "--base", "next")
	assert.NotEqual(t, 0, code)
}

func TestProjectBase_CheckoutWithoutBaseUsesTheProjectsAndAFlagWins(t *testing.T) {
	t.Parallel()
	rw := newUtenaWorldWork(t, "host-a", testsupport.WorkOptions{}, "demo")
	rw.utena.AddRepo(t, "api", "/r/api")
	rw.utena.AddRepo(t, "web", "/r/web")
	_, err := rw.client.AddProject(context.Background(), "host-a", "alpha", "", "next", []string{"api"})
	require.NoError(t, err)
	checkout := func(args ...string) string {
		runner := stepFake{ls: withNames("demo")}.runner()
		var out, errb bytes.Buffer
		svc := testServicesOn(runner, &workspace.FakeFiles{}, rw.client)
		code := runWithEnvironment(context.Background(), append([]string{"workspace", "checkout"}, args...), &out, &errb, svc, rw.env)
		require.Equal(t, 0, code, errb.String())
		call := rexCall(t, runner)
		return call[len(call)-1]
	}

	assert.Equal(t, "next", checkout("demo", "api"))
	assert.Equal(t, "dev", checkout("demo", "api", "--base", "dev"))
	assert.Equal(t, "", checkout("demo", "web"), "a repo no project with a base uses has the repo default")
}
