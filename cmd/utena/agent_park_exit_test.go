package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/rex"
	"github.com/eleonorayaya/utena/internal/workspace"
)

func parkSteps(runner *rex.FakeRunner) []string {
	var out []string
	for _, call := range runner.Calls() {
		cmd, _ := commandOf(call)
		switch {
		case cmd == "run" && slices.Contains(call, "--wait"):
			if kind := scriptKind(call); kind != "parked" {
				out = append(out, "script:"+kind)
			}
		case cmd == "send" || cmd == "send-key":
			out = append(out, cmd+":"+call[len(call)-1])
		}
	}
	return out
}

func (pw *parkWorld) exits(toolRunning bool) {
	dialog := false
	pw.w.onKey = func(w *world, key string) {
		if key != "enter" || !slices.Contains(w.log, "send:/exit") {
			return
		}
		switch {
		case dialog:
			w.statuses["block:c1"] = statusReply()
			w.screen = "parked c1: waiting for:\n"
		case toolRunning:
			dialog = true
			w.statuses["block:c1"] = wrapperRoot("done")
			w.screen = exitDialogScreen
		default:
			w.statuses["block:c1"] = statusReply()
		}
	}
}

func (pw *parkWorld) park(flags ...string) (int, string, string, *rex.FakeRunner) {
	pw.t.Helper()
	args := append([]string{"agent", "park", "-w", "ws", "c1"}, flags...)
	return pw.run(append(args, "--then", "go", "--", "--ready")...)
}

func TestAgentPark_AnIdleAgentGetsTheRequestThenTypedExitAndIsParked(t *testing.T) {
	t.Parallel()
	pw := newParkWorld(t)
	pw.exits(false)
	prompt := "it's \"done\" now; $(touch x)"

	code, stdout, stderr, runner := pw.run("agent", "park", "-w", "ws", "c1", "--then", prompt, "--", "--ready", "--tag", "a-b")

	assert.Equal(t, 0, code, stderr)
	assert.Equal(t, "c1\n", stdout)
	assert.Equal(t, []string{"script:park", "send:/exit", "send-key:enter"}, parkSteps(runner))
	runs := scriptRuns(runner)
	require.Len(t, runs, 1)
	i := slices.Index(runs[0], "-c")
	assert.Equal(t, workspace.ParkScript, runs[0][i+1])
	assert.Equal(t, []string{"sh", "ws", "c1", "--ready", "--tag", "a-b", prompt}, runs[0][i+2:])
	assert.NotContains(t, workspace.ParkScript, prompt)
	assert.Empty(t, callsOf(runner, "kill"))
}

func TestAgentPark_AToolRunningAtExitOpensTheDialogAndParkConfirmsIt(t *testing.T) {
	t.Parallel()
	for _, state := range []string{"working", "idle"} {
		t.Run(state, func(t *testing.T) {
			t.Parallel()
			pw := newParkWorld(t)
			pw.w.statuses["block:c1"] = wrapperRoot(state)
			pw.exits(true)

			code, stdout, stderr, runner := pw.park()

			assert.Equal(t, 0, code, stderr)
			assert.Equal(t, "c1\n", stdout)
			assert.Equal(t, []string{"script:park", "send:/exit", "send-key:enter", "send-key:enter"}, parkSteps(runner))
			assert.Contains(t, pw.w.log, "capture")
		})
	}
}

func TestAgentPark_TheDoneStateWhileTheDialogIsUpIsNotTheExitHavingFinished(t *testing.T) {
	t.Parallel()
	pw := newParkWorld(t)
	pw.limit = parkShortLimit
	pw.w.statuses["block:c1"] = wrapperRoot("done")
	pw.w.screen = exitDialogScreen

	code, stdout, stderr, runner := pw.park()

	assert.Equal(t, 4, code)
	assert.Empty(t, stdout)
	assert.Contains(t, stderr, "park: typed /exit but c1 is still running after 300ms; /exit may still end it; the request is kept")
	steps := parkSteps(runner)
	assert.Equal(t, []string{"script:park", "send:/exit"}, steps[:2])
	assert.Greater(t, strings.Count(strings.Join(steps, " "), "send-key:enter"), 1, "the dialog was confirmed")
	assert.NotContains(t, steps, "script:unpark")
}

func TestAgentPark_NoEnterIsSentWhenNoDialogIsShownAndTheRequestIsKept(t *testing.T) {
	t.Parallel()
	for _, state := range []string{"idle", "working", "done"} {
		t.Run(state, func(t *testing.T) {
			t.Parallel()
			pw := newParkWorld(t)
			pw.limit = parkShortLimit
			pw.w.statuses["block:c1"] = wrapperRoot(state)

			code, stdout, stderr, runner := pw.park()

			assert.Equal(t, 4, code)
			assert.Empty(t, stdout)
			assert.Contains(t, stderr, "c1 is still running after 300ms")
			assert.Equal(t, []string{"script:park", "send:/exit", "send-key:enter"}, parkSteps(runner))
		})
	}
}

func TestAgentPark_NoEnterIsSentWhereTheDialogIsNotLive(t *testing.T) {
	t.Parallel()
	transcript := "  ❯ 1. Exit and stop tasks\n    2. Stay\n    Enter to confirm\n" + strings.Repeat("  output line\n", 14) + "  ❯ draft text\n"
	tests := map[string]struct {
		root   string
		screen string
	}{
		"blocked with the dialog words on screen": {blockedRoot("permission", "approve Bash: ls"), exitDialogScreen},
		"the words high in the transcript":        {wrapperRoot("done"), transcript},
		"the words without a choice":              {wrapperRoot("done"), "  a diff mentions Exit and stop tasks here\n  ❯ \n"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			pw := newParkWorld(t)
			pw.limit = parkShortLimit
			pw.w.statusSeq["block:c1"] = []statusStep{{reply: wrapperRoot("idle")}, {reply: wrapperRoot("idle")}, {reply: tc.root}}
			pw.w.screen = tc.screen

			code, _, stderr, runner := pw.park()

			assert.Equal(t, 4, code)
			assert.Contains(t, stderr, "still running after 300ms")
			assert.Equal(t, []string{"script:park", "send:/exit", "send-key:enter"}, parkSteps(runner))
		})
	}
}

func TestAgentLs_AnAgentAtTheExitDialogShowsDoneNotBlocked(t *testing.T) {
	t.Parallel()
	pw := newParkWorld(t)
	pw.w.blocks = blocksOf("c1", "block:c1")
	pw.w.statuses["block:c1"] = wrapperRoot("done")
	pw.w.screen = exitDialogScreen

	code, stdout, stderr, _ := pw.run("agent", "ls", "-w", "ws")

	assert.Equal(t, 0, code, stderr)
	assert.Equal(t, [][]string{{"c1", "claude", "done", "-"}, {"impl", "claude", "stopped", "-"}, {"o1", "opencode", "stopped", "-"}}, rowsOf(stdout))
}

func TestAgentPark_ABlockedAgentIsRefusedWithNothingWrittenOrTyped(t *testing.T) {
	t.Parallel()
	pw := newParkWorld(t)
	pw.w.statuses["block:c1"] = blockedRoot("permission", "approve Bash: ls")

	code, stdout, stderr, runner := pw.park()

	assert.Equal(t, 1, code)
	assert.Empty(t, stdout)
	assert.Contains(t, stderr, "park: c1 is blocked: permission approve Bash: ls")
	assert.Empty(t, parkSteps(runner))
}

func TestAgentPark_AnAgentThatTurnsBlockedBetweenTheReadsHasItsRequestRemovedAndNothingTyped(t *testing.T) {
	t.Parallel()
	pw := newParkWorld(t)
	pw.w.statusSeq["block:c1"] = []statusStep{{reply: wrapperRoot("idle")}, {reply: blockedRoot("permission", "approve Bash: ls")}}

	code, stdout, stderr, runner := pw.park()

	assert.Equal(t, 1, code)
	assert.Empty(t, stdout)
	assert.Contains(t, stderr, "park: c1 is blocked: permission approve Bash: ls; the request was removed")
	assert.Equal(t, []string{"script:park", "script:unpark"}, parkSteps(runner))
}

func TestAgentPark_AnAgentThatEndedBetweenTheReadsIsNotTypedInto(t *testing.T) {
	t.Parallel()
	pw := newParkWorld(t)
	pw.w.statusSeq["block:c1"] = []statusStep{{reply: wrapperRoot("idle")}, {reply: statusReply()}}

	code, stdout, stderr, runner := pw.park()

	assert.Equal(t, 0, code, stderr)
	assert.Equal(t, "c1\n", stdout)
	assert.Equal(t, []string{"script:park"}, parkSteps(runner))
}

func TestAgentPark_NoRootRecordAndNoRequestFileIsExitFourWithTheRecoveryLine(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		extra []string
		want  string
	}{
		"no host": {nil, "park: c1 reports no status; if agent ls shows it unknown after a Rex restart, run: utena agent stop -w ws c1 && utena agent resume -w ws c1"},
		"a host":  {[]string{"-S", "host-a"}, "run: utena agent stop -w ws -S HOST c1 && utena agent resume -w ws -S HOST c1"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			pw := newParkWorld(t)
			pw.w.statuses["block:c1"] = statusReply(recordJSON("child", "working", "", ""))

			code, stdout, stderr, runner := pw.park(tc.extra...)

			assert.Equal(t, 4, code)
			assert.Empty(t, stdout)
			assert.Contains(t, stderr, tc.want)
			assert.NotContains(t, stderr, "host-a")
			assert.Empty(t, parkSteps(runner))
		})
	}
}

func TestAgentPark_FailuresBeforeTheExitIsTyped(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		setup func(*parkWorld)
		name  string
		code  int
		msg   string
		steps []string
	}{
		"an OpenCode agent":      {func(*parkWorld) {}, "o1", 2, "OpenCode agents can't be parked yet", nil},
		"a pane not running":     {func(pw *parkWorld) { pw.w.blocks = blocksOf("o1", "block:o1") }, "c1", 3, "panes: c1 is not running", nil},
		"a failed write":         {func(pw *parkWorld) { pw.w.scriptErr["park"] = &rex.ExitError{Status: 42} }, "c1", 4, "park: could not write the request on the host; nothing was typed into c1", []string{"script:park"}},
		"another script failure": {func(pw *parkWorld) { pw.w.scriptErr["park"] = &rex.ExitError{Status: 9} }, "c1", 4, "park:", []string{"script:park"}},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			pw := newParkWorld(t)
			tc.setup(pw)

			code, stdout, stderr, runner := pw.run("agent", "park", "-w", "ws", tc.name, "--then", "go", "--", "--ready")

			assert.Equal(t, tc.code, code, stderr)
			assert.Empty(t, stdout)
			assert.Contains(t, stderr, tc.msg)
			assert.Equal(t, tc.steps, parkSteps(runner))
		})
	}
}

func TestAgentPark_ATypingFailureRemovesTheRequest(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		setup func(*parkWorld)
		msg   string
		steps []string
	}{
		"send fails":     {func(pw *parkWorld) { pw.w.failOn["send"] = assert.AnError }, "park: could not type /exit into c1", []string{"script:park", "send:/exit", "script:unpark"}},
		"send-key fails": {func(pw *parkWorld) { pw.w.failOn["send-key"] = assert.AnError }, "park: /exit is typed in c1's input box but not submitted (the next Enter would end it unparked: run agent stop to clear the box)", []string{"script:park", "send:/exit", "send-key:enter", "script:unpark"}},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			pw := newParkWorld(t)
			tc.setup(pw)

			code, stdout, stderr, runner := pw.park()

			assert.Equal(t, 4, code)
			assert.Empty(t, stdout)
			assert.Contains(t, stderr, tc.msg)
			assert.Contains(t, stderr, "the request was removed")
			assert.Equal(t, tc.steps, parkSteps(runner))
		})
	}
}

func TestAgentPark_ARequestThatCannotBeRemovedSaysSo(t *testing.T) {
	t.Parallel()
	pw := newParkWorld(t)
	pw.w.failOn["send"] = assert.AnError
	pw.w.scriptErr["unpark"] = &rex.ExitError{Status: 1}

	code, _, stderr, _ := pw.park()

	assert.Equal(t, 4, code)
	assert.Contains(t, stderr, "the request file on the host could not be removed")
	assert.NotContains(t, stderr, "the request was removed")
}

func TestAgentPark_ARootThatGoesWithItsPaneIsEndedNotParkedAndTheRequestIsRemoved(t *testing.T) {
	t.Parallel()
	pw := newParkWorld(t)
	pw.w.onKey = func(w *world, key string) {
		w.statuses["block:c1"] = statusReply()
		w.blocks = blocksOf("o1", "block:o1")
	}

	code, stdout, stderr, runner := pw.park()

	assert.Equal(t, 4, code)
	assert.Empty(t, stdout)
	assert.Contains(t, stderr, "park: c1 was ended, not parked: its pane closed with claude (it has no wrapper loop); run: utena agent resume -w ws c1; the request was removed")
	assert.Equal(t, []string{"script:park", "send:/exit", "send-key:enter", "script:unpark"}, parkSteps(runner))
}

func TestAgentPark_FailuresWhileWaitingKeepTheRequest(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		setup func(*parkWorld)
		msg   string
		steps []string
	}{
		"a failing status read": {func(pw *parkWorld) {
			pw.w.statusSeq["block:c1"] = []statusStep{{reply: wrapperRoot("idle")}, {reply: wrapperRoot("idle")}, {err: assert.AnError}}
		}, "status:", []string{"script:park", "send:/exit", "send-key:enter"}},
		"a failing capture": {func(pw *parkWorld) { pw.w.failOn["capture"] = assert.AnError }, "capture:", []string{"script:park", "send:/exit", "send-key:enter"}},
		"a confirm that cannot be sent": {func(pw *parkWorld) {
			pw.w.statuses["block:c1"] = wrapperRoot("done")
			pw.w.screen = exitDialogScreen
			pw.w.keyFail[2] = assert.AnError
		}, "park: c1 shows the exit confirmation but Enter could not be sent; the request is kept; run agent stop to cancel", []string{"script:park", "send:/exit", "send-key:enter", "send-key:enter"}},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			pw := newParkWorld(t)
			tc.setup(pw)

			code, stdout, stderr, runner := pw.park()

			assert.Equal(t, 4, code)
			assert.Empty(t, stdout)
			assert.Contains(t, stderr, tc.msg)
			assert.Equal(t, tc.steps, parkSteps(runner))
		})
	}
}
