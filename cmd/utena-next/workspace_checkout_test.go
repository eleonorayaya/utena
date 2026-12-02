package main

import (
	"context"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/eleonorayaya/utena/internal/rex"
)

func equal[T any](t *testing.T, want, got T, msg ...any) {
	t.Helper()
	if !reflect.DeepEqual(want, got) {
		t.Errorf("want %v, got %v %v", want, got, msg)
	}
}

func scriptOf(t *testing.T, call []string) string {
	t.Helper()
	i := slices.Index(call, "-c")
	if i < 0 {
		t.Fatalf("no -c in %q", call)
	}
	return call[i+1]
}

func TestWorkspaceCheckout_RunsOneCallAndPrintsPath(t *testing.T) {
	t.Parallel()

	runner := &rex.FakeRunner{OnRun: func([]string) ([]byte, error) { return []byte("/elsewhere\n"), nil }}
	code, stdout, stderr := runWorkspaceCLI(t, runner, "checkout", "-w", "demo", "https://h/o/r.git")

	equal(t, 0, code)
	equal(t, "~/utena/workspaces/demo/r\n", stdout)
	equal(t, "", stderr)
	calls := runner.Calls()
	if len(calls) != 1 {
		t.Fatalf("got calls %q", calls)
	}
	script := scriptOf(t, calls[0])
	want := []string{"--autostart=false", "run", "--wait", "--focus=false", "--", "sh", "-c", script, "sh", "demo", "https://h/o/r.git", "r", "demo", ""}
	equal(t, want, calls[0])
	if !strings.Contains(script, "clone -q --bare -- ") {
		t.Error("script lacks --")
	}
	if strings.Contains(script, "https://h") {
		t.Error("repo spliced into script")
	}
}

func TestWorkspaceCheckout_PassesFlagsUnchanged(t *testing.T) {
	t.Parallel()

	for _, flags := range [][]string{{"--branch", "x", "--base", "dev"}, {"--branch=x", "--base=dev"}} {
		runner := &rex.FakeRunner{}
		args := append([]string{"checkout", "-S", "unix:///x/r.sock", "-s", "ws", "-w", "demo"}, flags...)
		code, _, stderr := runWorkspaceCLI(t, runner, append(args, "/abs/r")...)
		if code != 0 {
			t.Fatalf("exit %d: %s", code, stderr)
		}
		calls := runner.Calls()
		if len(calls) != 1 {
			t.Fatalf("got calls %q", calls)
		}
		want := []string{"--autostart=false", "-S", "unix:///x/r.sock", "run", "-s", "ws", "--wait", "--focus=false", "--", "sh", "-c", scriptOf(t, calls[0]), "sh", "demo", "/abs/r", "r", "x", "dev"}
		equal(t, want, calls[0])
	}
}

func TestWorkspaceCheckout_RejectsBadInputWithoutCallingRex(t *testing.T) {
	t.Parallel()

	long := strings.Repeat("a", 129)
	tests := []struct {
		name string
		args []string
		want string
	}{
		{"ws empty", []string{"-w", "", "/a/r"}, "WS "},
		{"ws upper", []string{"-w", "Demo", "/a/r"}, "WS "},
		{"ws missing", []string{"/a/r"}, "WS "},
		{"repo missing", []string{"-w", "demo"}, ""},
		{"branch dotdot", []string{"-w", "demo", "--branch", "a..b", "/a/r"}, "--branch "},
		{"branch leading dash", []string{"-w", "demo", "--branch", "-x", "/a/r"}, "--branch "},
		{"branch empty", []string{"-w", "demo", "--branch", "", "/a/r"}, "--branch "},
		{"branch space", []string{"-w", "demo", "--branch", "a b", "/a/r"}, "--branch "},
		{"branch double slash", []string{"-w", "demo", "--branch", "a//b", "/a/r"}, "--branch "},
		{"branch slash dot", []string{"-w", "demo", "--branch", "a/.b", "/a/r"}, "--branch "},
		{"branch lock", []string{"-w", "demo", "--branch", "x.lock/y", "/a/r"}, "--branch "},
		{"branch trailing slash", []string{"-w", "demo", "--branch", "a/", "/a/r"}, "--branch "},
		{"branch trailing dot", []string{"-w", "demo", "--branch", "a.", "/a/r"}, "--branch "},
		{"branch long", []string{"-w", "demo", "--branch", long, "/a/r"}, "--branch "},
		{"base dotdot", []string{"-w", "demo", "--base", "..", "/a/r"}, "--base "},
		{"base empty", []string{"-w", "demo", "--base", "", "/a/r"}, "--base "},
		{"base slash dot", []string{"-w", "demo", "--base", "a/.b", "/a/r"}, "--base "},
		{"base lock", []string{"-w", "demo", "--base", "x.lock/y", "/a/r"}, "--base "},
		{"base long", []string{"-w", "demo", "--base", long, "/a/r"}, "--base "},
		{"repo ../x", []string{"-w", "demo", "--", "../x"}, "REPO "},
		{"repo ./x", []string{"-w", "demo", "--", "./x"}, "REPO "},
		{"repo x", []string{"-w", "demo", "--", "x"}, "REPO "},
		{"repo no path", []string{"-w", "demo", "https://h/"}, "REPO "},
		{"repo no slash", []string{"-w", "demo", "https://h"}, "REPO "},
		{"repo .git", []string{"-w", "demo", "https://h/x/.git"}, "REPO "},
		{"repo dotdot", []string{"-w", "demo", "https://h/a..b"}, "REPO "},
		{"repo docs", []string{"-w", "demo", "https://h/docs"}, "REPO "},
		{"repo space", []string{"-w", "demo", "https://h/my repo"}, "REPO "},
		{"refused flag", []string{"-w", "demo", "--json", "/a/r"}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			runner := &rex.FakeRunner{}
			code, stdout, stderr := runWorkspaceCLI(t, runner, append([]string{"checkout"}, tt.args...)...)
			equal(t, 2, code)
			equal(t, "", stdout)
			if !strings.HasPrefix(stderr, "utena-next: "+tt.want) && tt.want != "" {
				t.Error(stderr)
			}
			equal(t, [][]string(nil), runner.Calls())
		})
	}
}

func TestWorkspaceCheckout_AcceptsRepoFormsAndNamesThem(t *testing.T) {
	t.Parallel()

	tests := []struct{ repo, name string }{
		{"https://h/My_App.git", "My_App"},
		{"https://h/rex.nvim/", "rex.nvim"},
		{"git@h:o/r.git", "r"},
		{"git@h:r", "r"},
		{"/abs/r", "r"},
		{"file:///abs/r", "r"},
		{"ssh://git@h:22/o/r.git", "r"},
	}
	for _, tt := range tests {
		runner := &rex.FakeRunner{}
		code, stdout, stderr := runWorkspaceCLI(t, runner, "checkout", "-w", "demo", tt.repo)
		equal(t, 0, code, stderr)
		equal(t, "~/utena/workspaces/demo/"+tt.name+"\n", stdout)
		calls := runner.Calls()
		if len(calls) != 1 {
			t.Fatalf("got calls %q", calls)
		}
		equal(t, tt.name, calls[0][11])
	}
}

func TestWorkspaceCheckout_MapsRexFailures(t *testing.T) {
	t.Parallel()

	tests := []struct {
		status     int
		wantCode   int
		wantStderr string
	}{
		{1, 4, "utena-next: checkout: boom\n"},
		{2, 2, "utena-next: checkout: boom\n"},
		{3, 3, "utena-next: checkout: boom\n"},
		{8, 3, "utena-next: checkout: workspace demo not found\n"},
		{9, 1, "utena-next: checkout: /a/r already checked out in demo\n"},
		{10, 4, "utena-next: checkout: repo name r is already used for another URL\n"},
		{11, 4, "utena-next: checkout: clone or fetch of /a/r failed\n"},
		{12, 4, "utena-next: checkout: the repo's default branch was not found\n"},
		{13, 4, "utena-next: checkout: worktree add failed\n"},
		{14, 1, "utena-next: checkout: branch demo already exists\n"},
		{5, 4, "utena-next: checkout: boom\n"},
	}
	for _, tt := range tests {
		runner := &rex.FakeRunner{OnRun: func([]string) ([]byte, error) {
			return nil, &rex.ExitError{Status: tt.status, Stderr: "boom\n"}
		}}
		code, stdout, stderr := runWorkspaceCLI(t, runner, "checkout", "-w", "demo", "/a/r")
		equal(t, tt.wantCode, code, "status %d", tt.status)
		equal(t, "", stdout)
		equal(t, tt.wantStderr, stderr, "status %d", tt.status)
	}
}

func TestWorkspaceCheckout_NamesMissingBase(t *testing.T) {
	t.Parallel()

	runner := &rex.FakeRunner{OnRun: func([]string) ([]byte, error) { return nil, &rex.ExitError{Status: 12} }}
	code, _, stderr := runWorkspaceCLI(t, runner, "checkout", "-w", "demo", "--base", "nope", "/a/r")
	equal(t, 4, code)
	equal(t, "utena-next: checkout: base nope not found\n", stderr)
}

func TestWorkspaceCheckout_ReportsUnreachableRexAsFour(t *testing.T) {
	t.Parallel()

	runner := &rex.FakeRunner{OnRun: func([]string) ([]byte, error) { return nil, context.DeadlineExceeded }}
	code, _, stderr := runWorkspaceCLI(t, runner, "checkout", "-w", "demo", "/a/r")
	equal(t, 4, code)
	if !strings.HasPrefix(stderr, "utena-next: checkout: ") {
		t.Error(stderr)
	}
}
