package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/rex"
	"github.com/eleonorayaya/utena/internal/testsupport"
	"github.com/eleonorayaya/utena/internal/workspace"
)

func flakyClient(t *testing.T, rw *utenaWorld, fail func(*http.Request) bool) *api.Client {
	t.Helper()
	target, err := url.Parse(rw.utena.URL)
	if err != nil {
		t.Fatal(err)
	}
	proxy := httputil.NewSingleHostReverseProxy(target)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if fail(r) {
			http.Error(w, "boom", http.StatusInternalServerError)
			return
		}
		proxy.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)
	return newTestClient(srv.URL, testsupport.PatientTimeout)
}

func newRunner(run func(script string) ([]byte, error)) *rex.FakeRunner {
	return stepFake{run: run}.runner()
}

func existsOnHost(script string) ([]byte, error) {
	if script == wantScript {
		return nil, &rex.ExitError{Status: 9, Stderr: "x\n"}
	}
	return nil, nil
}

func adoptionFiles() *workspace.FakeFiles {
	return &workspace.FakeFiles{
		Entries: []string{"scratch", "impl"},
		Contents: map[string]string{
			lifecycleStage + "/agents/impl":    claudeRec(claudeID),
			lifecycleStage + "/agents/scratch": ocRec,
		},
	}
}

func newOn(t *testing.T, rw *utenaWorld, runner *rex.FakeRunner, files *workspace.FakeFiles, args ...string) (int, string, string) {
	t.Helper()
	return runAppOn(context.Background(), rw.env, rw.client, runner, files, append([]string{"workspace", "new"}, args...)...)
}

func TestWorkspaceNew_TheRowTakesTheNameOfTheDashSHost(t *testing.T) {
	t.Parallel()
	rw := newUtenaWorld(t, "h")
	runner := newRunner(nil)

	code, stdout, stderr := newOn(t, rw, runner, &workspace.FakeFiles{}, "--host", "sock", "demo")

	equal(t, 0, code, stderr)
	equal(t, "~/utena/workspaces/demo/docs\n", stdout)
	equal(t, []string{"demo@sock"}, rw.workspaceRows())
	for _, call := range runner.Calls() {
		equal(t, []string{"--autostart=false", "-S", "unix:///x/r.sock"}, call[:3])
	}
}

func TestWorkspaceNew_WithoutDashSTheRowTakesClientHostAndRexIsThisMachines(t *testing.T) {
	t.Parallel()
	rw := newUtenaWorld(t, "host-b")
	runner := newRunner(nil)

	code, _, stderr := newOn(t, rw, runner, &workspace.FakeFiles{}, "demo")

	equal(t, 0, code, stderr)
	equal(t, []string{"demo@host-b"}, rw.workspaceRows())
	for _, call := range runner.Calls() {
		if slices.Contains(call, "-S") {
			t.Errorf("a call has -S: %q", call)
		}
	}
}

func TestWorkspaceNew_NeitherDashSNorClientHostExitsTwoAndTouchesNothing(t *testing.T) {
	t.Parallel()
	rw := newUtenaWorld(t, "")
	runner := newRunner(nil)

	code, stdout, stderr := newOn(t, rw, runner, &workspace.FakeFiles{}, "demo")

	equal(t, 2, code)
	equal(t, "", stdout)
	equal(t, "utena: no host for the workspace: pass --host HOST or run utena config set host NAME\n", stderr)
	equal(t, [][]string(nil), runner.Calls())
	equal(t, []string(nil), rw.workspaceRows())
}

func TestWorkspaceNew_AClientHostThatTheUtenaServerDoesNotHoldExitsTwoAndTouchesNothing(t *testing.T) {
	t.Parallel()
	rw := newUtenaWorld(t, "nosuch")
	runner := newRunner(nil)

	code, stdout, stderr := newOn(t, rw, runner, &workspace.FakeFiles{}, "demo")

	equal(t, 2, code)
	equal(t, "", stdout)
	equal(t, "utena: server: host nosuch is not on the utena server\n", stderr)
	equal(t, [][]string(nil), runner.Calls())
	equal(t, []string(nil), rw.workspaceRows())
}

func TestWorkspaceNew_ATakenNameExitsOneBeforeTheHostIsTouched(t *testing.T) {
	t.Parallel()
	rw := newUtenaWorld(t, "h", "demo")
	runner := newRunner(nil)

	code, stdout, stderr := newOn(t, rw, runner, &workspace.FakeFiles{}, "demo")

	equal(t, 1, code)
	equal(t, "", stdout)
	equal(t, "utena: server: workspace demo already exists\n", stderr)
	equal(t, [][]string(nil), runner.Calls())
	equal(t, []string{"demo@h"}, rw.workspaceRows())
}

func TestWorkspaceNew_AFailingDirectoryStepRemovesTheRow(t *testing.T) {
	t.Parallel()
	rw := newUtenaWorld(t, "h")
	runner := newRunner(runFailing(1, "boom\n"))

	code, stdout, stderr := newOn(t, rw, runner, &workspace.FakeFiles{}, "demo")

	equal(t, 4, code)
	equal(t, "", stdout)
	equal(t, "utena: create: boom\n", stderr)
	equal(t, []string(nil), rw.workspaceRows())
}

func TestWorkspaceNew_AFailedRowDeleteSaysTheRowWasLeftAndRmClearsIt(t *testing.T) {
	t.Parallel()
	rw := newUtenaWorld(t, "h")
	runner := newRunner(func(string) ([]byte, error) {
		rw.utena.Close()
		return nil, &rex.ExitError{Status: 1, Stderr: "boom\n"}
	})

	code, stdout, stderr := newOn(t, rw, runner, &workspace.FakeFiles{}, "demo")

	equal(t, 4, code)
	equal(t, "", stdout)
	if !strings.Contains(stderr, "the utena server's row for demo was left") || !strings.Contains(stderr, "workspace rm demo clears it") {
		t.Errorf("stderr %q", stderr)
	}
}

func TestWorkspaceNew_AnExistingDirectoryWithNoRowIsAdoptedAndItsAgentFilesImported(t *testing.T) {
	t.Parallel()
	rw := newUtenaWorld(t, "sock")
	files := adoptionFiles()
	runner := newRunner(existsOnHost)

	code, stdout, stderr := newOn(t, rw, runner, files, "--host", "sock", "demo")

	equal(t, 0, code, stderr)
	equal(t, "~/utena/workspaces/demo/docs\n", stdout)
	var scripts []string
	for _, call := range callsOf(runner, "run") {
		scripts = append(scripts, call[slices.Index(call, "-c")+1])
	}
	equal(t, []string{wantScript, wantReadRecordsScript}, scripts)
	equal(t, []string{"demo@sock"}, rw.workspaceRows())
	equal(t, []string{"demo/impl:claude:" + claudeID + ":{}", "demo/scratch:opencode:<null>:{}"}, rw.agentRows())

	w := newWorld()
	w.sessions = `{"sessions":[{"session_id":"s0","label":"boot"}]}`
	startRunner := w.runner()
	code, stdout, stderr = runWithUtena(t, rw, startRunner, &workspace.FakeFiles{}, longLimit, "workspace", "start", "demo")
	equal(t, 0, code, stderr)
	equal(t, "demo\n", stdout)
	runs := resumeRuns(startRunner)
	if len(runs) != 2 {
		t.Fatalf("runs %q", runs)
	}
	equal(t, []string{wantClaudeResume, "sh", "demo", "impl", claudeID}, runs[0][len(runs[0])-5:])
	equal(t, wantOpenCodeScript, runs[1][slices.Index(runs[1], "-c")+1])
	equal(t, []string{"sh", "demo", "scratch", "PORT", "--continue"}, withoutPort(t, runTail(t, runs[1])))
}

func TestWorkspaceNew_AnAdoptionSkipsAFileOfTheRemovedKindAndImportsTheRest(t *testing.T) {
	t.Parallel()
	rw := newUtenaWorld(t, "h")
	files := adoptionFiles()
	files.Entries = append(files.Entries, "old")
	files.Contents[lifecycleStage+"/agents/old"] = "kind=crush\nid=\n"

	code, stdout, stderr := newOn(t, rw, newRunner(existsOnHost), files, "demo")

	equal(t, 0, code, stderr)
	equal(t, "~/utena/workspaces/demo/docs\n", stdout)
	equal(t, []string{"demo/impl:claude:" + claudeID + ":{}", "demo/scratch:opencode:<null>:{}"}, rw.agentRows())
}

func TestWorkspaceNew_AnAdoptionStillRefusesAnUnknownKind(t *testing.T) {
	t.Parallel()
	rw := newUtenaWorld(t, "h")
	files := adoptionFiles()
	files.Contents[lifecycleStage+"/agents/scratch"] = "kind=gpt\nid=\n"

	code, _, stderr := newOn(t, rw, newRunner(existsOnHost), files, "demo")

	equal(t, 4, code)
	equal(t, "utena: records: scratch: unknown kind \"gpt\"\n", stderr)
	equal(t, []string(nil), rw.agentRows())
}

func TestWorkspaceNew_AnAdoptionThatCannotReadAFileFailsRemovesTheRowAndImportsNothing(t *testing.T) {
	t.Parallel()
	rw := newUtenaWorld(t, "h")
	files := adoptionFiles()
	files.Contents[lifecycleStage+"/agents/scratch"] = "nonsense\n"

	code, stdout, stderr := newOn(t, rw, newRunner(existsOnHost), files, "demo")

	equal(t, 4, code)
	equal(t, "", stdout)
	equal(t, "utena: records: scratch: unreadable line \"nonsense\"\n", stderr)
	equal(t, []string(nil), rw.workspaceRows())
	equal(t, []string(nil), rw.agentRows())

	files.Contents[lifecycleStage+"/agents/scratch"] = ocRec
	code, _, stderr = newOn(t, rw, newRunner(existsOnHost), files, "demo")
	equal(t, 0, code, stderr)
	equal(t, 2, len(rw.agentRows()), "a rerun starts over")
}

func TestWorkspaceNew_ASecondNewAfterAdoptionExitsOneAndImportsNothing(t *testing.T) {
	t.Parallel()
	rw := newUtenaWorld(t, "h")
	files := adoptionFiles()
	code, _, stderr := newOn(t, rw, newRunner(existsOnHost), files, "demo")
	equal(t, 0, code, stderr)
	before, calls := rw.agentRows(), len(files.Calls())

	runner := newRunner(existsOnHost)
	code, _, stderr = newOn(t, rw, runner, files, "demo")

	equal(t, 1, code)
	equal(t, "utena: server: workspace demo already exists\n", stderr)
	equal(t, before, rw.agentRows())
	equal(t, calls, len(files.Calls()))
	equal(t, [][]string(nil), runner.Calls())
}

func TestWorkspaceNew_AFailedImportRowDeleteSaysTheRowWasLeft(t *testing.T) {
	t.Parallel()
	rw := newUtenaWorld(t, "h")
	files := adoptionFiles()
	files.Contents[lifecycleStage+"/agents/scratch"] = "nonsense\n"
	runner := newRunner(func(script string) ([]byte, error) {
		if script == wantScript {
			return nil, &rex.ExitError{Status: 9, Stderr: "x\n"}
		}
		rw.utena.Close()
		return nil, nil
	})

	code, _, stderr := newOn(t, rw, runner, files, "demo")

	equal(t, 4, code)
	if !strings.Contains(stderr, "the utena server's row for demo was left") {
		t.Errorf("stderr %q", stderr)
	}
}

func rmWith(t *testing.T, rw *utenaWorld, client *api.Client, runner *rex.FakeRunner, args ...string) (int, string, string) {
	t.Helper()
	return runAppOn(context.Background(), rw.env, client, runner, &workspace.FakeFiles{}, append([]string{"workspace", "rm"}, args...)...)
}

func TestWorkspaceRm_DeletesTheCheckoutsTheRowAndItsAgents(t *testing.T) {
	t.Parallel()
	rw := newUtenaWorld(t, "h", "demo", "keep")
	rw.addAgent("demo", "impl", "claude", claudeID)
	rw.addAgent("keep", "impl", "opencode", "")
	usedBy(t, rw.utena, rw.client, "demo", "api")
	usedBy(t, rw.utena, rw.client, "keep", "web")

	code, stdout, stderr := rmWith(t, rw, rw.client, rmFake{}.runner(), "demo")

	equal(t, 0, code, stderr)
	equal(t, "demo\n", stdout)
	equal(t, []string{"keep@h"}, rw.workspaceRows())
	equal(t, []string{"keep/impl:opencode:<null>:{}"}, rw.agentRows())
	equal(t, []string{"keep/web"}, rw.utena.Rows(t))
}

func TestWorkspaceRm_ADirectoryThatIsGoneIsCleanedUpOnTheRowsOwnHost(t *testing.T) {
	t.Parallel()
	for name, args := range map[string][]string{"client.host": {"demo"}} {
		own := "host-a"
		rw := newUtenaWorld(t, own, "demo", "keep")
		rw.placeOn("demo", "host-a")
		rw.placeOn("keep", "host-a")
		rw.addAgent("demo", "impl", "claude", claudeID)
		usedBy(t, rw.utena, rw.client, "demo", "api")
		runner := rmFake{preflight: failWith(8, "")}.runner()

		code, stdout, stderr := rmWith(t, rw, rw.client, runner, args...)

		equal(t, 0, code, name+": "+stderr)
		equal(t, "demo\n", stdout, name)
		equal(t, []string{"keep@host-a"}, rw.workspaceRows(), name)
		equal(t, []string(nil), rw.agentRows(), name)
		equal(t, []string(nil), rw.utena.Rows(t), name)
		for _, id := range killed(runner.Calls()) {
			if id != stepID {
				t.Errorf("%s: killed %s", name, id)
			}
		}
	}
}

func TestWorkspaceRm_ARerunAfterAFailedUtenaServerStepFinishesTheCleanup(t *testing.T) {
	t.Parallel()
	rw := newUtenaWorld(t, "host-a", "demo")
	rw.addAgent("demo", "impl", "claude", claudeID)
	usedBy(t, rw.utena, rw.client, "demo", "api")
	var failRow atomic.Bool
	failRow.Store(true)
	flaky := flakyClient(t, rw, func(r *http.Request) bool {
		return failRow.Load() && r.Method == http.MethodDelete && r.URL.Path == "/workspaces/demo"
	})

	code, stdout, stderr := rmWith(t, rw, flaky, rmFake{preflight: failWith(8, "")}.runner(), "demo")

	equal(t, 4, code)
	equal(t, "", stdout)
	if !strings.Contains(stderr, "the utena server still lists it; run workspace rm demo again to finish") {
		t.Errorf("stderr %q", stderr)
	}
	equal(t, []string{"demo@host-a"}, rw.workspaceRows())
	equal(t, []string(nil), rw.utena.Rows(t), "the checkouts step came first and is done")

	failRow.Store(false)
	code, _, stderr = rmWith(t, rw, flaky, rmFake{preflight: failWith(8, "")}.runner(), "demo")

	equal(t, 0, code, stderr)
	equal(t, []string(nil), rw.workspaceRows())
	equal(t, []string(nil), rw.agentRows())
}

func TestWorkspaceRm_ADirectoryThatIsGoneOnAnotherHostChangesNothing(t *testing.T) {
	t.Parallel()
	for name, args := range map[string][]string{
		"another host":   {"demo"},
		"no client.host": {"demo"},
	} {
		own := "h"
		if name == "no client.host" {
			own = ""
		}
		rw := newUtenaWorld(t, own, "demo")
		rw.placeOn("demo", "host-a")
		rw.addAgent("demo", "impl", "claude", claudeID)
		usedBy(t, rw.utena, rw.client, "demo", "api")

		code, stdout, stderr := rmWith(t, rw, rw.client, rmFake{preflight: failWith(8, "")}.runner(), args...)

		equal(t, 3, code, name)
		equal(t, "", stdout, name)
		equal(t, "utena: preflight: workspace demo not found\n", stderr, name)
		equal(t, []string{"demo@host-a"}, rw.workspaceRows(), name)
		equal(t, 1, len(rw.agentRows()), name)
		equal(t, []string{"demo/api"}, rw.utena.Rows(t), name)
	}
}

func TestWorkspaceRm_WithNeitherARowNorADirectoryExitsThree(t *testing.T) {
	t.Parallel()
	rw := newUtenaWorld(t, "host-a")

	code, stdout, stderr := rmWith(t, rw, rw.client, rmFake{preflight: failWith(8, "")}.runner(), "demo")

	equal(t, 3, code)
	equal(t, "", stdout)
	equal(t, "utena: preflight: workspace demo not found\n", stderr)
}

func lsRunner(sessions map[string]string, failing ...string) *rex.FakeRunner {
	return &rex.FakeRunner{OnRun: func(args []string) ([]byte, error) {
		server := ""
		if i := slices.Index(args, "-S"); i >= 0 {
			server = args[i+1]
		}
		if verb(args) != "ls" {
			return nil, &rex.ExitError{Status: 5, Stderr: "unexpected call"}
		}
		if slices.Contains(failing, server) {
			return nil, &rex.ExitError{Status: 5, Stderr: "unreachable\n"}
		}
		return []byte(sessions[server]), nil
	}}
}

func lsIn(t *testing.T, rw *utenaWorld, runner *rex.FakeRunner, args ...string) (int, string, string) {
	t.Helper()
	return runAppOn(context.Background(), rw.env, rw.client, runner, &workspace.FakeFiles{}, append([]string{"workspace", "ls"}, args...)...)
}

func lsWorld(t *testing.T) *utenaWorld {
	t.Helper()
	rw := newUtenaWorld(t, "h", "alpha", "gamma")
	rw.placeOn("alpha", "host-a")
	rw.placeOn("gamma", "host-a")
	_, err := rw.client.AddWorkspace(context.Background(), "beta", "sock")
	if err != nil {
		t.Fatal(err)
	}
	return rw
}

func TestWorkspaceLs_ListsTheUtenaServersWorkspacesWithHostAndStateOneSessionListPerHost(t *testing.T) {
	t.Parallel()
	rw := lsWorld(t)
	runner := lsRunner(map[string]string{
		"hostA":            `{"sessions":[{"session_id":"s1","label":"gamma"}]}`,
		"unix:///x/r.sock": `{"sessions":[{"session_id":"s2","label":"other"}]}`,
	})

	code, stdout, stderr := lsIn(t, rw, runner)

	equal(t, 0, code, stderr)
	equal(t, "", stderr)
	equal(t, "NAME   HOST    STATE\nalpha  host-a  stopped\nbeta   sock    stopped\ngamma  host-a  running\n", stdout)
	equal(t, [][]string{
		{"--autostart=false", "-S", "hostA", "ls", "--json"},
		{"--autostart=false", "-S", "unix:///x/r.sock", "ls", "--json"},
	}, runner.Calls())
}

func TestWorkspaceLs_DashSFiltersToOneHostAndAnUnknownHostExitsTwo(t *testing.T) {
	t.Parallel()
	rw := lsWorld(t)
	runner := lsRunner(map[string]string{"hostA": `{"sessions":[{"session_id":"s1","label":"alpha"}]}`})

	code, stdout, stderr := lsIn(t, rw, runner, "--host", "host-a")

	equal(t, 0, code, stderr)
	equal(t, "NAME   HOST    STATE\nalpha  host-a  running\ngamma  host-a  stopped\n", stdout)
	equal(t, [][]string{{"--autostart=false", "-S", "hostA", "ls", "--json"}}, runner.Calls())

	runner = lsRunner(nil)
	code, stdout, stderr = lsIn(t, rw, runner, "--host", "nosuch")
	equal(t, 2, code)
	equal(t, "", stdout)
	if !strings.Contains(stderr, "nosuch") {
		t.Errorf("stderr %q", stderr)
	}
	equal(t, [][]string(nil), runner.Calls())
}

func TestWorkspaceLs_AnUnreachableHostShowsUnknownWarnsOnceAndExitsFourAfterPrintingEverything(t *testing.T) {
	t.Parallel()
	rw := lsWorld(t)
	runner := lsRunner(map[string]string{"unix:///x/r.sock": `{"sessions":[{"session_id":"s2","label":"beta"}]}`}, "hostA")

	code, stdout, stderr := lsIn(t, rw, runner)

	equal(t, 4, code)
	equal(t, "NAME   HOST    STATE\nalpha  host-a  unknown\nbeta   sock    running\ngamma  host-a  unknown\n", stdout)
	equal(t, 1, strings.Count(stderr, "\n"))
	if !strings.HasPrefix(stderr, "utena: host host-a: list: ") {
		t.Errorf("stderr %q", stderr)
	}
}

func TestWorkspaceLs_NeverStartsASessionOrRunsAScript(t *testing.T) {
	t.Parallel()
	rw := lsWorld(t)
	runner := lsRunner(nil)

	lsIn(t, rw, runner)

	for _, call := range runner.Calls() {
		equal(t, "ls", verb(call))
	}
}

func TestWorkspaceLs_AnEmptyUtenaServerPrintsNothingAndCallsNoRex(t *testing.T) {
	t.Parallel()
	rw := newUtenaWorld(t, "h")
	runner := lsRunner(nil)

	code, stdout, stderr := lsIn(t, rw, runner)

	equal(t, 0, code, stderr)
	equal(t, "", stdout)
	equal(t, [][]string(nil), runner.Calls())
}

func TestWorkspaceLs_NoServerSetExitsTwoWithNoRexCall(t *testing.T) {
	t.Parallel()
	runner := lsRunner(nil)

	code, stdout, stderr := runAppOn(context.Background(), testEnv(), unset(), runner, &workspace.FakeFiles{}, "workspace", "ls")

	equal(t, 2, code)
	equal(t, "", stdout)
	equal(t, noServerMessage, stderr)
	equal(t, [][]string(nil), runner.Calls())
}
