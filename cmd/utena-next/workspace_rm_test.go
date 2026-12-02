package main

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/eleonorayaya/utena/internal/rex"
)

type rmFake struct {
	list      func() ([]byte, error)
	preflight func() ([]byte, error)
	kill      func() ([]byte, error)
	remove    func() ([]byte, error)
}

func (f rmFake) runner() *rex.FakeRunner {
	return &rex.FakeRunner{OnRun: func(args []string) ([]byte, error) {
		var h func() ([]byte, error)
		switch {
		case slices.Contains(args, "ls"):
			h = f.list
			if h == nil {
				return []byte(`{"sessions":[{"session_id":"session:a","label":"boot"},{"session_id":"session:w","label":"demo"}]}`), nil
			}
		case slices.Contains(args, "kill"):
			h = f.kill
		case slices.Contains(args, "run"):
			if strings.Contains(args[slices.Index(args, "-c")+1], "worktree remove") {
				h = f.remove
			} else {
				h = f.preflight
			}
		default:
			return nil, errors.New("unexpected call")
		}
		if h == nil {
			return nil, nil
		}
		return h()
	}}
}

func failWith(status int, stderr string) func() ([]byte, error) {
	return func() ([]byte, error) { return nil, &rex.ExitError{Status: status, Stderr: stderr} }
}

func kinds(t *testing.T, calls [][]string) []string {
	t.Helper()
	var out []string
	for _, c := range calls {
		switch {
		case slices.Contains(c, "ls"):
			out = append(out, "ls")
		case slices.Contains(c, "kill"):
			out = append(out, "kill")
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
	code, stdout, stderr := runWorkspaceCLI(t, runner, "rm", "-s", "session:a", "-S", "unix:///x/r.sock", "demo")
	equal(t, 0, code)
	equal(t, "demo\n", stdout)
	equal(t, "", stderr)
	calls := runner.Calls()
	equal(t, []string{"ls", "preflight", "kill", "remove"}, kinds(t, calls))
	pre := []string{"--autostart=false", "-S", "unix:///x/r.sock"}
	equal(t, append(slices.Clone(pre), "ls", "--json"), calls[0])
	equal(t, append(slices.Clone(pre), "run", "-s", "session:a", "--wait", "--focus=false", "--", "sh", "-c", scriptOf(t, calls[1]), "sh", "demo"), calls[1])
	equal(t, append(slices.Clone(pre), "kill", "session:w"), calls[2])
	equal(t, append(slices.Clone(pre), "run", "-s", "session:a", "--wait", "--focus=false", "--", "sh", "-c", scriptOf(t, calls[3]), "sh", "demo"), calls[3])
	for _, i := range []int{1, 3} {
		if strings.Contains(scriptOf(t, calls[i]), "demo") || strings.Contains(scriptOf(t, calls[i]), "session:a") {
			t.Error("argument spliced into script")
		}
	}
}

func TestWorkspaceRm_WithoutFlagsNoSessionOnRun(t *testing.T) {
	t.Parallel()

	runner := rmFake{}.runner()
	code, _, _ := runWorkspaceCLI(t, runner, "rm", "demo")
	equal(t, 0, code)
	for _, c := range runner.Calls() {
		if slices.Contains(c, "-s") || slices.Contains(c, "-S") {
			t.Errorf("flag in %q", c)
		}
	}
	equal(t, 4, len(runner.Calls()))
}

func TestWorkspaceRm_KillsEveryLabelledSession(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		list  string
		kills []string
	}{
		{`{"sessions":[{"session_id":"s1","label":"x"}]}`, nil},
		{`{"sessions":[{"session_id":"s1","label":"demo"},{"session_id":"s2","label":"demo"},{"session_id":"s3","label":"demo-2"}]}`, []string{"s1", "s2"}},
	} {
		runner := rmFake{list: reply(tc.list)}.runner()
		code, _, _ := runWorkspaceCLI(t, runner, "rm", "demo")
		equal(t, 0, code)
		var got []string
		for _, c := range runner.Calls() {
			if i := slices.Index(c, "kill"); i >= 0 {
				got = append(got, c[i+1])
			}
		}
		equal(t, tc.kills, got)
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

func TestWorkspaceRm_SessionOfWorkspaceExitsTwoAfterList(t *testing.T) {
	t.Parallel()

	for _, s := range []string{"session:w", "demo"} {
		runner := rmFake{}.runner()
		code, stdout, stderr := runWorkspaceCLI(t, runner, "rm", "-s", s, "demo")
		equal(t, 2, code, s)
		equal(t, "", stdout)
		if !strings.HasPrefix(stderr, "utena-next: list: ") {
			t.Errorf("stderr %q", stderr)
		}
		equal(t, []string{"ls"}, kinds(t, runner.Calls()), s)
	}
}

func TestWorkspaceRm_PreflightStatuses(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct{ status, code int }{{8, 3}, {9, 1}, {10, 4}, {1, 4}, {127, 4}} {
		runner := rmFake{preflight: failWith(tc.status, "")}.runner()
		code, stdout, stderr := runWorkspaceCLI(t, runner, "rm", "demo")
		equal(t, tc.code, code, tc.status)
		equal(t, "", stdout)
		if !strings.HasPrefix(stderr, "utena-next: preflight: ") {
			t.Errorf("status %d stderr %q", tc.status, stderr)
		}
		hint := strings.Contains(stderr, "look in ~/utena/workspaces/demo and run git status in each checkout")
		if want := tc.status == 9 || tc.status == 10; hint != want {
			t.Errorf("status %d: hint present %v, want %v: %q", tc.status, hint, want, stderr)
		}
		equal(t, []string{"ls", "preflight"}, kinds(t, runner.Calls()), tc.status)
	}
}

func TestWorkspaceRm_RexFailureInPreflightExitsFour(t *testing.T) {
	t.Parallel()

	runner := rmFake{preflight: func() ([]byte, error) { return nil, errors.New("no rex") }}.runner()
	code, _, stderr := runWorkspaceCLI(t, runner, "rm", "demo")
	equal(t, 4, code)
	if !strings.HasPrefix(stderr, "utena-next: preflight: ") {
		t.Errorf("stderr %q", stderr)
	}
	equal(t, []string{"ls", "preflight"}, kinds(t, runner.Calls()))
}

func TestWorkspaceRm_ListFailureExitsFourBeforePreflight(t *testing.T) {
	t.Parallel()

	for _, list := range []func() ([]byte, error){failWith(2, "x"), failWith(3, "x"), reply("nope"), reply("{}"), reply("")} {
		runner := rmFake{list: list}.runner()
		code, _, stderr := runWorkspaceCLI(t, runner, "rm", "demo")
		equal(t, 4, code)
		if !strings.HasPrefix(stderr, "utena-next: list: ") {
			t.Errorf("stderr %q", stderr)
		}
		equal(t, []string{"ls"}, kinds(t, runner.Calls()))
	}
}

func TestWorkspaceRm_KillFailureExitsFourWithoutRemove(t *testing.T) {
	t.Parallel()

	runner := rmFake{kill: failWith(3, "gone\n")}.runner()
	code, _, stderr := runWorkspaceCLI(t, runner, "rm", "demo")
	equal(t, 4, code)
	if !strings.HasPrefix(stderr, "utena-next: stop: ") || !strings.Contains(stderr, "session:w") {
		t.Errorf("stderr %q", stderr)
	}
	equal(t, []string{"ls", "preflight", "kill"}, kinds(t, runner.Calls()))
}

func TestWorkspaceRm_RemoveFailuresExitFour(t *testing.T) {
	t.Parallel()

	for _, status := range []int{11, 1, 12} {
		runner := rmFake{remove: failWith(status, "")}.runner()
		code, stdout, stderr := runWorkspaceCLI(t, runner, "rm", "demo")
		equal(t, 4, code, status)
		equal(t, "", stdout)
		for _, want := range []string{"utena-next: remove: ", "sessions are stopped", "workspace directory was kept"} {
			if !strings.Contains(stderr, want) {
				t.Errorf("status %d: stderr %q lacks %q", status, stderr, want)
			}
		}
		hint := strings.Contains(stderr, "look in ~/utena/workspaces/demo and run git status in each checkout")
		if want := status == 11; hint != want {
			t.Errorf("status %d: hint present %v, want %v: %q", status, hint, want, stderr)
		}
	}
}
