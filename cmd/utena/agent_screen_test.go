package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/rex"
	"github.com/eleonorayaya/utena/internal/workspace"
)

func screenWorld(state string) (*world, *workspace.FakeFiles, string) {
	w := newWorld()
	w.blocks = blocksOf("shell", "block:sh", "a1", "block:a1")
	w.screen = "Allow bash? (y/n)\n"
	switch state {
	case "blocked":
		w.statuses["block:a1"] = statusReply(recordJSON("", "blocked", "permission", "Allow bash?"))
	case "none":
		w.statuses["block:a1"] = statusReply()
	default:
		w.statuses["block:a1"] = statusReply(recordJSON("", state, "", ""))
	}
	return w, nil, state
}

func TestAgentLog_PrintsTheScreenAndTypesNothing(t *testing.T) {
	t.Parallel()
	for _, kind := range agentKinds {
		w, _, _ := screenWorld("idle")
		files := recordFiles(map[string]string{"a1": recordOf(kind)})

		code, stdout, stderr, runner := runLifecycle(t, w, files, "agent", "log", "demo.a1")

		assert.Equal(t, 0, code, kind+": "+stderr)
		assert.Equal(t, "Allow bash? (y/n)\n", stdout, kind)
		assert.Empty(t, stderr, kind)
		assert.Empty(t, w.sent(), kind)
		assert.Len(t, callsOf(runner, "capture"), 1, kind)
	}
}

func TestAgentLog_ReachesRexThroughTheWorkspacesHost(t *testing.T) {
	t.Parallel()
	w, _, _ := screenWorld("idle")
	files := recordFiles(map[string]string{"a1": recordOf("claude")})

	code, _, stderr, runner := runLifecycleRemote(t, w, files, "agent", "log", "demo.a1")

	require.Equal(t, 0, code, stderr)
	for _, call := range runner.Calls() {
		assert.Equal(t, []string{"-S", "unix:///x/r.sock"}, call[1:3], call)
	}
}

func TestAgentLog_FailuresExitWithTheirCodes(t *testing.T) {
	t.Parallel()
	for _, sub := range [][]string{{"agent", "log", "demo.zz"}} {
		w, _, _ := screenWorld("blocked")
		code, stdout, stderr, runner := runLifecycle(t, w, recordFiles(map[string]string{"a1": recordOf("claude")}), sub...)
		assert.Equal(t, 3, code, sub)
		assert.Empty(t, stdout)
		assert.Equal(t, "utena: records: zz is not an agent of demo\n", stderr, sub)
		assert.Empty(t, callsOf(runner, "capture"), sub)
		assert.Empty(t, w.sent(), sub)

	}
	for _, sub := range [][]string{{"agent", "log", "demo.a1"}} {
		w := newWorld() // the pane is not running
		code, _, stderr, _ := runLifecycle(t, w, recordFiles(map[string]string{"a1": recordOf("claude")}), sub...)
		assert.Equal(t, 3, code, sub)
		assert.Equal(t, "utena: panes: a1 is not running\n", stderr, sub)
		assert.Empty(t, w.sent(), sub)
	}
}

func TestAgentLog_BadCommandLinesExitTwoWithoutCallingRex(t *testing.T) {
	t.Parallel()
	tests := [][]string{
		{"agent", "log"},
		{"agent", "log", "demo"},
		{"agent", "log", "Bad.a1"},
		{"agent", "log", "demo.a1", "extra"},
		{"agent", "log", "demo.a1", "--json"},
	}
	for _, args := range tests {
		w, _, _ := screenWorld("blocked")
		code, stdout, stderr, runner := runLifecycle(t, w, recordFiles(map[string]string{"a1": recordOf("claude")}), args...)
		assert.Equal(t, 2, code, "%q: %s", args, stderr)
		assert.Empty(t, stdout, args)
		assert.NotEmpty(t, stderr, args)
		assert.Empty(t, runner.Calls(), args)
	}
}

func TestPane_IsAStubThatExitsTwoNamingTheReplacement(t *testing.T) {
	t.Parallel()
	want := "utena: pane was removed; read an agent's screen with agent log WS.NAME and answer a blocked agent with agent send WS.NAME TEXT\n"
	for _, args := range [][]string{
		{"pane"},
		{"pane", "capture", "-w", "demo", "-b", "a1"},
		{"pane", "send", "-w", "demo", "-S", "h", "-b", "a1", "yes"},
		{"pane", "run", "-w", "demo", "--label", "x", "--", "sh"},
		{"pane", "ls", "--json"},
		{"pane", "rm", "--help"},
	} {
		runner := &rex.FakeRunner{}
		code, stdout, stderr := runApp(t.Context(), testEnv(), runner, &workspace.FakeFiles{}, args...)

		assert.Equal(t, 2, code, args)
		assert.Empty(t, stdout, args)
		assert.Equal(t, want, stderr, args)
		assert.Empty(t, runner.Calls(), args)
	}
}

func TestPane_IsHiddenFromHelp(t *testing.T) {
	t.Parallel()
	code, stdout, stderr := runWithEnv(t, envWith(t, nil), "--help")
	require.Equal(t, 0, code, stderr)
	assert.NotContains(t, stdout, "  pane ")
	assert.Contains(t, stdout, "agent")
}
