package main

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/eleonorayaya/utena/internal/rex"
	"github.com/eleonorayaya/utena/internal/testsupport"
)

func TestWorkspaceStepCommands_RejectTheSessionFlag(t *testing.T) {
	t.Parallel()

	for name, args := range stepCommands {
		for _, flag := range [][]string{{"-s", "x"}, {"-sx"}, {"--s", "x"}, {"--session", "x"}} {
			runner := stepFake{}.runner()
			code, stdout, stderr := runWorkspaceCLI(t, runner, append(slices.Clone(args[:1]), append(slices.Clone(flag), args[1:]...)...)...)
			equal(t, 2, code, name, flag)
			equal(t, "", stdout)
			if !strings.Contains(stderr, "unknown") || !strings.Contains(stderr, "--help' for usage.") {
				t.Errorf("%s %q: stderr %q", name, flag, stderr)
			}
			equal(t, [][]string(nil), runner.Calls(), name, flag)
		}
	}
}

func TestWorkspaceStepCommands_PassTheServerToEveryCall(t *testing.T) {
	t.Parallel()

	for name, args := range stepCommands {
		runner := stepFake{ls: withNames("demo")}.runner()
		var code int
		var stderr string
		if args[0] == "new" {
			code, _, stderr = runWorkspaceCLI(t, runner, append([]string{"new", "--host", "sock"}, args[1:]...)...)
		} else {
			code, _, stderr = runWorkspaceCLIAt(t, "h", "sock", runner, args...)
		}
		equal(t, 0, code, name+": "+stderr)
		for _, c := range runner.Calls() {
			if !slices.Equal(c[:3], []string{"--autostart=false", "-S", "unix:///x/r.sock"}) {
				t.Errorf("%s: %q", name, c)
			}
		}
	}
}

func TestWorkspaceStepCommands_AlwaysCloseTheShortLivedSession(t *testing.T) {
	t.Parallel()

	scenarios := []struct {
		name string
		run  func(string) ([]byte, error)
		code int
	}{
		{"script succeeds", nil, 0},
		{"script exits non-zero", runFailing(1, "boom"), 4},
		{"rex call fails", func(string) ([]byte, error) { return nil, errors.New("no rex") }, 4},
	}
	for name, args := range stepCommands {
		for _, sc := range scenarios {
			runner := stepFake{run: sc.run}.runner()
			code, _, _ := runWorkspaceCLI(t, runner, args...)
			equal(t, sc.code, code, name, sc.name)
			calls := runner.Calls()
			equal(t, []string{stepID}, killed(calls), name, sc.name)
			equal(t, "kill", verb(calls[len(calls)-1]), name, sc.name)
		}

		ctx, cancel := context.WithTimeout(context.Background(), testsupport.PatientTimeout)
		runner := stepFake{run: func(string) ([]byte, error) {
			cancel()
			return nil, context.Canceled
		}}.runner()
		code, _, _ := runWorkspaceCLIWith(t, ctx, runner, args...)
		cancel()
		equal(t, 4, code, name, "cancelled")
		calls := runner.Calls()
		equal(t, []string{stepID}, killed(calls), name, "cancelled")
		errs := runner.ContextErrs()
		equal(t, error(nil), errs[len(errs)-1], name, "the kill's context is live")
	}
}

func TestWorkspaceStepCommands_OpenFailureRunsAndKillsNothing(t *testing.T) {
	t.Parallel()

	for name, args := range stepCommands {
		for _, tc := range []struct {
			open func() ([]byte, error)
			code int
		}{
			{func() ([]byte, error) { return nil, errors.New("no rex") }, 4},
			{failWith(3, "no server"), 3},
			{failWith(2, "bad"), 2},
		} {
			runner := stepFake{open: tc.open}.runner()
			code, stdout, stderr := runWorkspaceCLI(t, runner, args...)
			equal(t, tc.code, code, name)
			equal(t, "", stdout)
			if !strings.HasPrefix(stderr, "utena: open: ") {
				t.Errorf("%s: stderr %q", name, stderr)
			}
			for _, v := range verbs(runner.Calls()) {
				if v == "run" || v == "kill" {
					t.Errorf("%s: called %s", name, v)
				}
			}
		}
	}
}

func TestWorkspaceStepCommands_UnreadableOpenReplyKillsByLabel(t *testing.T) {
	t.Parallel()

	for name, args := range stepCommands {
		runner := stepFake{open: reply("nope")}.runner()
		code, _, stderr := runWorkspaceCLI(t, runner, args...)
		equal(t, 4, code, name)
		if !strings.HasPrefix(stderr, "utena: open: ") {
			t.Errorf("%s: stderr %q", name, stderr)
		}
		equal(t, []string{"UTENA-STEP-t0"}, killed(runner.Calls()), name)
		for _, v := range verbs(runner.Calls()) {
			if v == "run" {
				t.Errorf("%s: ran", name)
			}
		}
	}
}

func TestWorkspaceStepCommands_CloseFailureAfterSuccessExitsWithItsCodeAndPrintsNoPath(t *testing.T) {
	t.Parallel()

	for name, args := range stepCommands {
		for _, tc := range []struct {
			kill func(string) ([]byte, error)
			code int
		}{
			{func(string) ([]byte, error) { return nil, errors.New("no rex") }, 4},
			{runFailing(5, "boom"), 4},
			{runFailing(2, "bad"), 2},
			{runFailing(3, "denied"), 3},
		} {
			runner := stepFake{kill: tc.kill}.runner()
			code, stdout, stderr := runWorkspaceCLI(t, runner, args...)
			equal(t, tc.code, code, name)
			equal(t, "", stdout, name)
			if !strings.HasPrefix(stderr, "utena: close: ") || !strings.Contains(stderr, stepID+" was left") {
				t.Errorf("%s: stderr %q", name, stderr)
			}
		}
	}
}

func TestWorkspaceStepCommands_CloseFailureAfterStepFailureKeepsTheStepsCode(t *testing.T) {
	t.Parallel()

	runner := stepFake{run: runFailing(3, "no session\n"), kill: runFailing(5, "boom")}.runner()
	code, stdout, stderr := runWorkspaceCLI(t, runner, "new", "demo")
	equal(t, 3, code)
	equal(t, "", stdout)
	if !strings.HasPrefix(stderr, "utena: create: ") || !strings.Contains(stderr, "session "+stepID+" was left") {
		t.Errorf("stderr %q", stderr)
	}
}

func TestWorkspaceStepCommands_CloseAnsweredNotFoundCountsAsClosed(t *testing.T) {
	t.Parallel()

	for name, args := range stepCommands {
		runner := stepFake{kill: runFailing(3, `session target "session:step" not found`)}.runner()
		code, stdout, stderr := runWorkspaceCLI(t, runner, args...)
		equal(t, 0, code, name+": "+stderr)
		if stdout == "" {
			t.Errorf("%s: no output", name)
		}
	}
	_ = rex.ExitError{}
}
