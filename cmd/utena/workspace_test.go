package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/rex"
	"github.com/eleonorayaya/utena/internal/testsupport"
	"github.com/eleonorayaya/utena/internal/workspace"
)

const wantScript = `cd "$HOME" || exit 1
[ -d "utena/workspaces/$1/docs" ] && exit 9
mkdir -p "utena/workspaces/$1/docs" || exit 1`

func runWorkspaceCLI(t *testing.T, runner *rex.FakeRunner, args ...string) (int, string, string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), testsupport.PatientTimeout)
	defer cancel()
	return runWorkspaceCLIWith(t, ctx, runner, args...)
}

func runWorkspaceCLIWith(t *testing.T, ctx context.Context, runner *rex.FakeRunner, args ...string) (int, string, string) {
	t.Helper()
	var seed []string
	if len(args) > 0 && args[0] != "new" {
		seed = []string{"demo"}
	}
	rw := newUtenaWorld(t, "h", seed...)
	return runAppOn(ctx, rw.env, rw.client, runner, &workspace.FakeFiles{}, append([]string{"workspace"}, args...)...)
}

// runWorkspaceCLIAt runs a workspace command with this machine on host ownHost and the
// workspace demo on host rowHost; the command then reaches Rex the way the utena server's
// row says (rex -S ENDPOINT of rowHost), with no -S given.
func runWorkspaceCLIAt(t *testing.T, ownHost, rowHost string, runner *rex.FakeRunner, args ...string) (int, string, string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), testsupport.PatientTimeout)
	defer cancel()
	rw := newUtenaWorld(t, ownHost, "demo")
	rw.placeOn("demo", rowHost)
	return runAppOn(ctx, rw.env, rw.client, runner, &workspace.FakeFiles{}, append([]string{"workspace"}, args...)...)
}

// runWorkspaceCLIFor is runWorkspaceCLI, or runWorkspaceCLIAt on the host "sock" when remote.
func runWorkspaceCLIFor(t *testing.T, remote bool, runner *rex.FakeRunner, args ...string) (int, string, string) {
	t.Helper()
	if remote {
		return runWorkspaceCLIAt(t, "h", "sock", runner, args...)
	}
	return runWorkspaceCLI(t, runner, args...)
}

func runWorkspaceCLIOn(ctx context.Context, client *api.Client, runner *rex.FakeRunner, args ...string) (int, string, string) {
	return runAppOn(ctx, testEnv(), client, runner, &workspace.FakeFiles{}, append([]string{"workspace"}, args...)...)
}

func TestWorkspaceNew_RejectsBadNamesWithoutCallingRex(t *testing.T) {
	t.Parallel()

	for _, name := range []string{"a/b", "..", "../x", "-x", "Upper", "", strings.Repeat("a", 64), "a b", "a_b"} {
		runner := stepFake{}.runner()
		code, stdout, stderr := runWorkspaceCLI(t, runner, "new", "--", name)

		if code != 2 || stdout != "" || !strings.HasPrefix(stderr, "utena: NAME ") {
			t.Errorf("name %q: got exit %d, stdout %q, stderr %q", name, code, stdout, stderr)
		}
		if calls := runner.Calls(); len(calls) != 0 {
			t.Errorf("name %q: rex called: %q", name, calls)
		}
	}
}

func TestWorkspaceNew_AcceptsLongestName(t *testing.T) {
	t.Parallel()

	name := strings.Repeat("a", 63)
	code, stdout, _ := runWorkspaceCLI(t, stepFake{}.runner(), "new", name)
	if code != 0 || stdout != "~/utena/workspaces/"+name+"/docs\n" {
		t.Fatalf("got exit %d, stdout %q", code, stdout)
	}
}

func TestWorkspaceNew_RejectsBadCommandLines(t *testing.T) {
	t.Parallel()

	tests := [][]string{
		nil,
		{"bogus"},
		{"new"},
		{"new", "--json", "demo"},
		{"new", "-s", "x", "demo"},
		{"new", "-b", "x", "demo"},
		{"new", "-C", "x", "demo"},
		{"new", "--timeout", "1s", "demo"},
		{"new", "--autostart", "demo"},
	}
	for _, args := range tests {
		runner := stepFake{}.runner()
		code, _, _ := runWorkspaceCLI(t, runner, args...)
		if code != 2 || len(runner.Calls()) != 0 {
			t.Errorf("args %q: got exit %d, calls %q", args, code, runner.Calls())
		}
	}
}

func TestWorkspaceNew_MapsRexFailures(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		status     int
		wantCode   int
		wantStderr string
	}{
		{"script failed", 1, 4, "utena: create: boom\n"},
		{"rex usage", 2, 2, "utena: create: boom\n"},
		{"no session", 3, 3, "utena: create: boom\n"},
		{"other", 5, 4, "utena: create: boom\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			runner := stepFake{run: runFailing(tt.status, "boom\n")}.runner()
			code, stdout, stderr := runWorkspaceCLI(t, runner, "new", "demo")

			if code != tt.wantCode || stdout != "" || stderr != tt.wantStderr {
				t.Fatalf("got exit %d, stdout %q, stderr %q; want exit %d, stderr %q", code, stdout, stderr, tt.wantCode, tt.wantStderr)
			}
			equal(t, []string{"new", "run", "kill"}, verbs(runner.Calls()))
		})
	}
}

func TestWorkspaceNew_ReportsUnreachableRexAsFour(t *testing.T) {
	t.Parallel()

	runner := stepFake{run: func(string) ([]byte, error) { return nil, context.DeadlineExceeded }}.runner()
	code, _, stderr := runWorkspaceCLI(t, runner, "new", "demo")

	if code != 4 || !strings.HasPrefix(stderr, "utena: create: ") {
		t.Fatalf("got exit %d, stderr %q", code, stderr)
	}
}

func TestWorkspaceNew_OpensRunsAndClosesAShortLivedSession(t *testing.T) {
	t.Parallel()

	runner := stepFake{}.runner()
	code, stdout, stderr := runWorkspaceCLI(t, runner, "new", "--host", "sock", "demo")

	equal(t, 0, code, stderr)
	equal(t, "~/utena/workspaces/demo/docs\n", stdout)
	equal(t, "", stderr)
	pre := []string{"--autostart=false", "-S", "unix:///x/r.sock"}
	want := [][]string{
		append(slices.Clone(pre), "new", "UTENA-STEP-t0", "--json", "--", "sh", "-c", "true", "sh"),
		append(slices.Clone(pre), "run", "-s", stepID, "--wait", "--focus=false", "--", "sh", "-c", wantScript, "sh", "demo"),
		append(slices.Clone(pre), "kill", stepID),
	}
	equal(t, want, runner.Calls())
}

func TestWorkspaceNew_ScriptFinishesAnUnfinishedWorkspace(t *testing.T) {
	t.Parallel()

	run := func(home string) int {
		cmd := exec.Command("sh", "-c", wantScript, "sh", "demo")
		cmd.Env = []string{"HOME=" + home, "PATH=" + os.Getenv("PATH")}
		err := cmd.Run()
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			return exitErr.ExitCode()
		}
		if err != nil {
			t.Fatal(err)
		}
		return 0
	}
	docs := func(home string) string { return filepath.Join(home, "utena", "workspaces", "demo", "docs") }

	fresh := t.TempDir()
	equal(t, 0, run(fresh))
	if _, err := os.Stat(docs(fresh)); err != nil {
		t.Error(err)
	}
	equal(t, 9, run(fresh))

	stale := t.TempDir()
	if err := os.MkdirAll(filepath.Join(stale, "utena", "workspaces", "demo"), 0o755); err != nil {
		t.Fatal(err)
	}
	equal(t, 0, run(stale))
	if _, err := os.Stat(docs(stale)); err != nil {
		t.Error(err)
	}
}
