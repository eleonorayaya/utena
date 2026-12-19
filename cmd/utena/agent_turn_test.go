package main

import (
	"bytes"
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/eleonorayaya/utena/internal/rex"
	"github.com/eleonorayaya/utena/internal/testsupport"
	"github.com/eleonorayaya/utena/internal/workspace"
)

// turnCalls is the arguments of each turn-state script the runner was given, as "register ARGS" or "end ARGS", with
// "send" for the text typed, in order.
func turnCalls(runner *rex.FakeRunner) []string {
	var out []string
	for _, call := range runner.Calls() {
		cmd, _ := commandOf(call)
		i := slices.Index(call, "-c")
		switch {
		case cmd == "send":
			out = append(out, "send")
		case i >= 0 && call[i+1] == workspace.RegisterScript:
			out = append(out, "register "+strings.Join(call[i+3:], "|"))
		case i >= 0 && call[i+1] == workspace.EndScript:
			out = append(out, "end "+strings.Join(call[i+3:], "|"))
		}
	}
	return out
}

func sendAs(t *testing.T, runner *rex.FakeRunner, caller string, args ...string) int {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), testsupport.PatientTimeout)
	defer cancel()
	var stdout, stderr bytes.Buffer
	client := rex.NewClient(runner)
	ws := workspace.NewService(client, &workspace.FakeFiles{}, workspace.FixedSuffix("t0"), longLimit, unset(), testLocal())
	ws.Caller = caller
	code := runWithStuck(ctx, append([]string{"agent", "send"}, args...), &stdout, &stderr, services{workspace: ws, rex: client}, testEnv())
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr.String())
	}
	return code
}

func workingThen(state string) func(w *world, _ string) {
	return func(w *world, _ string) {
		w.proc.Push(statusEvent(paneID, "", "working", "", ""), statusEvent(paneID, "", state, "", ""))
	}
}

func TestAgentSend_WaitingCallRegistersThenEndsItsTurnOnce(t *testing.T) {
	t.Parallel()

	w := agentWorld("idle", "", "")
	w.onKey = workingThen("done")
	runner := w.runner()

	sendAs(t, runner, "demo.lead", "demo.a1", "go")

	equal(t, []string{"register demo|a1|demo.lead|t0", "send", "end demo|a1|t0|done"}, turnCalls(runner))
}

func TestAgentSend_TurnEndsWithAnErrorIsMarkedDone(t *testing.T) {
	t.Parallel()

	w := agentWorld("idle", "", "")
	w.onKey = func(w *world, _ string) {
		w.proc.Push(statusEvent(paneID, "", "working", "", ""), statusEvent(paneID, "", "error", "", "boom"))
	}
	runner := w.runner()
	ctx, cancel := context.WithTimeout(context.Background(), testsupport.PatientTimeout)
	defer cancel()
	var stdout, stderr bytes.Buffer
	client := rex.NewClient(runner)
	ws := workspace.NewService(client, &workspace.FakeFiles{}, workspace.FixedSuffix("t0"), longLimit, unset(), testLocal())
	ws.Caller = "demo.lead"
	code := runWithStuck(ctx, []string{"agent", "send", "demo.a1", "go"}, &stdout, &stderr, services{workspace: ws, rex: client}, testEnv())

	equal(t, 7, code, stderr.String())
	equal(t, []string{"register demo|a1|demo.lead|t0", "send", "end demo|a1|t0|done"}, turnCalls(runner))
}

func TestAgentSend_BlockedTurnReleasesTheLeaseWithoutMarkingIt(t *testing.T) {
	t.Parallel()

	w := agentWorld("idle", "", "")
	w.onKey = workingThen("blocked")
	runner := w.runner()
	ctx, cancel := context.WithTimeout(context.Background(), testsupport.PatientTimeout)
	defer cancel()
	var stdout, stderr bytes.Buffer
	client := rex.NewClient(runner)
	ws := workspace.NewService(client, &workspace.FakeFiles{}, workspace.FixedSuffix("t0"), longLimit, unset(), testLocal())
	ws.Caller = "demo.lead"
	code := runWithStuck(ctx, []string{"agent", "send", "demo.a1", "go"}, &stdout, &stderr, services{workspace: ws, rex: client}, testEnv())

	equal(t, 6, code, stderr.String())
	equal(t, []string{"register demo|a1|demo.lead|t0", "send", "end demo|a1|t0|"}, turnCalls(runner))
}

func TestAgentSend_NoWaitWritesTheParentAndTakesNoLease(t *testing.T) {
	t.Parallel()

	w := agentWorld("idle", "", "")
	w.onKey = workingThen("done")
	runner := w.runner()

	sendAs(t, runner, "person:ann", "--no-wait", "demo.a1", "go")

	equal(t, []string{"register demo|a1|person:ann|", "send"}, turnCalls(runner))
}

func TestAgentSend_NoWaitWithoutACallerWritesNothing(t *testing.T) {
	t.Parallel()

	w := agentWorld("idle", "", "")
	w.onKey = workingThen("done")
	runner := w.runner()

	sendAs(t, runner, "", "--no-wait", "demo.a1", "go")

	equal(t, []string{"send"}, turnCalls(runner))
}

func TestCallerPrincipal(t *testing.T) {
	t.Parallel()

	env := func(pairs ...string) environment {
		e := testEnv()
		e.lookup = func(name string) (string, bool) {
			for i := 0; i+1 < len(pairs); i += 2 {
				if pairs[i] == name {
					return pairs[i+1], true
				}
			}
			return "", false
		}
		return e
	}
	equal(t, "demo.lead", callerPrincipal(env(envWorkspace, "demo", envAgent, "lead")))
	equal(t, "", callerPrincipal(env(envWorkspace, "demo")))
}

func newAs(t *testing.T, w *world, caller string, push [][]byte, args ...string) (int, *rex.FakeRunner) {
	t.Helper()
	rw := newUtenaWorld(t, "", "demo")
	runner := w.runner()
	if len(push) > 0 {
		pushAfterStatusRead(w, runner, push...)
	}
	ctx, cancel := context.WithTimeout(context.Background(), testsupport.PatientTimeout)
	defer cancel()
	var stdout, stderr bytes.Buffer
	client := rex.NewClient(runner)
	ws := workspace.NewService(client, &workspace.FakeFiles{}, workspace.FixedSuffix("t0"), longLimit, rw.client, testLocal())
	ws.Caller = caller
	code := runWithStuck(ctx, append([]string{"agent", "new"}, args...), &stdout, &stderr, services{workspace: ws, rex: client, utena: rw.client}, rw.env)
	return code, runner
}

func TestAgentNew_WaitingCallRegistersBeforeThePaneStartsAndEndsItsTurnOnce(t *testing.T) {
	t.Parallel()

	code, runner := newAs(t, newWaitWorld("working", "", ""), "demo.lead", [][]byte{statusEvent(paneID, "", "done", "", "")}, "demo.agent1", "go")

	equal(t, 0, code)
	equal(t, []string{"register demo|agent1|demo.lead|t0", "end demo|agent1|t0|done"}, turnCalls(runner))
	registered := slices.IndexFunc(runner.Calls(), func(c []string) bool { return slices.Contains(c, workspace.RegisterScript) })
	started := slices.IndexFunc(runner.Calls(), func(c []string) bool { return !slices.Contains(c, "--wait") && slices.Contains(c, "run") })
	if registered < 0 || started < 0 || registered > started {
		t.Errorf("register at call %d, pane started at call %d", registered, started)
	}
}

func TestAgentNew_NoWaitWritesTheParentOnly(t *testing.T) {
	t.Parallel()

	code, runner := newAs(t, newWaitWorld("idle", "", ""), "person:ann", nil, "--no-wait", "demo.agent1", "go")

	equal(t, 0, code)
	equal(t, []string{"register demo|agent1|person:ann|"}, turnCalls(runner))
}
