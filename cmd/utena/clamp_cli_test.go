package main

import (
	"testing"

	"github.com/eleonorayaya/utena/internal/rex"
)

// A status of a host script that no case maps (8, 9, 20, ...) never becomes an exit code of utena.
func TestWorkspaceCommands_AnUnmappedScriptStatusExitsFour(t *testing.T) {
	t.Parallel()

	for _, status := range []int{5, 15, 20, 42, 97} {
		t.Run("new", func(t *testing.T) {
			t.Parallel()
			runner := newRunner(func(string) ([]byte, error) {
				return nil, &rex.ExitError{Status: status, Stderr: "x\n"}
			})
			code, _, stderr := runWorkspaceCLI(t, runner, "new", "demo")
			equal(t, 4, code, stderr)
		})
		t.Run("start", func(t *testing.T) {
			t.Parallel()
			runner := startFake{check: fail(status)}.runner()
			code, _, stderr := runWorkspaceCLI(t, runner, "start", "demo")
			equal(t, 4, code, stderr)
		})
		t.Run("checkout", func(t *testing.T) {
			t.Parallel()
			runner := stepFake{ls: withNames("demo"), run: func(string) ([]byte, error) {
				return nil, &rex.ExitError{Status: status, Stderr: "x\n"}
			}}.runner()
			code, _, stderr := runWorkspaceCLI(t, runner, "checkout", "-w", "demo", "/a/r")
			equal(t, 4, code, stderr)
		})
	}
}

func TestWorkspaceCommands_ARexStatusTwoOrThreePassesThrough(t *testing.T) {
	t.Parallel()

	for _, status := range []int{2, 3} {
		runner := startFake{check: fail(status)}.runner()
		code, _, stderr := runWorkspaceCLI(t, runner, "start", "demo")
		equal(t, status, code, stderr)
	}
}
