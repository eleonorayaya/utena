package main

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/eleonorayaya/utena/internal/rex"
	"github.com/eleonorayaya/utena/internal/testsupport"
	"github.com/eleonorayaya/utena/internal/workspace"
)

type rmFake struct {
	list      func() ([]byte, error)
	preflight func() ([]byte, error)
	kill      func(id string) ([]byte, error)
	remove    func() ([]byte, error)
}

func (f rmFake) runner() *rex.FakeRunner {
	step := stepFake{
		ls: func() ([]byte, error) {
			if f.list == nil {
				return []byte(`{"sessions":[{"session_id":"session:a","label":"boot"},{"session_id":"session:w","label":"demo"}]}`), nil
			}
			return f.list()
		},
		run: func(script string) ([]byte, error) {
			h := f.preflight
			if strings.Contains(script, "worktree remove") {
				h = f.remove
			}
			if h == nil {
				return nil, nil
			}
			return h()
		},
		kill: func(id string) ([]byte, error) {
			if f.kill == nil {
				return nil, nil
			}
			return f.kill(id)
		},
	}
	return step.runner()
}

func failWith(status int, stderr string) func() ([]byte, error) {
	return func() ([]byte, error) { return nil, &rex.ExitError{Status: status, Stderr: stderr} }
}

func kinds(t *testing.T, calls [][]string) []string {
	t.Helper()
	var out []string
	for _, c := range calls {
		switch v := verb(c); {
		case v != "run":
			out = append(out, v)
		case strings.Contains(scriptOf(t, c), "worktree remove"):
			out = append(out, "remove")
		default:
			out = append(out, "preflight")
		}
	}
	return out
}

func TestWorkspaceRm_CallSequence(t *testing.T) {
	t.Parallel()

	runner := rmFake{}.runner()
	code, stdout, stderr := runWorkspaceCLIAt(t, "h", "sock", runner, "rm", "demo")
	equal(t, 0, code)
	equal(t, "demo\n", stdout)
	equal(t, "", stderr)
	calls := runner.Calls()
	equal(t, []string{"new", "ls", "preflight", "kill", "remove", "kill"}, kinds(t, calls))
	pre := []string{"--autostart=false", "-S", "unix:///x/r.sock"}
	equal(t, append(slices.Clone(pre), "new", "UTENA-STEP-t0", "--json", "--", "sh", "-c", "true", "sh"), calls[0])
	equal(t, append(slices.Clone(pre), "ls", "--json"), calls[1])
	equal(t, append(slices.Clone(pre), "run", "-s", stepID, "--wait", "--focus=false", "--", "sh", "-c", scriptOf(t, calls[2]), "sh", "demo"), calls[2])
	equal(t, append(slices.Clone(pre), "kill", "session:w"), calls[3])
	equal(t, append(slices.Clone(pre), "run", "-s", stepID, "--wait", "--focus=false", "--", "sh", "-c", scriptOf(t, calls[4]), "sh", "demo", "0"), calls[4])
	equal(t, append(slices.Clone(pre), "kill", stepID), calls[5])
	for _, i := range []int{2, 4} {
		if strings.Contains(scriptOf(t, calls[i]), "demo") || strings.Contains(scriptOf(t, calls[i]), stepID) {
			t.Error("argument spliced into script")
		}
	}
}

func TestWorkspaceRm_WithoutServerFlagPassesNoServer(t *testing.T) {
	t.Parallel()

	runner := rmFake{}.runner()
	code, _, _ := runWorkspaceCLI(t, runner, "rm", "demo")
	equal(t, 0, code)
	for _, c := range runner.Calls() {
		if slices.Contains(c, "-S") {
			t.Errorf("flag in %q", c)
		}
	}
	equal(t, 6, len(runner.Calls()))
}

func TestWorkspaceRm_RunsBothScriptsInTheShortLivedSessionNeverTheWorkspaceOne(t *testing.T) {
	t.Parallel()

	runner := rmFake{}.runner()
	code, _, _ := runWorkspaceCLI(t, runner, "rm", "demo")
	equal(t, 0, code)
	equal(t, []string{stepID, stepID}, runTargets(runner.Calls()))
}

func TestWorkspaceRm_KillsEveryLabelledSessionThenTheShortLivedOne(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		list  string
		kills []string
	}{
		{`{"sessions":[{"session_id":"s1","label":"x"}]}`, []string{stepID}},
		{`{"sessions":[{"session_id":"s1","label":"demo"}]}`, []string{"s1", stepID}},
		{`{"sessions":[{"session_id":"s1","label":"demo"},{"session_id":"s2","label":"demo"},{"session_id":"s3","label":"demo-2"}]}`, []string{"s1", "s2", stepID}},
	} {
		runner := rmFake{list: reply(tc.list)}.runner()
		code, _, _ := runWorkspaceCLI(t, runner, "rm", "demo")
		equal(t, 0, code)
		equal(t, tc.kills, killed(runner.Calls()))
		kinds := kinds(t, runner.Calls())
		equal(t, "remove", kinds[len(kinds)-2])
	}
}

func TestWorkspaceRm_BadNameMakesNoCalls(t *testing.T) {
	t.Parallel()

	for _, name := range []string{"Demo", "-x", "a/b", "", ".."} {
		runner := rmFake{}.runner()
		code, _, _ := runWorkspaceCLI(t, runner, "rm", name)
		equal(t, 2, code, name)
		equal(t, 0, len(runner.Calls()), name)
	}
}

func TestWorkspaceRm_PreflightStatuses(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct{ status, code int }{{8, 3}, {9, 1}, {10, 4}, {1, 4}, {127, 4}} {
		runner := rmFake{preflight: failWith(tc.status, "")}.runner()
		code, stdout, stderr := runWorkspaceCLIAt(t, "h", "host-a", runner, "rm", "demo")
		equal(t, tc.code, code, tc.status)
		equal(t, "", stdout)
		if !strings.HasPrefix(stderr, "utena: preflight: ") {
			t.Errorf("status %d stderr %q", tc.status, stderr)
		}
		hint := strings.Contains(stderr, "run with --force to delete it anyway")
		if want := tc.status == 9 || tc.status == 10; hint != want {
			t.Errorf("status %d: hint present %v, want %v: %q", tc.status, hint, want, stderr)
		}
		want := []string{"new", "ls", "preflight", "kill"}
		if tc.status == 9 || tc.status == 10 {
			// the findings are copied back, then the file is removed from the host
			want = []string{"new", "ls", "preflight", "cp", "preflight", "kill"}
		}
		equal(t, want, kinds(t, runner.Calls()), tc.status)
		equal(t, []string{stepID}, killed(runner.Calls()), tc.status)
	}
}

func TestWorkspaceRm_RexFailureInPreflightExitsFour(t *testing.T) {
	t.Parallel()

	runner := rmFake{preflight: func() ([]byte, error) { return nil, errors.New("no rex") }}.runner()
	code, _, stderr := runWorkspaceCLI(t, runner, "rm", "demo")
	equal(t, 4, code)
	if !strings.HasPrefix(stderr, "utena: preflight: ") {
		t.Errorf("stderr %q", stderr)
	}
	equal(t, []string{"new", "ls", "preflight", "kill"}, kinds(t, runner.Calls()))
}

func TestWorkspaceRm_ListFailureExitsFourBeforePreflight(t *testing.T) {
	t.Parallel()

	for _, list := range []func() ([]byte, error){failWith(2, "x"), failWith(3, "x"), reply("nope"), reply("{}"), reply("")} {
		runner := rmFake{list: list}.runner()
		code, _, stderr := runWorkspaceCLI(t, runner, "rm", "demo")
		equal(t, 4, code)
		if !strings.HasPrefix(stderr, "utena: list: ") {
			t.Errorf("stderr %q", stderr)
		}
		equal(t, []string{"new", "ls", "kill"}, kinds(t, runner.Calls()))
	}
}

func TestWorkspaceRm_KillFailureExitsFourWithoutRemove(t *testing.T) {
	t.Parallel()

	runner := rmFake{kill: func(id string) ([]byte, error) {
		if id == "session:w" {
			return nil, &rex.ExitError{Status: 3, Stderr: "gone\n"}
		}
		return nil, nil
	}}.runner()
	code, _, stderr := runWorkspaceCLI(t, runner, "rm", "demo")
	equal(t, 4, code)
	if !strings.HasPrefix(stderr, "utena: stop: ") || !strings.Contains(stderr, "session:w") {
		t.Errorf("stderr %q", stderr)
	}
	equal(t, []string{"new", "ls", "preflight", "kill", "kill"}, kinds(t, runner.Calls()))
}

func TestWorkspaceRm_RemoveFailuresExitFour(t *testing.T) {
	t.Parallel()

	for _, status := range []int{11, 1, 12} {
		runner := rmFake{remove: failWith(status, "")}.runner()
		code, stdout, stderr := runWorkspaceCLI(t, runner, "rm", "demo")
		equal(t, 4, code, status)
		equal(t, "", stdout)
		for _, want := range []string{"utena: remove: ", "sessions are stopped", "workspace directory was kept"} {
			if !strings.Contains(stderr, want) {
				t.Errorf("status %d: stderr %q lacks %q", status, stderr, want)
			}
		}
		hint := strings.Contains(stderr, "fix the checkout, then run workspace rm again")
		if want := status == 11; hint != want {
			t.Errorf("status %d: hint present %v, want %v: %q", status, hint, want, stderr)
		}
	}
}

func TestWorkspaceRm_TheFindingsReachTheUserWithAndWithoutForce(t *testing.T) {
	t.Parallel()

	findings := "api: has uncommitted changes\nweb: 2 commits not on any remote\n"
	for _, force := range []bool{false, true} {
		runner := rmFake{preflight: failWith(9, "")}.runner()
		files := &workspace.FakeFiles{Contents: map[string]string{"/stage/ws-cp/.rm-findings.demo": findings}}
		ctx, cancel := context.WithTimeout(context.Background(), testsupport.PatientTimeout)
		rw := newUtenaWorld(t, "h", "demo")
		rw.placeOn("demo", "sock")
		args := []string{"workspace", "rm", "demo"}
		if force {
			args = append(args, "--force")
		}
		code, _, stderr := runAppOn(ctx, rw.env, rw.client, runner, files, args...)
		cancel()

		for _, want := range []string{"api: has uncommitted changes", "web: 2 commits not on any remote"} {
			if !strings.Contains(stderr, want) {
				t.Errorf("force %v: stderr %q lacks %q", force, stderr, want)
			}
		}
		if strings.Contains(stderr, "exit status") {
			t.Errorf("force %v: bare exit status in %q", force, stderr)
		}
		if force {
			equal(t, 0, code)
		} else {
			equal(t, 1, code)
		}
	}
}
