package main

import (
	"bytes"
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/eleonorayaya/utena/internal/rex"
	"github.com/eleonorayaya/utena/internal/workspace"
)

func runCLI(t *testing.T, runner *rex.FakeRunner, args ...string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := run(context.Background(), args, &stdout, &stderr, workspace.NewService(rex.NewClient(runner), &workspace.FakeFiles{}, workspace.FixedSuffix("t0")))
	return code, stdout.String(), stderr.String()
}

func TestCLI_FlagsGoBeforeOrAfterPositional(t *testing.T) {
	t.Parallel()

	tests := [][]string{
		{"workspace", "new", "-S", "h", "demo"},
		{"workspace", "new", "demo", "-S", "h"},
		{"workspace", "checkout", "-w", "demo", "-S", "h", "/a/r"},
		{"workspace", "checkout", "/a/r", "-w", "demo", "-S", "h"},
		{"workspace", "start", "-S", "h", "demo"},
		{"workspace", "start", "demo", "-S", "h"},
	}
	for _, args := range tests {
		runner := startFake{}.runner()
		code, _, stderr := runCLI(t, runner, args...)
		equal(t, 0, code, "%q: %s", args, stderr)
		if len(runner.Calls()) == 0 {
			t.Errorf("%q: rex not called", args)
		}
		for _, call := range runner.Calls() {
			if !slices.Contains(call, "h") {
				t.Errorf("%q lacks %q", call, "h")
			}
		}
	}
}

func TestCLI_CheckoutTellsSetFromUnsetBranchAndBase(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		flags []string
		want  []string
	}{
		{"unset", nil, []string{"demo", ""}},
		{"set", []string{"--branch", "x", "--base", "y"}, []string{"x", "y"}},
		{"branch set to the default", []string{"--branch", "demo"}, []string{"demo", ""}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			runner := stepFake{ls: withNames("demo")}.runner()
			code, _, stderr := runCLI(t, runner, append([]string{"workspace", "checkout", "-w", "demo", "/a/r"}, tt.flags...)...)
			equal(t, 0, code, stderr)
			calls := runner.Calls()
			equal(t, []string{"ls", "run"}, verbs(calls))
			equal(t, tt.want, calls[1][len(calls[1])-2:])
		})
	}
}

func TestCLI_BadCommandLinesExitTwoOnStderr(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		args []string
		want string
	}{
		{"single dash long flag", []string{"workspace", "checkout", "-w", "demo", "-branch", "x", "/a/r"}, "unknown shorthand flag"},
		{"single dash help", []string{"workspace", "new", "-help"}, "unknown shorthand flag"},
		{"unknown flag", []string{"workspace", "new", "--x", "demo"}, "unknown flag: --x"},
		{"flag missing value", []string{"workspace", "new", "demo", "-S"}, "flag needs an argument"},
		{"new missing", []string{"workspace", "new"}, "exactly one NAME is required"},
		{"new extra", []string{"workspace", "new", "a", "b"}, "exactly one NAME is required"},
		{"checkout missing", []string{"workspace", "checkout", "-w", "demo"}, "exactly one REPO is required"},
		{"checkout extra", []string{"workspace", "checkout", "-w", "demo", "a", "b"}, "exactly one REPO is required"},
		{"start missing", []string{"workspace", "start"}, "exactly one WS is required"},
		{"start extra", []string{"workspace", "start", "a", "b"}, "exactly one WS is required"},
		{"workspace bogus", []string{"workspace", "bogus"}, "unknown command \"bogus\" for \"utena-next workspace\""},
		{"bogus", []string{"bogus"}, "unknown command \"bogus\""},
		{"send", []string{"send"}, "unknown command \"send\""},
		{"status", []string{"status"}, "unknown command \"status\""},
		{"help bogus", []string{"help", "bogus"}, "bogus"},
		{"completion", []string{"completion"}, "unknown command \"completion\""},
		{"__complete", []string{"__complete", "workspace", ""}, "unknown command"},
		{"__completeNoDesc", []string{"__completeNoDesc", "workspace", ""}, "unknown command"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			runner := &rex.FakeRunner{}
			code, stdout, stderr := runCLI(t, runner, tt.args...)
			equal(t, 2, code, stderr)
			equal(t, "", stdout)
			if !strings.Contains(stderr, tt.want) {
				t.Errorf("%q lacks %q", stderr, tt.want)
			}
			if !strings.Contains(stderr, "utena-next: ") {
				t.Errorf("%q lacks %q", stderr, "utena-next: ")
			}
			if !strings.Contains(stderr, "--help' for usage.") {
				t.Errorf("%q lacks %q", stderr, "--help' for usage.")
			}
			equal(t, [][]string(nil), runner.Calls())
		})
	}
}

func TestCLI_CheckoutWithoutWorkspaceKeepsServiceMessage(t *testing.T) {
	t.Parallel()

	runner := &rex.FakeRunner{}
	code, stdout, stderr := runCLI(t, runner, "workspace", "checkout", "/a/r")
	equal(t, 2, code)
	equal(t, "", stdout)
	if !strings.HasPrefix(stderr, "utena-next: WS ") {
		t.Error(stderr)
	}
	equal(t, [][]string(nil), runner.Calls())
}

func TestCLI_NoSubcommandPrintsGroupHelpOnStderr(t *testing.T) {
	t.Parallel()

	tests := []struct {
		args []string
		want string
	}{
		{nil, "workspace"},
		{[]string{"workspace"}, "checkout"},
	}
	for _, tt := range tests {
		runner := &rex.FakeRunner{}
		code, stdout, stderr := runCLI(t, runner, tt.args...)
		equal(t, 2, code)
		equal(t, "", stdout)
		if !strings.Contains(stderr, "Usage:") {
			t.Errorf("%q lacks %q", stderr, "Usage:")
		}
		if !strings.Contains(stderr, tt.want) {
			t.Errorf("%q lacks %q", stderr, tt.want)
		}
		if !strings.Contains(stderr, "utena-next: a subcommand is required") {
			t.Errorf("%q lacks %q", stderr, "utena-next: a subcommand is required")
		}
		equal(t, [][]string(nil), runner.Calls())
	}
}

func TestCLI_HelpExitsZeroOnStdout(t *testing.T) {
	t.Parallel()

	tests := []struct {
		args  []string
		flags []string
	}{
		{[]string{"--help"}, nil},
		{[]string{"-h"}, nil},
		{[]string{"workspace", "--help"}, nil},
		{[]string{"workspace", "new", "--help"}, []string{"-S, --S "}},
		{[]string{"workspace", "new", "-h"}, []string{"-S, --S "}},
		{[]string{"workspace", "checkout", "--help"}, []string{"-w, --w ", "-S, --S ", "--branch", "--base"}},
		{[]string{"workspace", "rm", "--help"}, []string{"-S, --S "}},
		{[]string{"workspace", "start", "--help"}, []string{"-S, --S "}},
		{[]string{"help", "workspace"}, nil},
	}
	for _, tt := range tests {
		runner := &rex.FakeRunner{}
		code, stdout, stderr := runCLI(t, runner, tt.args...)
		equal(t, 0, code, "%q", tt.args)
		equal(t, "", stderr, "%q", tt.args)
		if !strings.Contains(stdout, "Usage:") {
			t.Errorf("%q lacks %q", stdout, "Usage:")
		}
		for _, f := range tt.flags {
			if !strings.Contains(stdout, f) {
				t.Errorf("%q lacks %s", tt.args, f)
			}
		}
		if len(tt.flags) > 0 && strings.Contains(stdout, "-s, --s") {
			t.Errorf("%q shows -s", tt.args)
		}
		equal(t, [][]string(nil), runner.Calls())
	}
}

func TestCLI_HelpWorkspaceEqualsWorkspaceHelp(t *testing.T) {
	t.Parallel()

	_, a, _ := runCLI(t, &rex.FakeRunner{}, "help", "workspace")
	_, b, _ := runCLI(t, &rex.FakeRunner{}, "workspace", "--help")
	equal(t, b, a)
}
