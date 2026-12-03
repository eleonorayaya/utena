package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/rex"
	"github.com/eleonorayaya/utena/internal/testsupport"
)

const noServerMessage = "utena: client.server is not set; run utena config set server URL\n"

func checkoutOn(t *testing.T, client *api.Client, runner *rex.FakeRunner, args ...string) (int, string, string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	return runWorkspaceCLIOn(ctx, client, runner, append([]string{"checkout"}, args...)...)
}

func rexCall(t *testing.T, runner *rex.FakeRunner) []string {
	t.Helper()
	var calls [][]string
	for _, c := range runner.Calls() {
		if verb(c) == "run" {
			calls = append(calls, c)
		}
	}
	if len(calls) != 1 {
		t.Fatalf("want one run call, got %d: %q", len(calls), runner.Calls())
	}
	return calls[0]
}

func TestWorkspaceCheckout_ByNameRecordsFirstAndRunsWithTheRecordedURLAndName(t *testing.T) {
	t.Parallel()
	fake, client := fakeServerClient(t)
	fake.AddRepo(t, "api", "https://h/o/api.git")
	runner := stepFake{ls: withNames("boot", "demo")}.runner()

	code, stdout, stderr := checkoutOn(t, client, runner, "-w", "demo", "api")

	equal(t, 0, code, stderr)
	equal(t, "~/utena/workspaces/demo/api\n", stdout)
	equal(t, "", stderr)
	equal(t, []string{"ls", "run"}, verbs(runner.Calls()))
	script := scriptOf(t, runner.Calls()[1])
	equal(t, []string{"--autostart=false", "run", "-s", "session:b", "--wait", "--focus=false", "--", "sh", "-c", script, "sh", "demo", "https://h/o/api.git", "api", "demo", ""}, runner.Calls()[1])
	equal(t, []string{"demo/api"}, fake.Rows(t))
}

func TestWorkspaceCheckout_ByNameWritesTheEntryBeforeTheHostStep(t *testing.T) {
	t.Parallel()
	fake, client := fakeServerClient(t)
	fake.AddRepo(t, "api", "/r/api")
	var rowsAtRun []string
	runner := stepFake{ls: withNames("demo"), run: func(string) ([]byte, error) {
		rowsAtRun = fake.Rows(t)
		return nil, nil
	}}.runner()

	code, _, stderr := checkoutOn(t, client, runner, "-w", "demo", "api")

	equal(t, 0, code, stderr)
	equal(t, []string{"demo/api"}, rowsAtRun)
}

func TestWorkspaceCheckout_UnknownNameExitsThreeWithNoRexCall(t *testing.T) {
	t.Parallel()
	fake, client := fakeServerClient(t)
	runner := &rex.FakeRunner{}

	code, stdout, stderr := checkoutOn(t, client, runner, "-w", "demo", "nope")

	equal(t, 3, code)
	equal(t, "", stdout)
	equal(t, "utena: checkout: repo nope is not known\n", stderr)
	equal(t, [][]string(nil), runner.Calls())
	equal(t, []string(nil), fake.Rows(t))
}

func TestWorkspaceCheckout_ARepoThatIsNeitherANameNorAURLExitsTwoWithNoCalls(t *testing.T) {
	t.Parallel()
	requests := 0
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { requests++ }))
	t.Cleanup(srv.Close)
	client := newTestClient(srv.URL, time.Second)

	for _, repo := range []string{"../x", "./x", "x y", "a/b", ""} {
		runner := &rex.FakeRunner{}
		code, stdout, stderr := checkoutOn(t, client, runner, "-w", "demo", "--", repo)
		equal(t, 2, code, repo)
		equal(t, "", stdout)
		if stderr == "" {
			t.Errorf("%q: no message", repo)
		}
		equal(t, [][]string(nil), runner.Calls(), repo)
	}
	equal(t, 0, requests)
}

func TestWorkspaceCheckout_ARepoThatIsNeitherANameNorAURLSaysSo(t *testing.T) {
	t.Parallel()
	runner := &rex.FakeRunner{}

	_, _, stderr := checkoutOn(t, unset(), runner, "-w", "demo", "--", "x y")

	equal(t, "utena: REPO \"x y\" must be a known repo's name or a git URL\n", stderr)
}

func TestWorkspaceCheckout_NoServerSetExitsTwoWithNoRexCall(t *testing.T) {
	t.Parallel()

	for _, repo := range []string{"api", "/abs/r", "https://h/o/r.git"} {
		runner := &rex.FakeRunner{}
		code, stdout, stderr := checkoutOn(t, unset(), runner, "-w", "demo", repo)
		equal(t, 2, code, repo)
		equal(t, "", stdout)
		equal(t, noServerMessage, stderr)
		equal(t, [][]string(nil), runner.Calls(), repo)
	}
}

func TestWorkspaceCheckout_AServiceFailureExitsFourWithNoRexCall(t *testing.T) {
	t.Parallel()
	down := testsupport.NewUtenaServer(t)
	down.Close()
	broken := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "boom", http.StatusInternalServerError)
	}))
	t.Cleanup(broken.Close)

	for name, client := range map[string]*api.Client{
		"down":   newTestClient(down.URL, 5*time.Second),
		"broken": newTestClient(broken.URL, 5*time.Second),
	} {
		for _, repo := range []string{"api", "/abs/r"} {
			runner := &rex.FakeRunner{}
			code, stdout, stderr := checkoutOn(t, client, runner, "-w", "demo", repo)
			equal(t, 4, code, name+" "+repo)
			equal(t, "", stdout)
			if stderr == "" {
				t.Errorf("%s %s: no message", name, repo)
			}
			equal(t, [][]string(nil), runner.Calls(), name+" "+repo)
		}
	}
}

func TestWorkspaceCheckout_AURLEqualToAKnownReposURLRunsLikeItsNameAndRecordsTheCheckout(t *testing.T) {
	t.Parallel()
	fake, client := fakeServerClient(t)
	fake.AddRepo(t, "mine", "https://h/o/theirs.git")
	byName := stepFake{ls: withNames("demo")}.runner()
	byURL := stepFake{ls: withNames("demo")}.runner()

	code, nameOut, stderr := checkoutOn(t, client, byName, "-w", "demo", "mine")
	equal(t, 0, code, stderr)
	code, urlOut, stderr := checkoutOn(t, client, byURL, "-w", "demo2", "https://h/o/theirs.git")

	equal(t, 0, code, stderr)
	equal(t, "~/utena/workspaces/demo/mine\n", nameOut)
	equal(t, "~/utena/workspaces/demo2/mine\n", urlOut)
	nameCall, urlCall := rexCall(t, byName), rexCall(t, byURL)
	equal(t, []string{"demo", "https://h/o/theirs.git", "mine", "demo", ""}, nameCall[len(nameCall)-5:])
	equal(t, []string{"demo2", "https://h/o/theirs.git", "mine", "demo2", ""}, urlCall[len(urlCall)-5:])
	equal(t, []string{"demo/mine", "demo2/mine"}, fake.Rows(t))
	code, _, stderr = runRepoOn(client, "rm", "mine")
	equal(t, 1, code)
	equal(t, "utena: rm: repo mine is used by workspaces: demo, demo2\n", stderr)
}

func TestWorkspaceCheckout_AURLNoKnownRepoHasRunsWithTheDerivedNameAndWritesNoRow(t *testing.T) {
	t.Parallel()
	fake, client := fakeServerClient(t)
	fake.AddRepo(t, "other", "https://h/o/other.git")
	runner := stepFake{ls: withNames("demo")}.runner()

	code, stdout, stderr := checkoutOn(t, client, runner, "-w", "demo", "https://h/o/r.git")

	equal(t, 0, code, stderr)
	equal(t, "~/utena/workspaces/demo/r\n", stdout)
	call := rexCall(t, runner)
	equal(t, []string{"demo", "https://h/o/r.git", "r", "demo", ""}, call[len(call)-5:])
	equal(t, []string(nil), fake.Rows(t))
	code, _, stderr = runRepoOn(client, "rm", "other")
	equal(t, 0, code, stderr)
}

func TestWorkspaceCheckout_AURLDifferingByATrailingDotGitIsUnmatchedAndUnrecorded(t *testing.T) {
	t.Parallel()
	fake, client := fakeServerClient(t)
	fake.AddRepo(t, "r", "https://h/o/r")
	runner := stepFake{ls: withNames("demo")}.runner()

	code, stdout, stderr := checkoutOn(t, client, runner, "-w", "demo", "https://h/o/r.git")

	equal(t, 0, code, stderr)
	equal(t, "~/utena/workspaces/demo/r\n", stdout)
	call := rexCall(t, runner)
	equal(t, []string{"demo", "https://h/o/r.git", "r", "demo", ""}, call[len(call)-5:])
	equal(t, []string(nil), fake.Rows(t))
}

func TestWorkspaceCheckout_AURLMatchIsExactNotAPrefixOrCaseInsensitive(t *testing.T) {
	t.Parallel()
	fake, client := fakeServerClient(t)
	fake.AddRepo(t, "mine", "https://h/o/Repo")

	for _, url := range []string{"https://h/o/Repo/x", "https://H/o/Repo", "https://h/o/repo", "https://h/o/Repo/"} {
		code, _, stderr := checkoutOn(t, client, stepFake{ls: withNames("demo")}.runner(), "-w", "demo", url)
		equal(t, 0, code, url+" "+stderr)
	}
	equal(t, []string(nil), fake.Rows(t))
}

func TestWorkspaceCheckout_AURLThatIsAPrefixOfAKnownURLIsUnmatchedAndUnrecorded(t *testing.T) {
	t.Parallel()
	fake, client := fakeServerClient(t)
	fake.AddRepo(t, "x", "https://h/o/r.git")
	fake.AddRepo(t, "y", "https://h/o/Repo")

	for url, name := range map[string]string{"https://h/o/r": "r", "https://h/o/Rep": "Rep", "https://h/o": "o"} {
		runner := stepFake{ls: withNames("demo")}.runner()
		code, stdout, stderr := checkoutOn(t, client, runner, "-w", "demo", url)
		equal(t, 0, code, url+" "+stderr)
		equal(t, "~/utena/workspaces/demo/"+name+"\n", stdout, url)
		call := rexCall(t, runner)
		equal(t, []string{"demo", url, name, "demo", ""}, call[len(call)-5:], url)
	}
	equal(t, []string(nil), fake.Rows(t))
}

func TestWorkspaceCheckout_TwoReposWithOneURLMatchTheFirstByName(t *testing.T) {
	t.Parallel()
	fake, client := fakeServerClient(t)
	fake.AddRepo(t, "zeta", "/abs/r")
	fake.AddRepo(t, "alpha", "/abs/r")

	code, stdout, stderr := checkoutOn(t, client, stepFake{ls: withNames("demo")}.runner(), "-w", "demo", "/abs/r")

	equal(t, 0, code, stderr)
	equal(t, "~/utena/workspaces/demo/alpha\n", stdout)
	equal(t, []string{"demo/alpha"}, fake.Rows(t))
}

func TestWorkspaceCheckout_TheRowStaysWhenTheHostStepFailsAndTheRetryLeavesOne(t *testing.T) {
	t.Parallel()
	fake, client := fakeServerClient(t)
	fake.AddRepo(t, "api", "/r/api")

	code, _, _ := checkoutOn(t, client, stepFake{ls: withNames("demo"), run: runFailing(11, "")}.runner(), "-w", "demo", "api")
	equal(t, 4, code)
	equal(t, []string{"demo/api"}, fake.Rows(t))
	code, _, stderr := runRepoOn(client, "rm", "api")
	equal(t, 1, code)
	equal(t, "utena: rm: repo api is used by workspaces: demo\n", stderr)

	code, _, stderr = checkoutOn(t, client, stepFake{ls: withNames("demo")}.runner(), "-w", "demo", "api")
	equal(t, 0, code, stderr)
	equal(t, []string{"demo/api"}, fake.Rows(t))
}

func TestWorkspaceCheckout_ByNameMapsTheScriptExitsAsByURL(t *testing.T) {
	t.Parallel()
	tests := []struct {
		status     int
		wantCode   int
		wantStderr string
	}{
		{8, 3, "utena: checkout: workspace demo not found\n"},
		{9, 1, "utena: checkout: api already checked out in demo\n"},
		{10, 4, "utena: checkout: repo name api is already used for another URL\n"},
		{11, 4, "utena: checkout: clone or fetch of api failed\n"},
		{14, 1, "utena: checkout: branch demo already exists\n"},
	}
	for _, tt := range tests {
		_, client := fakeServerClient(t)
		_, err := client.AddRepo(context.Background(), "api", "/r/api")
		if err != nil {
			t.Fatal(err)
		}
		code, stdout, stderr := checkoutOn(t, client, stepFake{ls: withNames("demo"), run: runFailing(tt.status, "boom\n")}.runner(), "-w", "demo", "api")
		equal(t, tt.wantCode, code, "status %d", tt.status)
		equal(t, "", stdout)
		equal(t, tt.wantStderr, stderr, "status %d", tt.status)
	}
}

func TestWorkspaceCheckout_ByNamePassesBranchBaseAndServerUnchanged(t *testing.T) {
	t.Parallel()
	fake, client := fakeServerClient(t)
	fake.AddRepo(t, "api", "/r/api")
	runner := stepFake{ls: withNames("demo")}.runner()

	code, _, stderr := checkoutOn(t, client, runner, "-S", "sock", "-w", "demo", "--branch", "x", "--base", "dev", "api")

	equal(t, 0, code, stderr)
	call := rexCall(t, runner)
	equal(t, []string{"--autostart=false", "-S", "unix:///x/r.sock"}, call[:3])
	equal(t, []string{"demo", "/r/api", "api", "x", "dev"}, call[len(call)-5:])
}
