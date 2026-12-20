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

func sendWith(t *testing.T, runner *rex.FakeRunner, caller string, args ...string) (int, string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), testsupport.PatientTimeout)
	defer cancel()
	var stdout, stderr bytes.Buffer
	client := rex.NewClient(runner)
	ws := workspace.NewService(client, &workspace.FakeFiles{}, workspace.FixedSuffix("t0"), longLimit, sendRoster(), testLocal())
	ws.Caller = caller
	code := runWithStuck(ctx, append([]string{"agent", "send"}, args...), &stdout, &stderr, services{workspace: ws, rex: client}, testEnv())
	return code, stderr.String()
}

func sendAs(t *testing.T, runner *rex.FakeRunner, caller string, args ...string) {
	t.Helper()
	if code, stderr := sendWith(t, runner, caller, args...); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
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
	code, stderr := sendWith(t, runner, "demo.lead", "demo.a1", "go")

	equal(t, 7, code, stderr)
	equal(t, []string{"register demo|a1|demo.lead|t0", "send", "end demo|a1|t0|done"}, turnCalls(runner))
}

func TestAgentSend_BlockedTurnReleasesTheLeaseWithoutMarkingIt(t *testing.T) {
	t.Parallel()

	w := agentWorld("idle", "", "")
	w.onKey = workingThen("blocked")
	runner := w.runner()
	code, stderr := sendWith(t, runner, "demo.lead", "demo.a1", "go")

	equal(t, 6, code, stderr)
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
	tests := []struct {
		name    string
		env     environment
		user    string
		want    string
		wantErr bool
	}{
		{"an agent", env(envWorkspace, "demo", envAgent, "lead"), "ann", "demo.lead", false},
		{"a person", env(), "ann", "person:ann", false},
		{"a person of unknown name", env(), "", "", false},
		{"only the workspace", env(envWorkspace, "demo"), "ann", "", true},
		{"only the agent", env(envAgent, "lead"), "ann", "", true},
		{"a name that does not match", env(envWorkspace, "de mo", envAgent, "lead"), "ann", "", true},
	}
	for _, tc := range tests {
		got, err := callerPrincipal(tc.env, tc.user)
		equal(t, tc.want, got, tc.name)
		equal(t, tc.wantErr, err != nil, tc.name)
	}
}

func newAs(t *testing.T, w *world, caller string, push [][]byte, args ...string) (int, *rex.FakeRunner) {
	t.Helper()
	runner := w.runner()
	if len(push) > 0 {
		pushAfterStatusRead(w, runner, push...)
	}
	code, _ := newWith(t, runner, caller, args...)
	return code, runner
}

func newWith(t *testing.T, runner *rex.FakeRunner, caller string, args ...string) (int, string) {
	t.Helper()
	rw := newUtenaWorld(t, "", "demo")
	ctx, cancel := context.WithTimeout(context.Background(), testsupport.PatientTimeout)
	defer cancel()
	var stdout, stderr bytes.Buffer
	client := rex.NewClient(runner)
	ws := workspace.NewService(client, &workspace.FakeFiles{}, workspace.FixedSuffix("t0"), longLimit, rw.client, testLocal())
	ws.Caller = caller
	code := runWithStuck(ctx, append([]string{"agent", "new"}, args...), &stdout, &stderr, services{workspace: ws, rex: client, utena: rw.client}, rw.env)
	return code, stderr.String()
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

// failing makes every call that runs script fail, and every other call go on as before.
func failing(runner *rex.FakeRunner, fails func(args []string) bool) {
	inner := runner.OnRun
	runner.OnRun = func(args []string) ([]byte, error) {
		if fails(args) {
			return nil, &rex.ExitError{Status: 1, Stderr: "boom\n"}
		}
		return inner(args)
	}
}

func isRegister(args []string) bool { return slices.Contains(args, workspace.RegisterScript) }

func TestAgentSend_RegisterFailingFailsTheCallBeforeAnythingIsTyped(t *testing.T) {
	t.Parallel()

	w := agentWorld("idle", "", "")
	runner := w.runner()
	failing(runner, isRegister)

	code, stderr := sendWith(t, runner, "demo.lead", "demo.a1", "go")

	equal(t, 4, code, stderr)
	equal(t, []string{"register demo|a1|demo.lead|t0"}, turnCalls(runner))
	equal(t, 0, len(callsOf(runner, "send-key")))
}

func TestAgentNew_RegisterFailingFailsTheCallBeforeThePaneStartsAndUndoesTheRecord(t *testing.T) {
	t.Parallel()

	w := newWaitWorld("working", "", "")
	runner := w.runner()
	failing(runner, isRegister)

	code, _ := newWith(t, runner, "demo.lead", "demo.agent1", "go")

	equal(t, 4, code)
	equal(t, 0, len(paneRun(runner)))
	equal(t, true, slices.Contains(w.operations(), "script:delete"))
}

func TestAgentNew_APaneThatFailsToStartReleasesTheLease(t *testing.T) {
	t.Parallel()

	w := newWaitWorld("working", "", "")
	runner := w.runner()
	failing(runner, func(args []string) bool {
		cmd, _ := commandOf(args)
		return cmd == "run" && !slices.Contains(args, "--wait")
	})

	code, _ := newWith(t, runner, "demo.lead", "demo.agent1", "go")

	equal(t, 4, code)
	equal(t, []string{"register demo|agent1|demo.lead|t0", "end demo|agent1|t0|"}, turnCalls(runner))
}

func TestAgentSend_AStuckPollRefreshesTheLease(t *testing.T) {
	t.Parallel()

	w := agentWorld("idle", "", "")
	w.screen = "same screen"
	w.onKey = func(w *world, _ string) { w.proc.Push(statusEvent(paneID, "", "working", "", "")) }
	runner := w.runner()

	code, stderr := sendWith(t, runner, "demo.lead", "--stuck", "50ms", "demo.a1", "go")

	equal(t, 5, code, stderr)
	calls := turnCalls(runner)
	equal(t, "register demo|a1|demo.lead|t0", calls[0])
	if !slices.Contains(calls[1:], "register demo|a1||t0") {
		t.Errorf("no refresh of the lease in %q", calls)
	}
	equal(t, "end demo|a1|t0|", calls[len(calls)-1])
}

func TestAgentNewAndSend_AHalfSetIdentityFailsBeforeAnyRexCall(t *testing.T) {
	t.Parallel()

	for _, set := range []string{envWorkspace, envAgent} {
		for _, args := range [][]string{{"new", "demo.agent1", "go"}, {"send", "demo.a1", "go"}} {
			env := testEnv()
			env.lookup = func(name string) (string, bool) {
				if name == set {
					return "demo", true
				}
				return "", false
			}
			runner := agentWorld("idle", "", "").runner()
			ctx, cancel := context.WithTimeout(context.Background(), testsupport.PatientTimeout)
			var stdout, stderr bytes.Buffer
			client := rex.NewClient(runner)
			svc := services{workspace: workspace.NewService(client, &workspace.FakeFiles{}, workspace.FixedSuffix("t0"), longLimit, sendRoster(), testLocal()), rex: client}
			code := runWithStuck(ctx, append([]string{"agent"}, args...), &stdout, &stderr, svc, env)
			cancel()

			if code == 0 || !strings.Contains(stderr.String(), "go together") || len(runner.Calls()) != 0 {
				t.Errorf("agent %s with only %s: exit %d, stderr %q, calls %q", args[0], set, code, stderr.String(), runner.Calls())
			}
		}
	}
}
