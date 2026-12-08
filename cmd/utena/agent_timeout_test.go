package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/rex"
	"github.com/eleonorayaya/utena/internal/testsupport"
	"github.com/eleonorayaya/utena/internal/workspace"
)

const (
	appClaude = "claude-code"
	appOther  = "other"
	ruleLine  = "────────────────────────────────────────────────────────────────────────────────"
)

func appRecord(state, app string) string {
	return fmt.Sprintf(`{"id":"","state":%q,"app":%q}`, state, app)
}

func appRecordWith(state, app, kind, msg string) string {
	return fmt.Sprintf(`{"id":"","state":%q,"app":%q,"kind":%q,"msg":%q}`, state, app, kind, msg)
}

type timeoutWorld struct {
	*world
	runner   *rex.FakeRunner
	mu       sync.Mutex
	captures int
	screen   func(i int) string
	hook     func(ctx context.Context, args []string) ([]byte, bool, error)
	pushed   [][]byte
}

func newTimeoutWorld(state, app string, screen func(i int) string) *timeoutWorld {
	w := agentWorld(state, "", "")
	w.status = statusReply(appRecord(state, app))
	tw := &timeoutWorld{world: w, screen: screen}
	tw.runner = &rex.FakeRunner{Proc: w.proc}
	tw.runner.OnRunCtx = tw.onRun
	return tw
}

func (tw *timeoutWorld) onRun(ctx context.Context, args []string) ([]byte, error) {
	cmd, sub := commandOf(args)
	if tw.hook != nil {
		if out, handled, err := tw.hook(ctx, args); handled {
			return out, err
		}
	}
	if cmd == "capture" {
		tw.mu.Lock()
		i := tw.captures
		tw.captures++
		tw.mu.Unlock()
		tw.world.mu.Lock()
		tw.log = append(tw.log, "capture")
		tw.world.mu.Unlock()
		if tw.screen == nil {
			return []byte("screen"), nil
		}
		return []byte(tw.screen(i)), nil
	}
	out, err := tw.world.onRun(args)
	if cmd == "block" && sub == "call" {
		tw.proc.Push(tw.pushed...)
	}
	return out, err
}

func (tw *timeoutWorld) captureCount() int {
	tw.mu.Lock()
	defer tw.mu.Unlock()
	return tw.captures
}

func runAgentWith(ctx context.Context, runner *rex.FakeRunner, sub string, args ...string) (int, string, string) {
	var stdout, stderr bytes.Buffer
	client := rex.NewClient(runner)
	svc := services{workspace: workspace.NewService(client, &workspace.FakeFiles{}, workspace.FixedSuffix("t0"), longLimit, unset(), testLocal()), rex: client}
	code := runWithEnvironment(ctx, append([]string{"agent", sub}, args...), &stdout, &stderr, svc, testEnv())
	return code, stdout.String(), stderr.String()
}

func (tw *timeoutWorld) run(t *testing.T, sub string, args ...string) (int, string, string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), testsupport.PatientTimeout)
	defer cancel()
	return runAgentWith(ctx, tw.runner, sub, args...)
}

func subArgs(sub string, extra ...string) []string {
	args := append([]string{"-w", "demo"}, extra...)
	args = append(args, "a1")
	if sub == "send" {
		args = append(args, "go")
	}
	return args
}

func claudeWorking(glyph, running, tokens string) string {
	return strings.Join([]string{
		"  ⎿  Running… (" + running + " · timeout 1m 30s)",
		glyph + " Orbiting… (" + running + " · ↓ " + tokens + " tokens)",
		ruleLine, "❯ ", ruleLine,
		"  ⏵⏵ auto mode on · Sonnet 5.5 · " + running,
	}, "\n")
}

var glyphs = []string{"·", "✢", "✳", "✶", "✻", "✽"}

func e2Screen(i int) string {
	return claudeWorking(glyphs[i%len(glyphs)], fmt.Sprintf("%ds", 26+i*6), "91")
}

func e3Screen(int) string {
	return strings.Join([]string{
		"  ⎿  Running in the background (↓ to manage)", "⏺ started",
		"✻ Crunched for 12s · done 7:16 AM · 1 shell still running",
		ruleLine, "❯ ", ruleLine, "  ⏵⏵ auto mode on · Sonnet 5.5",
	}, "\n")
}

func otherScreen(i int) string {
	spin := []string{"⠋", "⠙", "⠹", "⠸"}
	return "   /tmp/ws\n\n  ◇ m via Fake\n\n  " + spin[i%4] + " Thinking " + fmt.Sprintf("%ds", i+1) + "\n   > Ready?\n :::\n"
}

func TestAgentSendWait_BadForAndStuckExitTwoWithoutCallingRex(t *testing.T) {
	t.Parallel()

	for _, sub := range []string{"send", "wait"} {
		for _, bad := range [][]string{{"--timeout", "0"}, {"--timeout", "-1s"}, {"--timeout", "x"}, {"--stuck", "-1s"}, {"--stuck", "x"}} {
			tw := newTimeoutWorld("idle", appClaude, nil)
			code, stdout, stderr := tw.run(t, sub, subArgs(sub, bad...)...)
			assert.Equal(t, 2, code, "%s %v: %s", sub, bad, stderr)
			assert.Empty(t, stdout)
			assert.Empty(t, tw.runner.Calls())
		}
	}
}

func TestAgentSendWait_ForGivesTimeout(t *testing.T) {
	t.Parallel()

	for _, app := range []string{appClaude, appOther} {
		tw := newTimeoutWorld("working", app, nil)
		code, stdout, stderr := tw.run(t, "wait", subArgs("wait", "--timeout", "300ms", "--stuck", "0")...)
		assert.Equal(t, 5, code, stderr)
		assert.Equal(t, "timeout\nmsg: no end of turn within 300ms\n", stdout)
		assert.Equal(t, 0, tw.captureCount())

		tw = newTimeoutWorld("working", app, nil)
		code, stdout, stderr = tw.run(t, "send", subArgs("send", "--timeout", "300ms", "--stuck", "0")...)
		assert.Equal(t, 5, code, stderr)
		assert.Equal(t, "timeout\nmsg: no end of turn within 300ms; the text is typed and waits behind the earlier turn: do not send it again\ntyped: unconfirmed\n", stdout)
		assert.Equal(t, "send:go key:enter", strings.Join(tw.sent(), " "))

		tw = newTimeoutWorld("idle", app, nil)
		code, stdout, stderr = tw.run(t, "send", subArgs("send", "--timeout", "300ms", "--stuck", "0")...)
		assert.Equal(t, 5, code, stderr)
		assert.Equal(t, "timeout\nmsg: no end of turn within 300ms\ntyped: unconfirmed\n", stdout)
		assert.Equal(t, "send:go key:enter", strings.Join(tw.sent(), " "))
	}
}

func TestAgentSendWait_ForCoversEveryStep(t *testing.T) {
	t.Parallel()

	steps := []struct {
		name string
		hits func(args []string) bool
	}{
		{"list", func(a []string) bool { c, _ := commandOf(a); return c == "ls" }},
		{"panes", func(a []string) bool { c, s := commandOf(a); return c == "block" && s == "ls" }},
		{"status", func(a []string) bool { c, s := commandOf(a); return c == "block" && s == "call" }},
		{"capture", func(a []string) bool { c, _ := commandOf(a); return c == "capture" }},
		{"events", nil},
	}
	for _, sub := range []string{"send", "wait"} {
		for _, step := range steps {
			tw := newTimeoutWorld("working", appClaude, nil)
			if step.hits == nil {
				tw.proc = rex.NewFakeProcess(1)
				tw.runner.Proc = tw.proc
			} else {
				tw.hook = func(ctx context.Context, args []string) ([]byte, bool, error) {
					if !step.hits(args) {
						return nil, false, nil
					}
					<-ctx.Done()
					return nil, true, ctx.Err()
				}
			}
			code, stdout, stderr := tw.run(t, sub, subArgs(sub, "--timeout", "300ms", "--stuck", "20ms")...)
			assert.Equal(t, 5, code, "%s %s: %s", sub, step.name, stderr)
			assert.Contains(t, stdout, "(during "+step.name+")", "%s %s", sub, step.name)
			switch {
			case sub == "send" && step.name == "capture":
				assert.Contains(t, stdout, "typed: unconfirmed", "the capture happens while following the earlier turn, after typing")
				assert.Equal(t, "send:go key:enter", strings.Join(tw.sent(), " "))
			case sub == "send":
				assert.Contains(t, stdout, "typed: no")
				assert.Empty(t, tw.sent())
			default:
				assert.Empty(t, tw.sent())
			}
		}
	}
}

func TestAgentSendWait_CancelledParentIsNotATimeout(t *testing.T) {
	t.Parallel()

	for _, sub := range []string{"send", "wait"} {
		ctx, cancel := context.WithCancel(context.Background())
		tw := newTimeoutWorld("working", appClaude, nil)
		tw.hook = func(ctx context.Context, args []string) ([]byte, bool, error) {
			if c, _ := commandOf(args); c != "ls" {
				return nil, false, nil
			}
			cancel()
			<-ctx.Done()
			return nil, true, ctx.Err()
		}
		code, stdout, _ := runAgentWith(ctx, tw.runner, sub, subArgs(sub, "--timeout", "1h")...)
		cancel()
		assert.Equal(t, 4, code)
		assert.NotContains(t, stdout, "timeout")
	}
}

func TestAgentSend_DeadlineBetweenTextAndEnterStillSendsEnter(t *testing.T) {
	t.Parallel()

	tw := newTimeoutWorld("idle", appClaude, nil)
	var statusCtx context.Context
	tw.hook = func(ctx context.Context, args []string) ([]byte, bool, error) {
		c, s := commandOf(args)
		switch {
		case c == "block" && s == "call":
			statusCtx = ctx
		case c == "send":
			<-statusCtx.Done()
		}
		return nil, false, nil
	}
	code, stdout, stderr := tw.run(t, "send", subArgs("send", "--timeout", "300ms", "--stuck", "0")...)
	assert.Equal(t, 5, code, stderr)
	assert.Equal(t, "timeout\nmsg: no end of turn within 300ms\ntyped: unconfirmed\n", stdout)
	assert.Equal(t, "send:go key:enter", strings.Join(tw.sent(), " "))
}

func TestAgentSend_WaitsForTheEarlierTurnThenTypesOnce(t *testing.T) {
	t.Parallel()

	for _, app := range []string{appClaude, appOther} {
		tests := []struct {
			name   string
			end    []byte
			after  []byte
			code   int
			stdout string
		}{
			{"idle", statusEvent(paneID, "", "idle", "", ""), statusEvent(paneID, "", "done", "", ""), 0, "done\n"},
			{"done", statusEvent(paneID, "", "done", "", ""), statusEvent(paneID, "", "idle", "", ""), 0, "idle\n"},
			{"error", statusEvent(paneID, "", "error", "", ""), statusEvent(paneID, "", "error", "", "boom"), 7, "error\nmsg: boom\n"},
		}
		for _, tc := range tests {
			tw := newTimeoutWorld("working", app, nil)
			consumedAtSend := -1
			tw.hook = func(_ context.Context, args []string) ([]byte, bool, error) {
				if c, _ := commandOf(args); c == "send" {
					consumedAtSend = tw.proc.Consumed()
				}
				return nil, false, nil
			}
			tw.pushed = [][]byte{statusEvent(otherPane, "", "done", "", ""), tc.end}
			tw.onKey = func(w *world, _ string) {
				w.proc.Push(statusEvent(paneID, "", "working", "", ""), tc.after)
			}
			code, stdout, stderr := tw.run(t, "send", subArgs("send", "--stuck", "0")...)
			assert.Equal(t, tc.code, code, "%s %s: %s", app, tc.name, stderr)
			assert.Equal(t, tc.stdout, stdout)
			assert.Equal(t, "send:go key:enter", strings.Join(tw.sent(), " "))
			assert.Equal(t, 1, consumedAtSend, "%s %s: typed before the earlier turn's end event was read", app, tc.name)
		}

		tw := newTimeoutWorld("blocked", app, nil)
		tw.status = statusReply(appRecordWith("blocked", app, "permission", "Allow?"))
		code, stdout, stderr := tw.run(t, "send", subArgs("send")...)
		assert.Equal(t, 1, code)
		assert.Empty(t, stdout)
		assert.Contains(t, stderr, "a1 is blocked: permission Allow?")
		assert.Empty(t, tw.sent(), "a root that is blocked at the start-of-command read gets nothing typed")

		tw = newTimeoutWorld("working", app, nil)
		tw.pushed = [][]byte{statusEvent(paneID, "", "blocked", "permission", "Allow?")}
		code, stdout, _ = tw.run(t, "send", subArgs("send")...)
		assert.Equal(t, 6, code)
		assert.Equal(t, "blocked\nkind: permission\nmsg: Allow?\ntyped: unconfirmed\n", stdout)
		assert.Equal(t, "send:go key:enter", strings.Join(tw.sent(), " "))

		for _, closed := range [][]byte{closedEvent(paneID), exitedEvent(paneID)} {
			tw = newTimeoutWorld("working", app, nil)
			tw.pushed = [][]byte{closed}
			code, _, stderr = tw.run(t, "send", subArgs("send")...)
			assert.Equal(t, 3, code, stderr)
			assert.Equal(t, "send:go key:enter", strings.Join(tw.sent(), " "), "the text is typed before the pane is followed")
		}
	}
}

func TestAgentSendWait_StuckWhenTheScreenStopsChanging(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		app    string
		screen func(int) string
	}{
		{"claude-code E2: glyph and times change, tokens constant", appClaude, e2Screen},
		{"claude-code E3: identical", appClaude, e3Screen},
		{"other app: generic rule on an invented screen", appOther, otherScreen},
	}
	for _, tc := range tests {
		for _, sub := range []string{"wait", "send"} {
			t.Run(tc.name+"/"+sub, func(t *testing.T) {
				t.Parallel()
				tw := newTimeoutWorld("working", tc.app, tc.screen)
				code, stdout, stderr := tw.run(t, sub, subArgs(sub, "--stuck", "100ms")...)
				assert.Equal(t, 5, code, stderr)
				want := "stuck\nmsg: no progress on the pane for 100ms\n"
				if sub == "send" {
					want = "stuck\nmsg: no progress on the pane for 100ms; the text is typed and waits behind the earlier turn: do not send it again\ntyped: unconfirmed\n"
				}
				assert.Equal(t, want, stdout)
				if sub == "send" {
					assert.Equal(t, "send:go key:enter", strings.Join(tw.sent(), " "))
				} else {
					assert.Empty(t, tw.sent())
				}
			})
		}
	}
}

func TestAgentSend_StuckAfterTheTurnStartedReportsTyped(t *testing.T) {
	t.Parallel()

	tw := newTimeoutWorld("idle", appClaude, e3Screen)
	tw.onKey = func(w *world, _ string) {
		w.proc.Push(statusEvent(paneID, "", "working", "", ""))
	}
	code, stdout, stderr := tw.run(t, "send", subArgs("send", "--stuck", "100ms")...)
	assert.Equal(t, 5, code, stderr)
	assert.Equal(t, "stuck\nmsg: no progress on the pane for 100ms\ntyped: yes\n", stdout)
	log := tw.log
	require.NotEmpty(t, log)
	assert.Equal(t, []string{"send:go", "key:enter"}, log[:2])
}

const busyUnconfirmedMsg = "utena: send: typed while the turn was running; no new turn started within 100ms; it may have been taken into that turn; read the pane (utena pane capture) before sending again (typed: unconfirmed)\n"

const unconfirmedMsg = "utena: send: the text was typed but no turn started within 100ms; it may have been submitted. Read the pane (utena pane capture) before sending again\n"

func TestAgentSend_NoTurnStartingIsUnconfirmedExitFourNeverStuck(t *testing.T) {
	t.Parallel()

	screens := map[string]func(int) string{"silent": e3Screen, "changing": e2Screen}
	for _, app := range []string{appClaude, appOther} {
		for name, screen := range screens {
			t.Run(app+"/"+name, func(t *testing.T) {
				t.Parallel()
				tw := newTimeoutWorld("idle", app, screen)
				code, stdout, stderr := tw.run(t, "send", subArgs("send", "--stuck", "100ms")...)
				assert.Equal(t, 4, code, stderr)
				assert.Empty(t, stdout)
				assert.Equal(t, unconfirmedMsg, stderr)
				assert.Equal(t, "send:go key:enter", strings.Join(tw.sent(), " "))
			})
		}
	}
}

func TestAgentSend_NoTurnStartingWithStuckOffIsUnconfirmedAfterTheWindowNotBefore(t *testing.T) {
	t.Parallel()

	tw := newTimeoutWorld("idle", appClaude, nil)
	code, stdout, stderr := tw.run(t, "send", subArgs("send", "--timeout", "300ms", "--stuck", "0")...)
	assert.Equal(t, 5, code, stderr)
	assert.Equal(t, "timeout\nmsg: no end of turn within 300ms\ntyped: unconfirmed\n", stdout)
}

func TestAgentSend_AnEarlierTurnsWorkingDoesNotConfirmTheNewOne(t *testing.T) {
	t.Parallel()

	tw := newTimeoutWorld("working", appClaude, nil)
	tw.pushed = [][]byte{statusEvent(paneID, "", "working", "", ""), statusEvent(paneID, "", "idle", "", "")}
	code, stdout, stderr := tw.run(t, "send", subArgs("send", "--timeout", "300ms", "--stuck", "0")...)
	assert.Equal(t, 5, code, stderr)
	assert.Equal(t, "timeout\nmsg: no end of turn within 300ms\ntyped: unconfirmed\n", stdout)

	tw = newTimeoutWorld("working", appClaude, e3Screen)
	tw.pushed = [][]byte{statusEvent(paneID, "", "working", "", ""), statusEvent(paneID, "", "idle", "", "")}
	code, stdout, stderr = tw.run(t, "send", subArgs("send", "--stuck", "100ms")...)
	assert.Equal(t, 4, code, stderr)
	assert.Empty(t, stdout)
	assert.Equal(t, busyUnconfirmedMsg, stderr)
	assert.Equal(t, "send:go key:enter", strings.Join(tw.sent(), " "))
}

func TestAgentSend_ABusySendWithNoNewTurnAfterTheEarlierEndKeepsExitFourWithTheBusyWording(t *testing.T) {
	t.Parallel()

	for _, app := range []string{appClaude, appOther} {
		tw := newTimeoutWorld("working", app, nil)
		tw.pushed = [][]byte{statusEvent(paneID, "", "idle", "", "")}
		code, stdout, stderr := tw.run(t, "send", subArgs("send", "--stuck", "100ms")...)
		assert.Equal(t, 4, code, stderr)
		assert.Empty(t, stdout)
		assert.Equal(t, busyUnconfirmedMsg, stderr)
		assert.Equal(t, "send:go key:enter", strings.Join(tw.sent(), " "))

		tw = newTimeoutWorld("idle", app, nil)
		code, stdout, stderr = tw.run(t, "send", subArgs("send", "--stuck", "100ms")...)
		assert.Equal(t, 4, code, stderr)
		assert.Empty(t, stdout)
		assert.Equal(t, unconfirmedMsg, stderr, "an idle root keeps today's wording: the busy field picks the message")
	}
}

func TestAgentSend_BlockedAfterTheTurnStartedHasTypedYesAndTheHintWaitHasNone(t *testing.T) {
	t.Parallel()

	tw := newTimeoutWorld("idle", appClaude, nil)
	tw.onKey = func(w *world, _ string) {
		w.proc.Push(statusEvent(paneID, "", "working", "", ""), statusEvent(paneID, "", "blocked", "permission", "Allow?"))
	}
	code, stdout, stderr := tw.run(t, "send", subArgs("send", "--stuck", "0")...)
	assert.Equal(t, 6, code)
	assert.Equal(t, "blocked\nkind: permission\nmsg: Allow?\ntyped: yes\n", stdout)
	assert.Equal(t, "utena: agent send: a1 is blocked (permission): read its pane (utena pane capture -w demo -b a1), answer it (utena pane send), then utena agent wait -w demo a1\n", stderr)

	tw = newTimeoutWorld("working", appClaude, nil)
	tw.pushed = [][]byte{statusEvent(paneID, "", "blocked", "permission", "Allow?")}
	code, stdout, stderr = tw.run(t, "wait", subArgs("wait", "--stuck", "0")...)
	assert.Equal(t, 6, code)
	assert.Equal(t, "blocked\nkind: permission\nmsg: Allow?\n", stdout)
	assert.Empty(t, stderr)
}

func TestAgentWait_ProgressIsNotStuck(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		app    string
		screen func(int) string
	}{
		{"claude-code: tokens rising", appClaude, func(i int) string { return claudeWorking("✻", "30s", fmt.Sprint(91+i)) }},
		{"claude-code: new output lines", appClaude, func(i int) string {
			return strings.Repeat("tool output\n", i) + e3Screen(i)
		}},
		{"other app: generic rule on an invented screen, new output line", appOther, func(i int) string {
			return strings.Repeat("output\n", i) + otherScreen(i)
		}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			tw := newTimeoutWorld("working", tc.app, tc.screen)
			done := make(chan struct{})
			go func() {
				defer close(done)
				assert.Eventually(t, func() bool { return tw.captureCount() >= 8 }, testsupport.PatientTimeout, time.Millisecond)
				tw.proc.Push(statusEvent(paneID, "", "done", "", ""))
			}()
			code, stdout, stderr := tw.run(t, "wait", subArgs("wait", "--stuck", "500ms")...)
			<-done
			assert.Equal(t, 0, code, stderr)
			assert.Equal(t, "done\n", stdout)
		})
	}
}

func TestAgentSendWait_StateEventBeforeTheThresholdGivesTheNormalResult(t *testing.T) {
	t.Parallel()

	for _, app := range []string{appClaude, appOther} {
		tw := newTimeoutWorld("working", app, e3Screen)
		tw.pushed = [][]byte{statusEvent(paneID, "", "done", "", "")}
		code, stdout, stderr := tw.run(t, "wait", subArgs("wait", "--stuck", "1h")...)
		assert.Equal(t, 0, code, stderr)
		assert.Equal(t, "done\n", stdout)
	}
}

func TestAgentSendWait_StuckZeroNeverCaptures(t *testing.T) {
	t.Parallel()

	tw := newTimeoutWorld("working", appClaude, e3Screen)
	tw.pushed = [][]byte{statusEvent(paneID, "", "done", "", "")}
	code, _, stderr := tw.run(t, "wait", subArgs("wait", "--stuck", "0")...)
	assert.Equal(t, 0, code, stderr)
	assert.Equal(t, 0, tw.captureCount())

	tw = newTimeoutWorld("idle", appClaude, e3Screen)
	code, stdout, stderr := tw.run(t, "wait", subArgs("wait")...)
	assert.Equal(t, 0, code, stderr)
	assert.Equal(t, "idle\n", stdout)
	assert.Equal(t, 0, tw.captureCount())
	assert.Empty(t, callsOf(tw.runner, "capture"))
}

func TestAgentWait_ALatePollThatSeesAChangeIsNotStuck(t *testing.T) {
	t.Parallel()

	tw := newTimeoutWorld("working", appClaude, func(i int) string {
		if i == 0 {
			return e3Screen(0)
		}
		return "changed\n" + e3Screen(0)
	})
	tw.hook = func(ctx context.Context, args []string) ([]byte, bool, error) {
		if c, _ := commandOf(args); c == "capture" && tw.captureCount() == 1 {
			select {
			case <-time.After(300 * time.Millisecond):
			case <-ctx.Done():
			}
		}
		return nil, false, nil
	}
	code, stdout, stderr := tw.run(t, "wait", subArgs("wait", "--stuck", "100ms")...)
	assert.Equal(t, 5, code, stderr)
	assert.Equal(t, "stuck\nmsg: no progress on the pane for 100ms\n", stdout)
	assert.GreaterOrEqual(t, tw.captureCount(), 4)
}

func TestAgentWait_ForWinsAgainstStuckWhenBothExpire(t *testing.T) {
	t.Parallel()

	tw := newTimeoutWorld("working", appClaude, e3Screen)
	tw.hook = func(ctx context.Context, args []string) ([]byte, bool, error) {
		if c, _ := commandOf(args); c == "capture" && tw.captureCount() == 1 {
			<-ctx.Done()
			return []byte(e3Screen(0)), true, nil
		}
		return nil, false, nil
	}
	code, stdout, stderr := tw.run(t, "wait", subArgs("wait", "--timeout", "200ms", "--stuck", "100ms")...)
	assert.Equal(t, 5, code, stderr)
	assert.Equal(t, "timeout\nmsg: no end of turn within 200ms\n", stdout)
}

func TestAgentSendWait_DefaultStuckIsTwelveMinutes(t *testing.T) {
	t.Parallel()

	assert.Equal(t, 12*time.Minute, workspace.DefaultStuck)
	for _, sub := range []string{"send", "wait"} {
		tw := newTimeoutWorld("idle", appClaude, nil)
		ctx, cancel := context.WithTimeout(context.Background(), testsupport.PatientTimeout)
		code, stdout, _ := runAgentWith(ctx, tw.runner, sub, "--help")
		cancel()
		assert.Equal(t, 0, code)
		assert.Contains(t, stdout, "--stuck duration")
		assert.Contains(t, stdout, "(default 12m0s)")
		assert.Empty(t, tw.runner.Calls())
	}
}

func TestAgentSend_StuckClockRestartsAfterTyping(t *testing.T) {
	t.Parallel()

	tw := newTimeoutWorld("working", appClaude, e3Screen)
	done := make(chan struct{})
	go func() {
		defer close(done)
		assert.Eventually(t, func() bool { return tw.captureCount() >= 3 }, testsupport.PatientTimeout, time.Millisecond)
		tw.proc.Push(statusEvent(paneID, "", "idle", "", ""), statusEvent(paneID, "", "working", "", ""))
		assert.Eventually(t, func() bool { return tw.captureCount() >= 7 }, testsupport.PatientTimeout, time.Millisecond)
		tw.proc.Push(statusEvent(paneID, "", "done", "", ""))
	}()
	code, stdout, stderr := tw.run(t, "send", subArgs("send", "--stuck", "1s")...)
	<-done
	assert.Equal(t, 0, code, stderr)
	assert.Equal(t, "done\n", stdout)
	assert.Equal(t, "send:go key:enter", strings.Join(tw.sent(), " "))
}

func fixtureStatus(t *testing.T, name, app string) string {
	t.Helper()
	return strings.ReplaceAll(string(rex.Fixture(t, name)), "claude-code", app)
}

func isStatusRead(args []string) bool {
	c, s := commandOf(args)
	return c == "block" && s == "call"
}

func statusReads(tw *timeoutWorld) int {
	n := 0
	for _, call := range tw.runner.Calls() {
		if isStatusRead(call) {
			n++
		}
	}
	return n
}

func TestAgentSendWait_WorkRunningWidensTheStuckLimitToTwentyTimesTheFlag(t *testing.T) {
	t.Parallel()

	const stuck2s = "msg: no progress on the pane for 2s"
	for _, fixture := range []string{"status-bg-shell-turn-ended", "status-bg-shell-and-tool"} {
		tw := newTimeoutWorld("working", appClaude, e3Screen)
		tw.status = fixtureStatus(t, fixture, appClaude)
		start := time.Now()
		code, stdout, stderr := tw.run(t, "wait", subArgs("wait", "--stuck", "100ms")...)
		assert.Equal(t, 5, code, stderr)
		assert.Equal(t, "stuck\n"+stuck2s+"\n", stdout, fixture)
		assert.GreaterOrEqual(t, time.Since(start), 2*time.Second, "%s: stuck must not come at the flag's own 100ms", fixture)

		tw = newTimeoutWorld("working", appClaude, e3Screen)
		tw.status = fixtureStatus(t, fixture, appClaude)
		code, stdout, stderr = tw.run(t, "send", subArgs("send", "--stuck", "100ms")...)
		assert.Equal(t, 5, code, stderr)
		assert.Equal(t, "stuck\n"+stuck2s+"; the text is typed and waits behind the earlier turn: do not send it again\ntyped: unconfirmed\n", stdout, fixture)
	}
}

func TestAgentSend_ARootThatIsDoneWithAShellRunningGetsTheWiderLimitForThePromptsTurn(t *testing.T) {
	t.Parallel()

	tw := newTimeoutWorld("idle", appClaude, e3Screen)
	tw.status = fixtureStatus(t, "status-bg-shell-root-done", appClaude)
	tw.onKey = func(w *world, _ string) { w.proc.Push(statusEvent(paneID, "", "working", "", "")) }
	start := time.Now()
	code, stdout, stderr := tw.run(t, "send", subArgs("send", "--stuck", "100ms")...)
	assert.Equal(t, 5, code, stderr)
	assert.Equal(t, "stuck\nmsg: no progress on the pane for 2s\ntyped: yes\n", stdout)
	assert.GreaterOrEqual(t, time.Since(start), 2*time.Second)

	tw = newTimeoutWorld("done", appClaude, e3Screen)
	tw.onKey = func(w *world, _ string) { w.proc.Push(statusEvent(paneID, "", "working", "", "")) }
	code, stdout, stderr = tw.run(t, "send", subArgs("send", "--stuck", "100ms")...)
	assert.Equal(t, 5, code, stderr)
	assert.Equal(t, "stuck\nmsg: no progress on the pane for 100ms\ntyped: yes\n", stdout, "a root-only status keeps the flag's own limit")
}

func TestAgentWait_ARootThatIsWorkingWithNoOtherRecordIsStuckAtTheFlag(t *testing.T) {
	t.Parallel()

	tw := newTimeoutWorld("working", appClaude, e3Screen)
	code, stdout, stderr := tw.run(t, "wait", subArgs("wait", "--stuck", "100ms")...)
	assert.Equal(t, 5, code, stderr)
	assert.Equal(t, "stuck\nmsg: no progress on the pane for 100ms\n", stdout)
}

func TestAgentWait_AChangingScreenIsNeverStuckWhileWorkRuns(t *testing.T) {
	t.Parallel()

	tw := newTimeoutWorld("working", appClaude, func(i int) string { return fmt.Sprintf("tick %d", i) })
	tw.status = fixtureStatus(t, "status-bg-shell-turn-ended", appClaude)
	code, stdout, stderr := tw.run(t, "wait", subArgs("wait", "--stuck", "100ms", "--timeout", "700ms")...)
	assert.Equal(t, 5, code, stderr)
	assert.Equal(t, "timeout\nmsg: no end of turn within 700ms\n", stdout)
}

func TestAgentWait_AnotherAppKeepsTheFlagAndMakesNoSecondStatusRead(t *testing.T) {
	t.Parallel()

	tw := newTimeoutWorld("working", appOther, otherScreen)
	tw.status = fixtureStatus(t, "status-bg-shell-turn-ended", appOther)
	code, stdout, stderr := tw.run(t, "wait", subArgs("wait", "--stuck", "100ms")...)
	assert.Equal(t, 5, code, stderr)
	assert.Equal(t, "stuck\nmsg: no progress on the pane for 100ms\n", stdout)
	assert.Equal(t, 1, statusReads(tw), "only the start-of-command read")
}

func TestAgentWait_StuckZeroWithWorkRunningReadsStatusOnlyAtTheStart(t *testing.T) {
	t.Parallel()

	tw := newTimeoutWorld("working", appClaude, e3Screen)
	tw.status = fixtureStatus(t, "status-bg-shell-turn-ended", appClaude)
	tw.pushed = [][]byte{statusEvent(paneID, "", "done", "", "")}
	code, _, stderr := tw.run(t, "wait", subArgs("wait", "--stuck", "0")...)
	assert.Equal(t, 0, code, stderr)
	assert.Equal(t, 0, tw.captureCount())
	assert.Equal(t, 1, statusReads(tw))
}

func TestAgentWait_AFailedStatusReadAtTheDecisionIsTheStatusStepNotStuck(t *testing.T) {
	t.Parallel()

	tw := newTimeoutWorld("working", appClaude, e3Screen)
	reads := 0
	tw.hook = func(_ context.Context, args []string) ([]byte, bool, error) {
		if isStatusRead(args) {
			reads++
			if reads > 1 {
				return nil, true, errors.New("boom")
			}
		}
		return nil, false, nil
	}
	code, stdout, stderr := tw.run(t, "wait", subArgs("wait", "--stuck", "100ms")...)
	assert.Equal(t, 4, code, stderr)
	assert.Empty(t, stdout)
	assert.Contains(t, stderr, "status")

	tw = newTimeoutWorld("working", appClaude, e3Screen)
	reads = 0
	tw.hook = func(ctx context.Context, args []string) ([]byte, bool, error) {
		if isStatusRead(args) {
			reads++
			if reads > 1 {
				<-ctx.Done()
				return nil, true, ctx.Err()
			}
		}
		return nil, false, nil
	}
	code, stdout, stderr = tw.run(t, "wait", subArgs("wait", "--stuck", "100ms", "--timeout", "500ms")...)
	assert.Equal(t, 5, code, stderr)
	assert.Contains(t, stdout, "(during status)")
}

func TestAgentWait_ARootThatIsDoneWithAShellRunningEndsAtOnceWithNoCapture(t *testing.T) {
	t.Parallel()

	tw := newTimeoutWorld("done", appClaude, e3Screen)
	tw.status = fixtureStatus(t, "status-bg-shell-root-done", appClaude)
	code, stdout, stderr := tw.run(t, "wait", subArgs("wait", "--stuck", "100ms")...)
	assert.Equal(t, 0, code, stderr)
	assert.Equal(t, "done\n", stdout)
	assert.Equal(t, 0, tw.captureCount())
}

func TestAgentWait_TheLimitFallsBackToTheFlagWhenTheWorkRecordGoesAway(t *testing.T) {
	t.Parallel()

	tw := newTimeoutWorld("working", appClaude, e3Screen)
	tw.status = fixtureStatus(t, "status-bg-shell-turn-ended", appClaude)
	reads := 0
	tw.hook = func(_ context.Context, args []string) ([]byte, bool, error) {
		if isStatusRead(args) {
			reads++
			// The start-of-command read and the first poll see the shell; later reads do not.
			if reads > 2 {
				return []byte(statusReply(appRecord("working", appClaude))), true, nil
			}
		}
		return nil, false, nil
	}
	start := time.Now()
	code, stdout, stderr := tw.run(t, "wait", subArgs("wait", "--stuck", "300ms")...)
	assert.Equal(t, 5, code, stderr)
	assert.Equal(t, "stuck\nmsg: no progress on the pane for 300ms\n", stdout)
	assert.Less(t, time.Since(start), 5*time.Second, "the limit fell back from 6s to the flag's 300ms")
}
