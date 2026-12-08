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

func (f *ocFollow) wait(args ...string) (int, string, string) {
	f.t.Helper()
	return f.cli("wait", append(args, "demo.a1")...)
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

func TestAgentWaitOpenCode_IdleAtOnceReadsNoRexStatusOrScreen(t *testing.T) {
	t.Parallel()

	f := newOCFollow(t)
	code, stdout, stderr := f.wait()
	equal(t, 0, code, stderr)
	equal(t, "idle\n", stdout)
	f.noStatusOrCaptureRead()
	require.Empty(t, f.w.sent())
}

func TestAgentWaitOpenCode_FollowsABusyTurnToTheEndOfIt(t *testing.T) {
	t.Parallel()

	f := newOCFollow(t)
	f.busy()
	f.onStream(idleEvent)
	code, stdout, stderr := f.wait()
	equal(t, 0, code, stderr)
	equal(t, "idle\n", stdout)
	f.noStatusOrCaptureRead()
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
	equal(t, "utena: agent send: a1 is blocked (permission): read its screen (utena agent log demo.a1), answer it (utena agent answer demo.a1 TEXT), then utena agent wait demo.a1\n", stderr)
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

func TestAgentWaitOpenCode_AnAskThatIsAlreadyPendingIsBlockedAtOnce(t *testing.T) {
	t.Parallel()

	f := newOCFollow(t)
	f.busy()
	f.oc.set(func(o *fakeOpenCode) {
		o.permissions = `[{"id":"per_1","sessionID":"` + rootSession + `","permission":"bash","patterns":["uname","-a"]}]`
	})
	code, stdout, stderr := f.wait()
	equal(t, 6, code, stderr)
	equal(t, "blocked\nkind: permission\nmsg: bash uname -a\n", stdout)

	f = newOCFollow(t)
	f.busy()
	f.oc.set(func(o *fakeOpenCode) {
		o.questions = `[{"id":"que_1","sessionID":"` + rootSession + `","questions":[{"header":"Which?"}]}]`
	})
	code, stdout, stderr = f.wait()
	equal(t, 6, code, stderr)
	equal(t, "blocked\nkind: question\nmsg: Which?\n", stdout)
}

func TestAgentSendOpenCode_RefusesABlockedAgentAndTypesNothing(t *testing.T) {
	t.Parallel()

	f := newOCFollow(t)
	f.busy()
	f.oc.set(func(o *fakeOpenCode) {
		o.permissions = `[{"id":"per_1","sessionID":"` + rootSession + `","permission":"bash","patterns":["uname"]}]`
	})
	code, stdout, stderr := f.send("go")
	equal(t, 1, code)
	equal(t, "", stdout)
	equal(t, "utena: send: a1 is blocked: permission bash uname\n", stderr)
	require.Empty(t, f.w.sent())
}

func TestAgentOpenCode_TheFirstSessionErrorEndsTheTurn(t *testing.T) {
	t.Parallel()

	f := newOCFollow(t)
	f.busy()
	f.onStream(func(o *fakeOpenCode) {
		o.emit("session.error", `{"sessionID":"`+rootSession+`","error":{"name":"ContextOverflowError","data":{"message":"too long"}}}`)
		idleEvent(o)
	})
	code, stdout, stderr := f.wait()
	equal(t, 7, code, stderr)
	equal(t, "error\nmsg: ContextOverflowError: too long\n", stdout)
}

func TestAgentOpenCode_ChildSessionEventsDoNotEndOrBlockTheTurn(t *testing.T) {
	t.Parallel()

	f := newOCFollow(t)
	f.oc.set(func(o *fakeOpenCode) {
		o.sessions = `[{"id":"` + rootSession + `"},{"id":"` + childSession + `","parentID":"` + rootSession + `"}]`
		o.status = `{"` + rootSession + `":{"type":"busy"},"` + childSession + `":{"type":"busy"}}`
	})
	f.onStream(func(o *fakeOpenCode) {
		o.emit("session.idle", `{"sessionID":"`+childSession+`"}`)
		o.emit("session.status", `{"sessionID":"`+childSession+`","status":{"type":"idle"}}`)
		o.emit("permission.asked", `{"id":"per_c","sessionID":"`+childSession+`","permission":"bash","patterns":["rm"]}`)
		o.emit("session.error", `{"sessionID":"`+childSession+`","error":{"name":"Child","data":{"message":"x"}}}`)
		o.emit("session.created", `{"info":{"id":"ses_new","parentID":"`+rootSession+`"}}`)
		o.emit("session.idle", `{"sessionID":"ses_new"}`)
		o.emit("session.error", `{"sessionID":"`+rootSession+`","error":{"name":"Root","data":{"message":"end"}}}`)
	})
	code, stdout, stderr := f.wait()
	equal(t, 7, code, stderr)
	equal(t, "error\nmsg: Root: end\n", stdout)
}

func TestAgentOpenCode_ABusyChildWithAnIdleRootIsIdle(t *testing.T) {
	t.Parallel()

	f := newOCFollow(t)
	f.oc.set(func(o *fakeOpenCode) {
		o.sessions = `[{"id":"` + rootSession + `"},{"id":"` + childSession + `","parentID":"` + rootSession + `"}]`
		o.status = busyStatus(childSession)
	})
	code, stdout, stderr := f.wait()
	equal(t, 0, code, stderr)
	equal(t, "idle\n", stdout)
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

func TestAgentOpenCode_OnlyHeartbeatsForStuckIsStuck(t *testing.T) {
	t.Parallel()

	f := newOCFollow(t)
	f.busy()
	f.onStream(f.every(10*time.Millisecond, 1000, func(o *fakeOpenCode) { o.emit("server.heartbeat", "{}") }))
	start := time.Now()
	code, stdout, stderr := f.wait("--stuck", "300ms")
	equal(t, 5, code, stderr)
	equal(t, "stuck\nmsg: no progress on the agent for 300ms\n", stdout)
	require.GreaterOrEqual(t, time.Since(start), 300*time.Millisecond)
	f.noStatusOrCaptureRead()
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

func TestAgentWaitOpenCode_RootProgressKeepsAHealthyTurnFromBeingStuck(t *testing.T) {
	t.Parallel()

	f := newOCFollow(t)
	f.busy()
	n := 0
	f.onStream(func(o *fakeOpenCode) {
		f.every(60*time.Millisecond, 8, func(o *fakeOpenCode) {
			n++
			if n < 8 {
				o.emit("message.part.updated", `{"part":{"sessionID":"`+rootSession+`"}}`)
				return
			}
			idleEvent(o)
		})(o)
	})
	code, stdout, stderr := f.wait("--stuck", "2s")
	equal(t, 0, code, stderr)
	equal(t, "idle\n", stdout)
}

func TestAgentWaitOpenCode_ChildProgressDoesNotCountAgainstStuck(t *testing.T) {
	t.Parallel()

	f := newOCFollow(t)
	f.oc.set(func(o *fakeOpenCode) {
		o.sessions = `[{"id":"` + rootSession + `"},{"id":"` + childSession + `","parentID":"` + rootSession + `"}]`
		o.status = busyStatus(rootSession)
	})
	f.onStream(f.every(10*time.Millisecond, 1000, func(o *fakeOpenCode) {
		o.emit("message.part.updated", `{"part":{"sessionID":"`+childSession+`"}}`)
	}))
	code, stdout, stderr := f.wait("--stuck", "300ms")
	equal(t, 5, code, stderr)
	equal(t, "stuck\nmsg: no progress on the agent for 300ms\n", stdout)
}

func TestAgentWaitOpenCode_ForRunsOutAndWinsAgainstStuck(t *testing.T) {
	t.Parallel()

	f := newOCFollow(t)
	f.busy()
	code, stdout, stderr := f.wait("--timeout", "300ms", "--stuck", "1s")
	equal(t, 5, code, stderr)
	equal(t, "timeout\nmsg: no end of turn within 300ms\n", stdout)
}

func TestAgentOpenCode_ARefusedPortIsRetriedUntilForRunsOut(t *testing.T) {
	t.Parallel()

	f := newOCFollow(t)
	f.oc.srv.Close()
	code, stdout, stderr := f.wait("--timeout", "400ms")
	equal(t, 5, code, stderr)
	equal(t, "timeout\nmsg: no end of turn within 400ms (during feed)\n", stdout)
	f.noStatusOrCaptureRead()
}

func TestAgentOpenCode_ARefusedPortWithoutForExitsFourAtTheReadyLimit(t *testing.T) {
	t.Parallel()

	f := newOCFollow(t)
	f.oc.srv.Close()
	code, stdout, stderr := runWithUtena(t, f.rw, f.runner, f.files, 300*time.Millisecond, "agent", "wait", "demo.a1")
	equal(t, 4, code)
	equal(t, "", stdout)
	require.True(t, strings.HasPrefix(stderr, "utena: feed: no answer from opencode for a1 within 300ms"), stderr)
}

func TestAgentOpenCode_AStalePortIsReplacedByTheFileBeingRewritten(t *testing.T) {
	t.Parallel()

	stale := startOpenCode(t, 0)
	stalePort := stale.portText()
	stale.srv.Close()
	f := newOCFollow(t)
	f.files.SetContent(ocPortPath("demo", "a1"), stalePort)
	time.AfterFunc(150*time.Millisecond, func() { f.files.SetContent(ocPortPath("demo", "a1"), f.oc.portText()) })
	code, stdout, stderr := f.wait()
	equal(t, 0, code, stderr)
	equal(t, "idle\n", stdout)
}

func TestAgentOpenCode_AMissingOrUnreadablePortFileIsRetried(t *testing.T) {
	t.Parallel()

	f := newOCFollow(t)
	f.files = &workspace.FakeFiles{}
	time.AfterFunc(100*time.Millisecond, func() { f.files.SetContent(ocPortPath("demo", "a1"), "not a port\n") })
	time.AfterFunc(250*time.Millisecond, func() { f.files.SetContent(ocPortPath("demo", "a1"), f.oc.portText()) })
	code, stdout, stderr := f.wait()
	equal(t, 0, code, stderr)
	equal(t, "idle\n", stdout)
}

func TestAgentOpenCode_ThePaneClosingEndsTheWaitWithExitThree(t *testing.T) {
	t.Parallel()

	for name, event := range map[string][]byte{"closed": closedEvent(paneID), "exited": exitedEvent(paneID)} {
		f := newOCFollow(t)
		f.busy()
		f.onStream(func(*fakeOpenCode) { f.w.proc.Push(event) })
		code, stdout, stderr := f.wait()
		equal(t, 3, code, name)
		equal(t, "", stdout)
		equal(t, "utena: follow events: the pane closed or its program exited\n", stderr, name)
	}
}

func TestAgentOpenCode_APaneThatClosesWhileTheServerEndsIsStillExitThree(t *testing.T) {
	t.Parallel()

	f := newOCFollow(t)
	f.busy()
	f.onStream(func(o *fakeOpenCode) {
		go func() {
			o.srv.CloseClientConnections()
			f.w.proc.Push(closedEvent(paneID))
		}()
	})
	code, _, stderr := f.wait()
	equal(t, 3, code, stderr)
}

func TestAgentOpenCode_TheEventStreamEndingWithThePaneOpenExitsFour(t *testing.T) {
	t.Parallel()

	f := newOCFollow(t)
	f.busy()
	f.onStream((*fakeOpenCode).endStreams)
	code, stdout, stderr := f.wait()
	equal(t, 4, code)
	equal(t, "", stdout)
	equal(t, "utena: follow events: the opencode event stream ended\n", stderr)
}

func TestAgentSendWaitOpenCode_ARemoteWorkspaceIsRefusedBeforeAnyRexCall(t *testing.T) {
	t.Parallel()

	for _, sub := range []string{"send", "wait"} {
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

	w := agentWorld("working", "", "")
	rw := newUtenaWorld(t, "", "demo")
	w.proc.Push(statusEvent(paneID, "", "idle", "", ""))
	runner := w.runner()
	pushAfterStatusRead(w, runner, statusEvent(paneID, "", "idle", "", ""))
	code, stdout, stderr := runWithUtena(t, rw, runner, &workspace.FakeFiles{}, longLimit, "agent", "wait", "demo.a1")
	equal(t, 0, code, stderr)
	equal(t, "idle\n", stdout)
	require.NotEmpty(t, callsOf(runner, "block"), "the Rex status was read")
}

func TestAgentSendWait_AClaudeRowTakesTheRexPath(t *testing.T) {
	t.Parallel()

	w := agentWorld("working", "", "")
	rw := newUtenaWorld(t, "", "demo")
	rw.addAgent("demo", "a1", "claude", claudeID)
	runner := w.runner()
	pushAfterStatusRead(w, runner, statusEvent(paneID, "", "idle", "", ""))
	code, stdout, stderr := runWithUtena(t, rw, runner, &workspace.FakeFiles{}, longLimit, "agent", "wait", "demo.a1")
	equal(t, 0, code, stderr)
	equal(t, "idle\n", stdout)
	require.NotEmpty(t, callsOf(runner, "block"))
}

func TestAgentSendWait_ADownUtenaServerExitsFourBeforeAnyRexCallForEveryKind(t *testing.T) {
	t.Parallel()

	for _, kind := range agentKinds {
		for _, sub := range []string{"send", "wait"} {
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
	code, stdout, stderr := runWithUtena(t, rw, runner, &workspace.FakeFiles{}, longLimit, "agent", "wait", "demo.a1")
	equal(t, 0, code, stderr)
	equal(t, "idle\n", stdout)
	require.NotEmpty(t, callsOf(runner, "block"))
}
