package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/rex"
	"github.com/eleonorayaya/utena/internal/workspace"
)

func TestAddress_LegacyDashWWithANameIsWSDotNameAndWarns(t *testing.T) {
	t.Parallel()
	// Each command stops early on a host with no session for demo, after its operands are read,
	// so the old and the new spelling must end the same way.
	tests := map[string]struct {
		newForm, oldForm []string
		warning          string
	}{
		"new":    {[]string{"agent", "new", "demo.a1"}, []string{"agent", "new", "-w", "demo", "a1"}, "utena: -w WS NAME is now WS.NAME\n"},
		"send":   {[]string{"agent", "send", "demo.a1", "go"}, []string{"agent", "send", "-w", "demo", "a1", "go"}, "utena: -w WS NAME is now WS.NAME\n"},
		"wait":   {[]string{"agent", "wait", "demo.a1"}, []string{"agent", "wait", "-w", "demo", "a1"}, "utena: -w WS NAME is now WS.NAME\n"},
		"stop":   {[]string{"agent", "stop", "demo.a1"}, []string{"agent", "stop", "-w", "demo", "a1"}, "utena: -w WS NAME is now WS.NAME\n"},
		"resume": {[]string{"agent", "resume", "demo.a1"}, []string{"agent", "resume", "-w", "demo", "a1"}, "utena: -w WS NAME is now WS.NAME\n"},
		"rm":     {[]string{"agent", "rm", "demo.a1"}, []string{"agent", "rm", "-w", "demo", "a1"}, "utena: -w WS NAME is now WS.NAME\n"},
		"park":   {[]string{"agent", "park", "demo.a1", "go", "--", "--state", "ready"}, []string{"agent", "park", "-w", "demo", "a1", "go", "--", "--state", "ready"}, "utena: -w WS NAME is now WS.NAME\n"},
		"ls":     {[]string{"agent", "ls", "demo"}, []string{"agent", "ls", "-w", "demo"}, "utena: -w WS is now the operand WS\n"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			files := func() *workspace.FakeFiles { return recordFiles(map[string]string{"a1": recordOf("claude")}) }
			boot := func() *world {
				w := newWorld()
				w.sessions = `{"sessions":[{"session_id":"s0","label":"boot"}]}`
				return w
			}
			newCode, _, newErr, _ := runLifecycle(t, boot(), files(), tc.newForm...)
			oldCode, _, oldErr, _ := runLifecycle(t, boot(), files(), tc.oldForm...)

			assert.Equal(t, newCode, oldCode)
			assert.Equal(t, tc.warning+newErr, oldErr)
			assert.NotContains(t, newErr, "-w")
		})
	}
}

func TestAddress_LegacyDashWWithAWorkspaceIsTheOperandAndWarns(t *testing.T) {
	t.Parallel()
	runner := stepFake{ls: withNames("demo")}.runner()

	code, _, stderr := runWorkspaceCLI(t, runner, "checkout", "-w", "demo", "/a/r")

	assert.Equal(t, 0, code, stderr)
	assert.Equal(t, "utena: -w WS is now the operand WS\n", stderr)
}

func TestAddress_DashSNamingTheWorkspacesHostIsIgnoredWithAWarning(t *testing.T) {
	t.Parallel()
	runner := startFake{}.runner()

	code, stdout, stderr := runWorkspaceCLIAt(t, "h", "sock", runner, "start", "-S", "sock", "demo")

	assert.Equal(t, 0, code, stderr)
	assert.Equal(t, "demo\n", stdout)
	assert.Equal(t, "utena: -S is no longer needed: the utena server knows each workspace's host\n", stderr)
	for _, call := range runner.Calls() {
		assert.Equal(t, []string{"-S", "unix:///x/r.sock"}, call[1:3], call)
	}
}

func TestAddress_DashSNamingAnotherHostExitsTwoAndCallsNothing(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{{"start", "-S", "host-b", "demo"}, {"stop", "-S", "host-b", "demo"}, {"rm", "-S", "host-b", "demo"}, {"checkout", "-S", "host-b", "demo", "/a/r"}} {
		runner := startFake{}.runner()

		code, stdout, stderr := runWorkspaceCLIAt(t, "h", "host-a", runner, args...)

		assert.Equal(t, 2, code, args)
		assert.Empty(t, stdout, args)
		assert.Equal(t, "utena: workspace demo is on host-a\n", stderr, args)
		assert.Empty(t, runner.Calls(), args)
	}
}

func TestAddress_AgentDashSNamingAnotherHostExitsTwo(t *testing.T) {
	t.Parallel()
	for _, sub := range []string{"ls", "stop", "rm"} {
		target := "demo.a1"
		if sub == "ls" {
			target = "demo"
		}
		code, stdout, stderr, runner := runLifecycleRemote(t, newWorld(), recordFiles(map[string]string{"a1": recordOf("claude")}), "agent", sub, "-S", "elsewhere", target)

		assert.Equal(t, 2, code, sub)
		assert.Empty(t, stdout, sub)
		assert.Equal(t, "utena: workspace demo is on sock\n", stderr, sub)
		assert.Empty(t, runner.Calls(), sub)
	}
}

func TestAddress_WorkspaceNewTakesHostAndTheOldDashSWarns(t *testing.T) {
	t.Parallel()

	code, _, stderr := runWorkspaceCLI(t, stepFake{}.runner(), "new", "--host", "sock", "demo")
	assert.Equal(t, 0, code, stderr)
	assert.Empty(t, stderr)

	code, _, stderr = runWorkspaceCLI(t, stepFake{}.runner(), "new", "-S", "sock", "demo")
	assert.Equal(t, 0, code, stderr)
	assert.Equal(t, "utena: -S is now --host\n", stderr)

	code, _, stderr = runWorkspaceCLI(t, stepFake{}.runner(), "new", "-S", "sock", "--host", "sock", "demo")
	assert.Equal(t, 2, code)
	assert.Contains(t, stderr, "give only --host")
}

func TestAddress_WorkspaceLsTakesHostAndTheOldDashSWarns(t *testing.T) {
	t.Parallel()
	rw := lsWorld(t)

	code, stdout, stderr := lsIn(t, rw, lsRunner(map[string]string{"hostA": `{"sessions":[]}`}), "-S", "host-a")

	assert.Equal(t, 0, code, stderr)
	assert.Equal(t, "utena: -S is now --host\n", stderr)
	assert.Contains(t, stdout, "alpha")
	assert.NotContains(t, stdout, "beta")
}

func TestAddress_WorkspaceNewWithARepoCreatesThenChecksOut(t *testing.T) {
	t.Parallel()
	runner := stepFake{ls: withNames("demo")}.runner()

	code, stdout, stderr := runWorkspaceCLI(t, runner, "new", "--host", "sock", "demo", "https://h/o/r.git", "--branch", "x", "--base", "dev")

	require.Equal(t, 0, code, stderr)
	assert.Equal(t, 2, len(callsOf(runner, "run")), "one step to make the directory, one to check out")
	assert.Contains(t, stdout, "demo")
}

func TestAddress_WorkspaceNewBranchOrBaseWithoutARepoExitsTwo(t *testing.T) {
	t.Parallel()
	for _, flag := range []string{"--branch", "--base"} {
		runner := stepFake{}.runner()

		code, _, stderr := runWorkspaceCLI(t, runner, "new", flag, "x", "demo")

		assert.Equal(t, 2, code, flag)
		assert.Contains(t, stderr, flag, flag)
		assert.Empty(t, runner.Calls(), flag)
	}
}

func TestAddress_WorkspaceCpIgnoresTheOldServerFlagsWithAWarning(t *testing.T) {
	t.Parallel()
	runner := &rex.FakeRunner{}

	code, _, stderr := runCp(t, runner, &workspace.FakeFiles{Entries: []string{"a.md"}}, "--src-server", "host-b", "--dst-server", "host-b", "ws1:a.md", "ws2:")

	assert.Equal(t, 0, code, stderr)
	assert.Equal(t, "utena: --src-server is no longer needed and is ignored: the utena server knows each workspace's host\nutena: --dst-server is no longer needed and is ignored: the utena server knows each workspace's host\n", stderr)
	for _, call := range runner.Calls() {
		assert.NotContains(t, call, "-S", "both workspaces are on this machine's host")
	}
}

func TestAddress_WorkCommandsIgnoreTheSessionsOwnIdentityFlagsWithAWarning(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.withAgent("ws", "impl")
	p.shim.Reply("[]", "", 0)

	code, _, stderr := p.runAs("ws", "impl", "work", "ls", "--assignee", "me", "-w", "ws", "--as", "impl")

	assert.Equal(t, 0, code, stderr)
	assert.Equal(t, "utena: -w and --as are no longer needed: you act as ws.impl from UTENA_WORKSPACE and UTENA_AGENT\n", stderr)
}

func TestAddress_WorkCommandsRefuseIdentityFlagsThatNameSomeoneElse(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		ws, agent string
		flags     []string
		want      string
	}{
		"another agent":     {"ws", "impl", []string{"-w", "ws", "--as", "rev"}, "set UTENA_WORKSPACE=ws and UTENA_AGENT=rev"},
		"the person asks":   {"", "", []string{"-w", "ws", "--as", "impl"}, "names another identity than this session's (the person)"},
		"-w without --as":   {"ws", "impl", []string{"-w", "ws"}, "go together"},
		"--as without -w":   {"ws", "impl", []string{"--as", "impl"}, "go together"},
		"another workspace": {"ws", "impl", []string{"-w", "other", "--as", "impl"}, "set UTENA_WORKSPACE=other"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := newProjectWorld(t, "host-a")
			p.withAgent("ws", "impl")
			args := append([]string{"work", "ls"}, tc.flags...)

			var code int
			var stdout, stderr string
			if tc.ws == "" {
				code, stdout, stderr = p.run(args...)
			} else {
				code, stdout, stderr = p.runAs(tc.ws, tc.agent, args...)
			}

			assert.Equal(t, 2, code, stderr)
			assert.Empty(t, stdout)
			assert.Contains(t, stderr, tc.want)
			assert.Empty(t, p.args())
		})
	}
}
