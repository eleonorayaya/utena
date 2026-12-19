package main

import (
	"slices"
	"testing"

	"github.com/eleonorayaya/utena/internal/rex"
	"github.com/eleonorayaya/utena/internal/workspace"
)

// A started workspace has a turn-watch pane that runs the watcher in a loop, and the watcher it runs
// reports a turn that ends with nobody waiting exactly once and a turn a call waited on not at all.
func TestTurnWatch_StartLaunchesTheWatcherWhichReportsOnlyAnUnwaitedTurn(t *testing.T) {
	t.Parallel()

	w, files := startWorld(nil)
	runner := w.runner()
	code, _, stderr := runWith(t, runner, files, longLimit, "workspace", "start", "demo")
	equal(t, 0, code, stderr)
	var panes [][]string
	for _, call := range callsOf(runner, "run") {
		if i := slices.Index(call, "--label"); i >= 0 && call[i+1] == workspace.WatchLabel {
			panes = append(panes, call)
		}
	}
	if len(panes) != 1 {
		t.Fatalf("want one %s pane, got %q", workspace.WatchLabel, panes)
	}
	equal(t, []string{"--", "sh", "-c", workspace.WatchLoop, "sh", "demo"}, panes[0][slices.Index(panes[0], "--"):])

	unwaited := watchRun(t, "demo.lead", "", nil, working(a1Pane), ended(a1Pane, "done"))
	equal(t, []string{wantReport, "key:enter"}, unwaited.w.sent(), "one report to the parent")

	waited := watchRun(t, "demo.lead", "", func(w *world) {
		w.scriptErr["claim"] = &rex.ExitError{Status: 10}
	}, working(a1Pane), ended(a1Pane, "done"))
	equal(t, []string(nil), waited.w.sent(), "a turn a call waited on delivers none")
}
