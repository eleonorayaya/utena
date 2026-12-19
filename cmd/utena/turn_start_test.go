package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/eleonorayaya/utena/internal/rex"
	"github.com/eleonorayaya/utena/internal/workspace"
)

func watchPaneRuns(runner *rex.FakeRunner) [][]string {
	var panes [][]string
	for _, call := range callsOf(runner, "run") {
		if i := slices.Index(call, "--label"); i >= 0 && call[i+1] == workspace.WatchLabel {
			panes = append(panes, call)
		}
	}
	return panes
}

func TestWorkspaceStart_OpensOneTurnWatchPaneThatRunsTheWatcherAgainAfterItExits(t *testing.T) {
	t.Parallel()

	w, files := startWorld(nil)
	runner := w.runner()
	code, _, stderr := runWith(t, runner, files, longLimit, "workspace", "start", "demo")
	equal(t, 0, code, stderr)
	panes := watchPaneRuns(runner)
	if len(panes) != 1 {
		t.Fatalf("want one %s pane, got %q", workspace.WatchLabel, panes)
	}
	tail := panes[0][slices.Index(panes[0], "--"):]
	equal(t, []string{"--", "sh", "-c"}, tail[:3])
	equal(t, []string{"sh", "demo"}, tail[4:])
	script := tail[3]
	for _, want := range []string{"while :;", `utena agent watch "$1"`, "sleep 5"} {
		if !strings.Contains(script, want) {
			t.Errorf("script %q lacks %q", script, want)
		}
	}
}

func TestWorkspaceStart_AFailedWatchPaneFailsTheStartAndKillsTheSession(t *testing.T) {
	t.Parallel()

	w, files := startWorld(map[string]string{"c1": claudeRec(claudeID)})
	runner := w.runner()
	inner := runner.OnRun
	runner.OnRun = func(args []string) ([]byte, error) {
		if cmd, _ := commandOf(args); cmd == "run" && slices.Contains(args, workspace.WatchLabel) {
			return nil, &rex.ExitError{Status: 5, Stderr: "boom\n"}
		}
		return inner(args)
	}
	code, stdout, stderr := runWith(t, runner, files, longLimit, "workspace", "start", "demo")
	equal(t, 4, code)
	equal(t, "", stdout)
	equal(t, "utena: start: boom\n", stderr)
	equal(t, 0, len(resumeRuns(runner)), "no agent is resumed")
	equal(t, 1, len(callsOf(runner, "kill")))
}

func TestTurnWatch_AnUnwaitedTurnEndIsReportedOnceAndAWaitedOneNot(t *testing.T) {
	t.Parallel()

	unwaited := watchRun(t, "demo.lead", "", nil, working(a1Pane), ended(a1Pane, "done"))
	equal(t, []string{wantReport, "key:enter"}, unwaited.w.sent())

	waited := watchRun(t, "demo.lead", "", func(w *world) {
		w.scriptErr["claim"] = &rex.ExitError{Status: 10}
	}, working(a1Pane), ended(a1Pane, "done"))
	equal(t, []string(nil), waited.w.sent())
}
