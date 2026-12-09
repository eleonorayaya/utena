package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/eleonorayaya/utena/internal/rex"
	"github.com/eleonorayaya/utena/internal/testsupport"
	"github.com/eleonorayaya/utena/internal/workspace"
)

const (
	agentBlocks = `{"blocks":[{"block_id":"block:shell","label":"shell"},{"block_id":"block:pane1","label":"a1"},{"block_id":"block:other","label":"a2"}]}`
	otherPane   = "block:other"
)

type kindRecords struct {
	errorMsg    string
	blockedKind string
	blockedMsg  string
}

var recordsByKind = map[string]kindRecords{
	"claude": {errorMsg: "API Error", blockedKind: "permission", blockedMsg: "Claude needs your permission"},
	"other":  {errorMsg: "", blockedKind: "permission", blockedMsg: "Permission required"},
}

func connected() []byte {
	return []byte(`{"type":"session_event","payload":{"session_id":"session:s1","event":{"type":"client_connected","payload":{"principal":{"pid":1}}}}}`)
}

func closedEvent(block string) []byte {
	return []byte(fmt.Sprintf(`{"type":"session_event","payload":{"session_id":"session:s1","event":{"type":"block_closed","payload":{"block_id":%q}}}}`, block))
}

func exitedEvent(block string) []byte {
	return []byte(fmt.Sprintf(`{"type":"session_event","payload":{"session_id":"session:s1","event":{"type":"block_event","payload":{"block_id":%q,"name":"child_exited","payload":{}}}}}`, block))
}

func agentWorld(state, kind, msg string) *world {
	w := newWorld()
	w.blocks = agentBlocks
	w.status = statusReply(recordJSON("", state, kind, msg))
	w.proc.Push(connected())
	return w
}

func pushAfterStatusRead(w *world, runner *rex.FakeRunner, events ...[]byte) {
	runner.OnRun = func(args []string) ([]byte, error) {
		out, err := w.onRun(args)
		if cmd, sub := commandOf(args); cmd == "block" && sub == "call" {
			w.proc.Push(events...)
		}
		return out, err
	}
}

func runAgentSub(t *testing.T, runner *rex.FakeRunner, sub string, args ...string) (int, string, string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), testsupport.PatientTimeout)
	defer cancel()
	var stdout, stderr bytes.Buffer
	client := rex.NewClient(runner)
	svc := services{workspace: workspace.NewService(client, &workspace.FakeFiles{}, workspace.FixedSuffix("t0"), longLimit, unset(), testLocal()), rex: client}
	code := runWithEnvironment(ctx, append([]string{"agent", sub}, args...), &stdout, &stderr, svc, testEnv())
	return code, stdout.String(), stderr.String()
}

// runAgentSubRemote is runAgentSub with this machine on host "h" and demo on the host "sock":
// every Rex call goes through unix:///x/r.sock, with no -S given.
func runAgentSubRemote(t *testing.T, runner *rex.FakeRunner, sub string, args ...string) (int, string, string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), testsupport.PatientTimeout)
	defer cancel()
	rw := newUtenaWorld(t, "h", "demo")
	rw.placeOn("demo", "sock")
	var stdout, stderr bytes.Buffer
	client := rex.NewClient(runner)
	svc := services{workspace: workspace.NewService(client, &workspace.FakeFiles{}, workspace.FixedSuffix("t0"), longLimit, rw.client, testLocal()), rex: client, utena: rw.client}
	code := runWithEnvironment(ctx, append([]string{"agent", sub}, args...), &stdout, &stderr, svc, rw.env)
	return code, stdout.String(), stderr.String()
}

func TestAgentSendWait_BadInputsExitTwoWithoutCallingRex(t *testing.T) {
	t.Parallel()

	tests := []struct {
		sub  string
		args []string
	}{
		{"send", []string{"demo.Bad", "x"}},
		{"send", []string{"Bad.a1", "x"}},
		{"send", []string{"demo.a1", ""}},
		{"send", []string{"demo.a1"}},
		{"send", []string{"demo.a1", "x", "y"}},
		{"send", []string{"-S", "nope", "demo.a1", "x"}},
		{"send", []string{"demo.a1", "-x text"}},
		{"wait", []string{"demo.Bad"}},
		{"wait", []string{"Bad.a1"}},
		{"wait", []string{}},
		{"wait", []string{"demo.a1", "x"}},
		{"wait", []string{"-S", "nope", "demo.a1"}},
	}
	for _, flag := range []string{"-s", "--json", "-b", "-C", "--timeout", "-v", "--color", "--autostart"} {
		tests = append(tests, struct {
			sub  string
			args []string
		}{"send", []string{flag, "x", "demo.a1", "p"}}, struct {
			sub  string
			args []string
		}{"wait", []string{flag, "x", "demo.a1"}})
	}
	for _, tc := range tests {
		for _, kind := range statusKinds {
			runner := agentWorld("idle", kind, "").runner()
			code, stdout, stderr := runAgentSub(t, runner, tc.sub, tc.args...)
			if code != 2 || stdout != "" || stderr == "" || len(runner.Calls()) != 0 {
				t.Errorf("%s %q kind %s: exit %d, stdout %q, stderr %q, calls %q", tc.sub, tc.args, kind, code, stdout, stderr, runner.Calls())
			}
		}
	}
}

func TestAgentSendWait_LookupFailures(t *testing.T) {
	t.Parallel()

	for _, sub := range []string{"send", "wait"} {
		args := []string{"demo.a1"}
		if sub == "send" {
			args = append(args, "go")
		}
		for _, kind := range statusKinds {
			w := agentWorld("idle", kind, "")
			w.sessions = `{"sessions":[{"session_id":"s0","label":"boot"}]}`
			code, _, stderr := runAgentSub(t, w.runner(), sub, args...)
			equal(t, 3, code, stderr)
			if !strings.Contains(stderr, "workspace demo is not running") {
				t.Errorf("stderr %q", stderr)
			}

			w = agentWorld("idle", kind, "")
			w.blocks = `{"blocks":[{"block_id":"block:shell","label":"shell"}]}`
			code, _, stderr = runAgentSub(t, w.runner(), sub, args...)
			equal(t, 3, code, stderr)
			if !strings.Contains(stderr, "no agent a1") {
				t.Errorf("stderr %q", stderr)
			}

			w = agentWorld("idle", kind, "")
			w.blocks = `{"blocks":[{"block_id":"block:a","label":"a1"},{"block_id":"block:b","label":"a1"}]}`
			runner := w.runner()
			code, _, stderr = runAgentSub(t, runner, sub, args...)
			equal(t, 1, code, stderr)
			if !strings.Contains(stderr, "a1 is ambiguous") || len(w.sent()) != 0 {
				t.Errorf("stderr %q, sent %q", stderr, w.sent())
			}
		}
	}
}

func TestAgentSend_OnlyTheLiveMarkerIsReadBeforeTypingAndStaleOrForeignRecordsDoNotEndTheTurn(t *testing.T) {
	t.Parallel()

	for _, kind := range statusKinds {
		rec := recordsByKind[kind]
		tests := []struct {
			name   string
			start  string
			end    []byte
			code   int
			stdout string
		}{
			{"done", "idle", statusEvent(paneID, "", "done", "", ""), 0, "done\n"},
			{"idle", "done", statusEvent(paneID, "", "idle", "", ""), 0, "idle\n"},
			{"error from error", "error", statusEvent(paneID, "", "error", "", rec.errorMsg), 7, "error\n" + msgLine(rec.errorMsg)},
			{"blocked", "idle", statusEvent(paneID, "", "blocked", rec.blockedKind, rec.blockedMsg), 6, "blocked\nkind: " + rec.blockedKind + "\nmsg: " + rec.blockedMsg + "\ntyped: yes\n"},
		}
		for _, tc := range tests {
			t.Run(kind+"/"+tc.name, func(t *testing.T) {
				t.Parallel()
				w := agentWorld(tc.start, "", "")
				consumedAtKey := -1
				w.onKey = func(w *world, key string) {
					consumedAtKey = w.proc.Consumed()
					w.proc.Push(
						statusEvent(paneID, "", "idle", "", ""),
						statusEvent(otherPane, "", "done", "", ""),
						statusEvent(paneID, "child1", "done", "", ""),
						statusEvent(paneID, "", "working", "", ""),
						statusEvent(paneID, "child1", "idle", "", ""),
						tc.end,
					)
				}
				w.proc.Push(statusEvent(paneID, "", "done", "", ""))
				runner := w.runner()
				code, stdout, stderr := runAgentSub(t, runner, "send", "demo.a1", "it's \"quoted\"  x")
				equal(t, tc.code, code, stderr)
				equal(t, tc.stdout, stdout)
				equal(t, "send:it's \"quoted\"  x key:enter", strings.Join(w.sent(), " "))
				equal(t, 1, consumedAtKey)
			})
		}
	}
}

func msgLine(msg string) string {
	if msg == "" {
		return ""
	}
	return "msg: " + msg + "\n"
}

func TestAgentSend_PromptReachesRexAsOneArgumentAfterDoubleDash(t *testing.T) {
	t.Parallel()

	for _, kind := range statusKinds {
		w := agentWorld("idle", kind, "")
		w.onKey = func(w *world, _ string) {
			w.proc.Push(statusEvent(paneID, "", "working", "", ""), statusEvent(paneID, "", "done", "", ""))
		}
		runner := w.runner()
		code, _, stderr := runAgentSub(t, runner, "send", "demo.a1", "--", "-x reply")
		equal(t, 0, code, stderr)
		calls := callsOf(runner, "send")
		equal(t, 1, len(calls))
		call := calls[0]
		if call[len(call)-2] != "--" || call[len(call)-1] != "-x reply" {
			t.Errorf("call %q", call)
		}
	}
}

func TestAgentSend_RefusesBlocked(t *testing.T) {
	t.Parallel()

	for _, kind := range statusKinds {
		rec := recordsByKind[kind]
		w := agentWorld("blocked", rec.blockedKind, rec.blockedMsg)
		code, _, stderr := runAgentSub(t, w.runner(), "send", "demo.a1", "go")
		equal(t, 1, code, stderr)
		if !strings.Contains(stderr, "a1 is blocked: "+rec.blockedKind+" "+rec.blockedMsg) || len(w.sent()) != 0 {
			t.Errorf("kind %s: stderr %q sent %q", kind, stderr, w.sent())
		}
	}
}

func TestAgentSendWait_NoRootRecordExitsOne(t *testing.T) {
	t.Parallel()

	for _, sub := range []string{"send", "wait"} {
		args := []string{"demo.a1"}
		if sub == "send" {
			args = append(args, "go")
		}
		for _, status := range []string{statusReply(), statusReply(recordJSON("child1", "working", "", ""))} {
			w := agentWorld("idle", "", "")
			w.status = status
			code, _, stderr := runAgentSub(t, w.runner(), sub, args...)
			equal(t, 1, code, stderr)
			if !strings.Contains(stderr, "a1 reports no status; send/wait can't tell when its turn ends. A parked agent wakes by itself and shows unknown in agent ls. If a1 is not parked and agent ls shows it unknown after a Rex restart, run: utena agent stop demo.a1 && utena agent resume demo.a1") || len(w.sent()) != 0 {
				t.Errorf("%s: stderr %q sent %q", sub, stderr, w.sent())
			}
		}
	}
}

func TestAgentSend_NoRootRecordMessageCarriesNoHost(t *testing.T) {
	t.Parallel()

	w := agentWorld("idle", "", "")
	w.status = statusReply()
	code, _, stderr := runAgentSubRemote(t, w.runner(), "send", "demo.a1", "go")

	equal(t, 1, code, stderr)
	if !strings.Contains(stderr, "run: utena agent stop demo.a1 && utena agent resume demo.a1") || strings.Contains(stderr, "sock") {
		t.Errorf("stderr %q", stderr)
	}
}

func TestAgentWait_FollowsAWorkingTurnAndDiscardsRecordsFromBeforeTheStreamWasLive(t *testing.T) {
	t.Parallel()

	for _, kind := range statusKinds {
		rec := recordsByKind[kind]
		w := agentWorld("working", "", "")
		w.proc.Push(statusEvent(paneID, "", "done", "", ""))
		runner := w.runner()
		pushAfterStatusRead(w, runner,
			statusEvent(otherPane, "", "idle", "", ""),
			statusEvent(paneID, "child1", "done", "", ""),
			statusEvent(paneID, "", "working", "", ""),
			statusEvent(paneID, "", "blocked", rec.blockedKind, rec.blockedMsg),
		)
		code, stdout, stderr := runAgentSub(t, runner, "wait", "demo.a1")
		equal(t, 6, code, stderr)
		equal(t, "blocked\nkind: "+rec.blockedKind+"\nmsg: "+rec.blockedMsg+"\n", stdout)
		equal(t, 0, len(w.sent()))
	}
}

func TestAgentWait_ReturnsAtOnceReadingNoEventWhenNoTurnIsRunning(t *testing.T) {
	t.Parallel()

	for _, kind := range statusKinds {
		rec := recordsByKind[kind]
		tests := []struct {
			state, kind, msg string
			code             int
			stdout           string
		}{
			{"idle", "", "", 0, "idle\n"},
			{"done", "", "", 0, "done\n"},
			{"error", "", rec.errorMsg, 7, "error\n" + msgLine(rec.errorMsg)},
			{"blocked", rec.blockedKind, rec.blockedMsg, 6, "blocked\nkind: " + rec.blockedKind + "\nmsg: " + rec.blockedMsg + "\n"},
		}
		for _, tc := range tests {
			w := agentWorld(tc.state, tc.kind, tc.msg)
			runner := w.runner()
			pushAfterStatusRead(w, runner, statusEvent(paneID, "", "working", "", ""), statusEvent(paneID, "", "done", "", ""))
			code, stdout, stderr := runAgentSub(t, runner, "wait", "demo.a1")
			equal(t, tc.code, code, stderr)
			equal(t, tc.stdout, stdout)
			equal(t, 1, w.proc.Consumed())
		}
	}
}

func TestAgentSendWait_IdleBeforeWorking(t *testing.T) {
	t.Parallel()

	for _, kind := range statusKinds {
		w := agentWorld("idle", kind, "")
		runner := w.runner()
		pushAfterStatusRead(w, runner, statusEvent(paneID, "", "working", "", ""), statusEvent(paneID, "", "done", "", ""))
		code, stdout, _ := runAgentSub(t, runner, "wait", "demo.a1")
		equal(t, 0, code)
		equal(t, "idle\n", stdout)

		w = agentWorld("idle", kind, "")
		w.onKey = func(w *world, _ string) {
			w.proc.Push(statusEvent(paneID, "", "idle", "", ""), statusEvent(paneID, "", "working", "", ""), statusEvent(paneID, "", "done", "", ""))
		}
		code, stdout, _ = runAgentSub(t, w.runner(), "send", "demo.a1", "go")
		equal(t, 0, code)
		equal(t, "done\n", stdout)
	}
}

func TestAgentSendWait_PaneClosesDuringTheWait(t *testing.T) {
	t.Parallel()

	for _, ev := range [][]byte{closedEvent(paneID), exitedEvent(paneID)} {
		for _, sub := range []string{"send", "wait"} {
			w := agentWorld("idle", "", "")
			runner := w.runner()
			args := []string{"demo.a1"}
			if sub == "send" {
				args = append(args, "go")
				w.onKey = func(w *world, _ string) {
					w.proc.Push(closedOther(), statusEvent(paneID, "", "working", "", ""), ev)
				}
			} else {
				w.status = statusReply(recordJSON("", "working", "", ""))
				pushAfterStatusRead(w, runner, closedOther(), ev)
			}
			code, _, stderr := runAgentSub(t, runner, sub, args...)
			equal(t, 3, code, stderr)
		}
	}
}

func closedOther() []byte { return closedEvent(otherPane) }

func TestAgentSendWait_StreamAndRexFailures(t *testing.T) {
	t.Parallel()

	for _, sub := range []string{"send", "wait"} {
		args := []string{"demo.a1"}
		if sub == "send" {
			args = append(args, "go")
		}
		working := statusReply(recordJSON("", "working", "", ""))

		w := agentWorld("idle", "", "")
		runner := w.runner()
		if sub == "send" {
			w.onKey = func(w *world, _ string) { w.proc.End(nil) }
		} else {
			w.status = working
			w.proc.End(nil)
		}
		code, _, stderr := runAgentSub(t, runner, sub, args...)
		equal(t, 4, code, stderr)
		if !strings.Contains(stderr, "event stream ended") {
			t.Errorf("stderr %q", stderr)
		}

		w = agentWorld("idle", "", "")
		runner = w.runner()
		if sub == "send" {
			w.onKey = func(w *world, _ string) { w.proc.Push([]byte("not json")) }
		} else {
			w.status = working
			pushAfterStatusRead(w, runner, []byte("not json"))
		}
		code, _, stderr = runAgentSub(t, runner, sub, args...)
		equal(t, 4, code, stderr)

		for _, status := range []int{2, 3, 5} {
			w = agentWorld("idle", "", "")
			runner := w.runner()
			runner.OnRun = func(a []string) ([]byte, error) {
				if cmd, s := commandOf(a); cmd == "block" && s == "call" {
					return nil, &rex.ExitError{Status: status, Stderr: "no\n"}
				}
				return w.onRun(a)
			}
			code, _, _ = runAgentSub(t, runner, sub, args...)
			want := status
			if status == 5 {
				want = 4
			}
			equal(t, want, code)
		}
	}
}

func TestAgentSend_KeyFailsAfterTextTyped(t *testing.T) {
	t.Parallel()

	for _, kind := range statusKinds {
		w := agentWorld("idle", kind, "")
		w.failOn["send-key"] = errors.New("boom")
		code, _, stderr := runAgentSub(t, w.runner(), "send", "demo.a1", "go")
		equal(t, 4, code, stderr)
		if !strings.Contains(stderr, "typed but not submitted") {
			t.Errorf("stderr %q", stderr)
		}
		equal(t, "send:go key:enter", strings.Join(w.sent(), " "))
	}
}

func TestAgentSendWait_ServerFlagAndAutostartOnEveryCall(t *testing.T) {
	t.Parallel()

	for _, sub := range []string{"send", "wait"} {
		w := agentWorld("idle", "", "")
		runner := w.runner()
		args := []string{"demo.a1"}
		if sub == "send" {
			args = append(args, "go")
			w.onKey = func(w *world, _ string) {
				w.proc.Push(statusEvent(paneID, "", "working", "", ""), statusEvent(paneID, "", "done", "", ""))
			}
		}
		code, _, stderr := runAgentSubRemote(t, runner, sub, args...)
		equal(t, 0, code, stderr)
		calls := runner.Calls()
		if len(calls) < 4 {
			t.Fatalf("calls %q", calls)
		}
		for _, call := range calls {
			if call[0] != "--autostart=false" || !slices.Equal(call[1:3], []string{"-S", "unix:///x/r.sock"}) {
				t.Errorf("call %q lacks --autostart=false or -S", call)
			}
		}
	}
}
