package main

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/rex"
	"github.com/eleonorayaya/utena/internal/workspace"
)

const (
	rootSession  = "ses_root"
	childSession = "ses_child"
)

type ocFollow struct {
	t      *testing.T
	w      *world
	oc     *fakeOpenCode
	files  *workspace.FakeFiles
	rw     *utenaWorld
	runner *rex.FakeRunner
	stop   chan struct{}
}

func newOCFollow(t *testing.T) *ocFollow {
	t.Helper()
	f := &ocFollow{t: t, w: agentWorld("idle", "", ""), oc: startOpenCode(t, 0), files: &workspace.FakeFiles{}, stop: make(chan struct{})}
	t.Cleanup(func() { close(f.stop) })
	f.files.SetContent(ocPortPath("demo", "a1"), f.oc.portText())
	f.rw = newUtenaWorld(t, "", "demo")
	f.rw.addAgent("demo", "a1", "opencode", "")
	f.runner = f.w.runner()
	return f
}

func (f *ocFollow) busy() {
	f.oc.set(func(o *fakeOpenCode) {
		o.sessions = `[{"id":"` + rootSession + `"}]`
		o.status = busyStatus(rootSession)
	})
}

func (f *ocFollow) onStream(fn func(o *fakeOpenCode)) {
	f.oc.set(func(o *fakeOpenCode) { o.onStream = fn })
}

func (f *ocFollow) onEnter(fn func(o *fakeOpenCode)) {
	f.w.onKey = func(_ *world, key string) {
		if key == "enter" {
			fn(f.oc)
		}
	}
}

func (f *ocFollow) cli(sub string, args ...string) (int, string, string) {
	f.t.Helper()
	return runWithUtena(f.t, f.rw, f.runner, f.files, longLimit, append([]string{"agent", sub}, args...)...)
}

func (f *ocFollow) send(text string, args ...string) (int, string, string) {
	f.t.Helper()
	return f.cli("send", append(args, "demo.a1", text)...)
}

func (f *ocFollow) noStatusOrCaptureRead() {
	f.t.Helper()
	for _, call := range f.runner.Calls() {
		cmd, sub := commandOf(call)
		require.False(f.t, cmd == "capture" || cmd == "block" && sub == "call", "the Rex status or the screen was read: %q", call)
	}
}

func idleEvent(o *fakeOpenCode) {
	typ, props := statusEv(rootSession, "idle")
	o.emit(typ, props)
	o.emit("session.idle", `{"sessionID":"`+rootSession+`"}`)
}

func busyEvent(o *fakeOpenCode) {
	typ, props := statusEv(rootSession, "busy")
	o.emit(typ, props)
}

func permissionAsked(o *fakeOpenCode) {
	o.emit("permission.asked", `{"id":"per_1","sessionID":"`+rootSession+`","permission":"bash","patterns":["uname"]}`)
}

func TestAgentSendOpenCode_TypesThenFollowsTheTurn(t *testing.T) {
	t.Parallel()

	f := newOCFollow(t)
	f.onEnter(func(o *fakeOpenCode) {
		busyEvent(o)
		idleEvent(o)
	})
	code, stdout, stderr := f.send("go")
	equal(t, 0, code, stderr)
	equal(t, "idle\n", stdout)
	equal(t, []string{"send:go", "key:enter"}, f.w.sent())
	f.noStatusOrCaptureRead()
}

func TestAgentSendOpenCode_AnIdleStaleOrEarlyEventBeforeBusyDoesNotEndTheTurn(t *testing.T) {
	t.Parallel()

	f := newOCFollow(t)
	f.onEnter(func(o *fakeOpenCode) {
		idleEvent(o)
		busyEvent(o)
		o.emit("session.error", `{"sessionID":"`+rootSession+`","error":{"name":"APIError","data":{"message":"nope"}}}`)
	})
	code, stdout, stderr := f.send("go")
	equal(t, 7, code, stderr)
	equal(t, "error\nmsg: APIError: nope\n", stdout)
}

func TestAgentSendOpenCode_WaitsForTheEarlierTurnThenTypesOnce(t *testing.T) {
	t.Parallel()

	f := newOCFollow(t)
	f.busy()
	f.onStream(func(o *fakeOpenCode) {
		for _, call := range f.w.sent() {
			t.Errorf("typed before the earlier turn ended: %q", call)
		}
		idleEvent(o)
	})
	f.onEnter(func(o *fakeOpenCode) {
		busyEvent(o)
		idleEvent(o)
	})
	code, stdout, stderr := f.send("go")
	equal(t, 0, code, stderr)
	equal(t, "idle\n", stdout)
	equal(t, []string{"send:go", "key:enter"}, f.w.sent())
}

func TestAgentOpenCode_PermissionAskIsBlockedWithTheToolAndItsPatterns(t *testing.T) {
	t.Parallel()

	f := newOCFollow(t)
	f.onEnter(func(o *fakeOpenCode) {
		busyEvent(o)
		permissionAsked(o)
	})
	code, stdout, stderr := f.send("go")
	equal(t, 6, code, stderr)
	equal(t, "blocked\nkind: permission\nmsg: bash uname\ntyped: yes\n", stdout)
	equal(t, "utena: agent send: a1 is blocked (permission): read its screen (utena agent log demo.a1), then answer it with utena agent send demo.a1 TEXT\n", stderr)
}

func TestAgentOpenCode_QuestionAskIsBlockedWithTheFirstHeader(t *testing.T) {
	t.Parallel()

	f := newOCFollow(t)
	f.onEnter(func(o *fakeOpenCode) {
		busyEvent(o)
		o.emit("question.asked", `{"id":"que_1","sessionID":"`+rootSession+`","questions":[{"header":"Which database?","question":"pick one","options":[]},{"header":"second"}]}`)
	})
	code, stdout, stderr := f.send("go")
	equal(t, 6, code, stderr)
	equal(t, "blocked\nkind: question\nmsg: Which database?\ntyped: yes\n", stdout)
}

func TestAgentSendOpenCode_ABlockedAgentGetsTheTextWithoutEnterThenTheTurnIsFollowed(t *testing.T) {
	t.Parallel()

	f := newOCFollow(t)
	f.busy()
	f.oc.set(func(o *fakeOpenCode) {
		o.permissions = `[{"id":"per_1","sessionID":"` + rootSession + `","permission":"bash","patterns":["uname"]}]`
	})
	f.w.onText = func(*world, string) {
		f.oc.emit("permission.replied", `{"sessionID":"`+rootSession+`","requestID":"per_1"}`)
		busyEvent(f.oc)
		idleEvent(f.oc)
	}
	code, stdout, stderr := f.send("once")
	equal(t, 0, code, stderr)
	equal(t, "idle\n", stdout)
	equal(t, []string{"send:once"}, f.w.sent())
}

func (f *ocFollow) every(interval time.Duration, n int, fn func(o *fakeOpenCode)) func(o *fakeOpenCode) {
	return func(o *fakeOpenCode) {
		go func() {
			for range n {
				select {
				case <-time.After(interval):
					fn(o)
				case <-f.stop:
					return
				}
			}
		}()
	}
}

func TestAgentSendOpenCode_StuckAfterTypingReportsTypedAndTheClockRestartsAtTyping(t *testing.T) {
	t.Parallel()

	f := newOCFollow(t)
	f.onEnter(func(o *fakeOpenCode) { busyEvent(o) })
	f.onStream(f.every(10*time.Millisecond, 1000, func(o *fakeOpenCode) { o.emit("server.heartbeat", "{}") }))
	code, stdout, stderr := f.send("go", "--stuck", "300ms")
	equal(t, 5, code, stderr)
	equal(t, "stuck\nmsg: no progress on the agent for 300ms\ntyped: yes\n", stdout)
	equal(t, []string{"send:go", "key:enter"}, f.w.sent())
}

func TestAgentSendOpenCode_NoTurnStartingIsUnconfirmedExitFourNeverStuck(t *testing.T) {
	t.Parallel()

	progress := func(o *fakeOpenCode) {
		o.emit("message.part.updated", `{"part":{"sessionID":"`+rootSession+`"}}`)
	}
	for name, setup := range map[string]func(f *ocFollow){
		"silent":   func(*ocFollow) {},
		"progress": func(f *ocFollow) { f.onStream(f.every(10*time.Millisecond, 1000, progress)) },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newOCFollow(t)
			setup(f)
			code, stdout, stderr := f.send("go", "--stuck", "100ms")
			equal(t, 4, code, stderr)
			equal(t, "", stdout)
			equal(t, "utena: send: the text was typed but no turn started within 100ms; it may have been submitted. Read the screen (utena agent log) before sending again\n", stderr)
			equal(t, []string{"send:go", "key:enter"}, f.w.sent())
		})
	}
}

func TestAgentSendOpenCode_ForEndingBeforeTheTurnStartsIsUnconfirmedAndAnEarlierBusyDoesNotConfirm(t *testing.T) {
	t.Parallel()

	f := newOCFollow(t)
	f.busy()
	f.onStream(idleEvent)
	code, stdout, stderr := f.send("go", "--timeout", "300ms", "--stuck", "0")
	equal(t, 5, code, stderr)
	equal(t, "timeout\nmsg: no end of turn within 300ms\ntyped: unconfirmed\n", stdout)
	equal(t, []string{"send:go", "key:enter"}, f.w.sent())
}

func TestAgentSendWaitOpenCode_ARemoteWorkspaceIsRefusedBeforeAnyRexCall(t *testing.T) {
	t.Parallel()

	for _, sub := range []string{"send"} {
		f := newOCFollow(t)
		f.rw = newUtenaWorld(t, "h", "demo")
		f.rw.placeOn("demo", "sock")
		f.rw.addAgent("demo", "a1", "opencode", "")
		args := []string{"demo.a1"}
		if sub == "send" {
			args = append(args, "go")
		}
		code, stdout, stderr := f.cli(sub, args...)
		equal(t, 2, code, stderr)
		equal(t, "", stdout)
		require.Contains(t, stderr, "kind opencode runs on this machine only")
		equal(t, 0, len(f.runner.Calls()), sub)
		equal(t, 0, f.oc.streams(), sub)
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

func TestAgentSendWait_ADownUtenaServerExitsFourBeforeAnyRexCallForEveryKind(t *testing.T) {
	t.Parallel()

	for _, kind := range agentKinds {
		for _, sub := range []string{"send"} {
			w := agentWorld("idle", "", "")
			rw := newUtenaWorld(t, "", "demo")
			id := ""
			if kind == "claude" {
				id = claudeID
			}
			rw.addAgent("demo", "a1", kind, id)
			rw.utena.Close()
			runner := w.runner()
			args := []string{"agent", sub, "demo.a1"}
			if sub == "send" {
				args = append(args, "go")
			}
			code, stdout, stderr := runWithUtena(t, rw, runner, &workspace.FakeFiles{}, longLimit, args...)
			equal(t, 4, code, kind+" "+sub)
			equal(t, "", stdout)
			require.True(t, strings.HasPrefix(stderr, "utena: server: "), stderr)
			equal(t, 0, len(runner.Calls()), kind+" "+sub)
			require.Empty(t, w.sent())
		}
	}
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
