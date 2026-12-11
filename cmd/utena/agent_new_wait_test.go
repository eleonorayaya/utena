package main

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/workspace"
)

func newWaitWorld(state, kind, msg string) *world {
	w := newWorld()
	w.status = statusReply(recordJSON("", state, kind, msg))
	return w
}

func runNew(t *testing.T, w *world, push [][]byte, args ...string) (int, string, string) {
	t.Helper()
	rw := newUtenaWorld(t, "", "demo")
	runner := w.runner()
	if len(push) > 0 {
		pushAfterStatusRead(w, runner, push...)
	}
	return runWithUtena(t, rw, runner, &workspace.FakeFiles{}, longLimit, append([]string{"agent", "new"}, args...)...)
}

func TestAgentNew_WithAPromptWaitsForTheTurnAndPrintsTheStateNotTheName(t *testing.T) {
	t.Parallel()

	code, stdout, stderr := runNew(t, newWaitWorld("working", "", ""), [][]byte{statusEvent(paneID, "", "done", "", "")}, "demo.agent1", "go")
	equal(t, 0, code, stderr)
	equal(t, "done\n", stdout)
}

func TestAgentNew_AnIdleReadyAgentIsFollowedOnceItsTurnStarts(t *testing.T) {
	t.Parallel()

	code, stdout, stderr := runNew(t, newWaitWorld("idle", "", ""), [][]byte{statusEvent(paneID, "", "working", "", ""), statusEvent(paneID, "", "idle", "", "")}, "demo.agent1", "go")
	equal(t, 0, code, stderr)
	equal(t, "idle\n", stdout)
}

func TestAgentNew_ABlockedTurnExitsSixWithTheHintAndLeavesTheAgentRunning(t *testing.T) {
	t.Parallel()

	w := newWaitWorld("blocked", "permission", "Allow?")
	code, stdout, stderr := runNew(t, w, nil, "demo.agent1", "go")
	equal(t, 6, code, stderr)
	equal(t, "blocked\nkind: permission\nmsg: Allow?\n", stdout)
	equal(t, "utena: agent new: agent1 is blocked (permission): read its screen (utena agent log demo.agent1), then answer it with utena agent send demo.agent1 TEXT\n", stderr)
}

func TestAgentNew_AnErrorTurnExitsSeven(t *testing.T) {
	t.Parallel()

	code, stdout, stderr := runNew(t, newWaitWorld("error", "", "boom"), nil, "demo.agent1", "go")
	equal(t, 7, code, stderr)
	equal(t, "error\nmsg: boom\n", stdout)
}

func TestAgentNew_TimeoutCoversTheTurn(t *testing.T) {
	t.Parallel()

	code, stdout, stderr := runNew(t, newWaitWorld("working", "", ""), nil, "--timeout", "300ms", "--stuck", "0", "demo.agent1", "go")
	equal(t, 5, code, stderr)
	equal(t, "timeout\nmsg: no end of turn within 300ms\n", stdout)
}

func TestAgentNew_StuckEndsTheWaitWithExitFive(t *testing.T) {
	t.Parallel()

	tw := newTimeoutWorld("working", appClaude, e3Screen)
	rw := newUtenaWorld(t, "", "demo")
	code, stdout, stderr := runWithUtena(t, rw, tw.runner, &workspace.FakeFiles{}, longLimit, "agent", "new", "--stuck", "100ms", "demo.agent1", "go")
	equal(t, 5, code, stderr)
	equal(t, "stuck\nmsg: no progress on the pane for 100ms\n", stdout)
}

func TestAgentNew_NoPromptOrNoWaitPrintsTheNameAtOnce(t *testing.T) {
	t.Parallel()

	for _, args := range [][]string{{"demo.agent1"}, {"--no-wait", "demo.agent1", "go"}} {
		code, stdout, stderr := runNew(t, newWaitWorld("working", "", ""), nil, args...)
		equal(t, 0, code, stderr)
		equal(t, "agent1\n", stdout)
	}
}

func TestAgentNew_TimeoutNeedsAPromptToWaitFor(t *testing.T) {
	t.Parallel()

	for _, args := range [][]string{{"--timeout", "1s", "demo.agent1"}, {"--timeout", "1s", "--no-wait", "demo.agent1", "go"}, {"--timeout", "0", "demo.agent1", "go"}} {
		w := newWaitWorld("working", "", "")
		code, stdout, stderr := runNew(t, w, nil, args...)
		equal(t, 2, code, stderr)
		equal(t, "", stdout)
		require.Empty(t, w.runner().Calls())
	}
}
