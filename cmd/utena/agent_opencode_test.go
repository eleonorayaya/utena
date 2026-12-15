package main

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/rex"
	"github.com/eleonorayaya/utena/internal/workspace"
)

// An OpenCode agent reports its state to Rex like a Claude one (its plugin writes the Program Status
// sequence), so a send follows it through the same events. recordJSON's app is not looked at.
func sendToOpenCode(t *testing.T, w *world, args []string, events ...[]byte) (int, string, string, *rex.FakeRunner) {
	t.Helper()
	rw := newUtenaWorld(t, "", "demo")
	rw.addAgent("demo", "a1", "opencode", "ses_0123456789abcdef0123456789abcdef")
	runner := w.runner()
	pushAfterStatusRead(w, runner, events...)
	code, stdout, stderr := runWithUtena(t, rw, runner, &workspace.FakeFiles{}, longLimit, append([]string{"agent", "send"}, args...)...)
	return code, stdout, stderr, runner
}

func TestAgentSendOpenCode_TypesThenFollowsTheRexEventsToTheEndOfTheTurn(t *testing.T) {
	t.Parallel()

	w := agentWorld("idle", "", "")
	code, stdout, stderr, runner := sendToOpenCode(t, w, []string{"demo.a1", "go"}, statusEvent(paneID, "", "working", "", ""), statusEvent(paneID, "", "idle", "", ""))
	equal(t, 0, code, stderr)
	equal(t, "idle\n", stdout)
	equal(t, []string{"send:go", "key:enter"}, w.sent())
	require.NotEmpty(t, callsOf(runner, "block"), "the Rex status was read")
}

func TestAgentSendOpenCode_APermissionAskIsBlockedAndTheAnswerIsTypedWithoutEnter(t *testing.T) {
	t.Parallel()

	w := agentWorld("idle", "", "")
	code, stdout, stderr, _ := sendToOpenCode(t, w, []string{"demo.a1", "go"}, statusEvent(paneID, "", "working", "", ""), statusEvent(paneID, "", "blocked", "permission", "bash uname"))
	equal(t, 6, code, stderr)
	equal(t, "blocked\nkind: permission\nmsg: bash uname\ntyped: yes\n", stdout)

	w = agentWorld("blocked", "permission", "bash uname")
	code, stdout, stderr, _ = sendToOpenCode(t, w, []string{"demo.a1", "once"}, statusEvent(paneID, "", "working", "", ""), statusEvent(paneID, "", "idle", "", ""))
	equal(t, 0, code, stderr)
	equal(t, "idle\n", stdout)
	equal(t, []string{"send:once"}, w.sent())
}

func TestAgentSendOpenCode_ARemoteWorkspaceIsNotRefused(t *testing.T) {
	t.Parallel()

	w := agentWorld("idle", "", "")
	rw := newUtenaWorld(t, "h", "demo")
	rw.placeOn("demo", "sock")
	rw.addAgent("demo", "a1", "opencode", "ses_0123456789abcdef0123456789abcdef")
	runner := w.runner()
	pushAfterStatusRead(w, runner, statusEvent(paneID, "", "working", "", ""), statusEvent(paneID, "", "idle", "", ""))
	code, stdout, stderr := runWithUtena(t, rw, runner, &workspace.FakeFiles{}, longLimit, "agent", "send", "demo.a1", "go")
	equal(t, 0, code, stderr)
	equal(t, "idle\n", stdout)
	for _, call := range runner.Calls() {
		equal(t, []string{"--autostart=false", "-S", "unix:///x/r.sock"}, call[:3])
	}
}

func TestAgentSendWait_NoRowTakesTheRexPath(t *testing.T) {
	t.Parallel()

	w := agentWorld("idle", "", "")
	rw := newUtenaWorld(t, "", "demo")
	w.proc.Push(statusEvent(paneID, "", "idle", "", ""))
	runner := w.runner()
	pushAfterStatusRead(w, runner, statusEvent(paneID, "", "working", "", ""), statusEvent(paneID, "", "idle", "", ""))
	code, stdout, stderr := runWithUtena(t, rw, runner, &workspace.FakeFiles{}, longLimit, "agent", "send", "demo.a1", "go")
	equal(t, 0, code, stderr)
	equal(t, "idle\n", stdout)
	require.NotEmpty(t, callsOf(runner, "block"), "the Rex status was read")
}

func TestAgentSendWait_AClaudeRowTakesTheRexPath(t *testing.T) {
	t.Parallel()

	w := agentWorld("idle", "", "")
	rw := newUtenaWorld(t, "", "demo")
	rw.addAgent("demo", "a1", "claude", claudeID)
	runner := w.runner()
	pushAfterStatusRead(w, runner, statusEvent(paneID, "", "working", "", ""), statusEvent(paneID, "", "idle", "", ""))
	code, stdout, stderr := runWithUtena(t, rw, runner, &workspace.FakeFiles{}, longLimit, "agent", "send", "demo.a1", "go")
	equal(t, 0, code, stderr)
	equal(t, "idle\n", stdout)
	require.NotEmpty(t, callsOf(runner, "block"))
}

func TestAgentSendWait_AWorkspaceNotOnTheUtenaServerTakesTheRexPath(t *testing.T) {
	t.Parallel()

	w := agentWorld("idle", "", "")
	rw := newUtenaWorld(t, "")
	runner := w.runner()
	pushAfterStatusRead(w, runner, statusEvent(paneID, "", "working", "", ""), statusEvent(paneID, "", "idle", "", ""))
	code, stdout, stderr := runWithUtena(t, rw, runner, &workspace.FakeFiles{}, longLimit, "agent", "send", "demo.a1", "go")
	equal(t, 0, code, stderr)
	equal(t, "idle\n", stdout)
	require.NotEmpty(t, callsOf(runner, "block"))
}
