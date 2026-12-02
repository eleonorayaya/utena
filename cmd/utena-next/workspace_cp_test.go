package main

import (
	"bytes"
	"context"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/eleonorayaya/utena/internal/rex"
	"github.com/eleonorayaya/utena/internal/workspace"
)

var errBoom = errors.New("boom")

func empty[T any](t *testing.T, v T, msg ...any) {
	t.Helper()
	if reflect.ValueOf(v).Len() != 0 {
		t.Errorf("want empty, got %v %v", v, msg)
	}
}

func truth(t *testing.T, ok bool, msg ...any) {
	t.Helper()
	if !ok {
		t.Errorf("want true %v", msg)
	}
}

func contains(t *testing.T, s, sub string) {
	t.Helper()
	if !strings.Contains(s, sub) {
		t.Errorf("%q lacks %q", s, sub)
	}
}

func notContains(t *testing.T, call []string, v string) {
	t.Helper()
	if slices.Contains(call, v) {
		t.Errorf("%q holds %q", call, v)
	}
}

const stageDir = "/stage/ws-cp"

func runCp(ctx context.Context, runner *rex.FakeRunner, files *workspace.FakeFiles, args ...string) (int, string, string) {
	var stdout, stderr bytes.Buffer
	service := workspace.NewService(rex.NewClient(runner), files, workspace.FixedSuffix("t0"))
	code := run(ctx, append([]string{"workspace", "cp"}, args...), &stdout, &stderr, service)
	return code, stdout.String(), stderr.String()
}

func TestWorkspaceCp_RunsTwoCopiesThroughTheStage(t *testing.T) {
	t.Parallel()

	runner := &rex.FakeRunner{}
	files := &workspace.FakeFiles{Entries: []string{"a.md"}}
	code, stdout, stderr := runCp(context.Background(), runner, files, "--src-server", "hostA", "--dst-server", "hostB", "ws1:a.md", "ws2:notes/")

	equal(t, 0, code, stderr)
	empty(t, stdout)
	empty(t, stderr)
	equal(t, [][]string{
		{"--autostart=false", "-S", "hostA", "cp", "-r", "--", ":utena/workspaces/ws1/docs/a.md", stageDir + "/"},
		{"--autostart=false", "-S", "hostB", "cp", "-r", "--", stageDir + "/a.md", ":utena/workspaces/ws2/docs/notes/"},
	}, runner.Calls())
	equal(t, []string{"mkdirtemp utena-cp-", "readdir " + stageDir, "removeall " + stageDir}, files.Calls())
}

func TestWorkspaceCp_OmitsServersThatAreUnset(t *testing.T) {
	t.Parallel()

	runner := &rex.FakeRunner{}
	code, _, stderr := runCp(context.Background(), runner, &workspace.FakeFiles{Entries: []string{"a.md"}}, "--dst-server", "hostB", "ws1:a.md", "ws2:a.md")

	equal(t, 0, code, stderr)
	calls := runner.Calls()
	equal(t, 2, len(calls))
	equal(t, []string{"--autostart=false", "cp", "-r", "--", ":utena/workspaces/ws1/docs/a.md", stageDir + "/"}, calls[0])
	equal(t, "hostB", calls[1][2])
	for _, call := range calls {
		notContains(t, call, "-s")
	}
}

func TestWorkspaceCp_EmptyPathsMeanTheDocsDirectory(t *testing.T) {
	t.Parallel()

	for _, operands := range [][]string{{"ws1", "ws2"}, {"ws1:", "ws2:"}} {
		runner := &rex.FakeRunner{}
		files := &workspace.FakeFiles{Entries: []string{".hid", "a.md", "sub"}}
		code, _, stderr := runCp(context.Background(), runner, files, operands...)

		equal(t, 0, code, stderr)
		equal(t, [][]string{
			{"--autostart=false", "cp", "-r", "--", ":utena/workspaces/ws1/docs/*", stageDir + "/"},
			{"--autostart=false", "cp", "-r", "--", stageDir + "/.hid", stageDir + "/a.md", stageDir + "/sub", ":utena/workspaces/ws2/docs"},
		}, runner.Calls())
	}
}

func TestWorkspaceCp_RejectsBadOperandsWithoutAnyCall(t *testing.T) {
	t.Parallel()

	tests := [][]string{
		{"", "ws2"},
		{"ws1", ""},
		{"Up:a.md", "ws2"},
		{"ws1", "a/b:x"},
		{":a.md", "ws2"},
		{"ws1:/etc", "ws2"},
		{"ws1", "ws2:/etc"},
		{"ws1:~/x", "ws2"},
		{"ws1", "ws2:~"},
		{"ws1:-x", "ws2"},
		{"ws1", "ws2:-x"},
		{"ws1:a\x00b", "ws2"},
		{"ws1:a\nb", "ws2"},
		{"ws1:..", "ws2"},
		{"ws1:a/../b", "ws2"},
		{"ws1:../x", "ws2"},
		{"ws1", "ws2:a/.."},
		{"ws1:.", "ws2"},
		{"ws1:a/./b", "ws2"},
		{"ws1:a//b", "ws2"},
		{"ws1:a//", "ws2"},
		{"ws1:/", "ws2"},
		{"ws1", "ws2:a/*"},
		{"ws1", "ws2:a?"},
		{"ws1", "ws2:[a]"},
	}
	for _, operands := range tests {
		runner := &rex.FakeRunner{}
		files := &workspace.FakeFiles{}
		code, stdout, stderr := runCp(context.Background(), runner, files, append([]string{"--"}, operands...)...)

		equal(t, 2, code, "%q", operands)
		empty(t, stdout)
		truth(t, strings.HasPrefix(stderr, "utena-next: "), "%q: %q", operands, stderr)
		empty(t, runner.Calls(), "%q", operands)
		empty(t, files.Calls(), "%q", operands)
	}
}

func TestWorkspaceCp_AllowsGlobsInSourceAndOneTrailingSlash(t *testing.T) {
	t.Parallel()

	runner := &rex.FakeRunner{}
	code, _, stderr := runCp(context.Background(), runner, &workspace.FakeFiles{Entries: []string{"a.md"}}, "ws1:sub/*.md", "ws2:sub/")

	equal(t, 0, code, stderr)
	equal(t, ":utena/workspaces/ws1/docs/sub/*.md", runner.Calls()[0][4])
}

func TestWorkspaceCp_RejectsBadCommandLines(t *testing.T) {
	t.Parallel()

	tests := [][]string{
		nil,
		{"ws1"},
		{"ws1", "ws2", "ws3"},
		{"-S", "h", "ws1", "ws2"},
		{"-s", "x", "ws1", "ws2"},
		{"--json", "ws1", "ws2"},
	}
	for _, args := range tests {
		runner := &rex.FakeRunner{}
		files := &workspace.FakeFiles{}
		code, _, _ := runCp(context.Background(), runner, files, args...)

		equal(t, 2, code, "%q", args)
		empty(t, runner.Calls(), "%q", args)
		empty(t, files.Calls(), "%q", args)
	}
}

func TestWorkspaceCp_StepTwoFailureSendsNothing(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		status   int
		wantCode int
	}{
		{"missing source", 1, 4},
		{"rex usage", 2, 2},
		{"no session", 3, 3},
		{"other", 7, 4},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			runner := &rex.FakeRunner{OnRun: func([]string) ([]byte, error) {
				return nil, &rex.ExitError{Status: tt.status, Stderr: "boom\n"}
			}}
			files := &workspace.FakeFiles{Entries: []string{"x"}}
			code, stdout, stderr := runCp(context.Background(), runner, files, "ws1:a.md", "ws2:")

			equal(t, tt.wantCode, code)
			empty(t, stdout)
			equal(t, "utena-next: copy from ws1:a.md: boom\n", stderr)
			equal(t, 1, len(runner.Calls()))
			equal(t, []string{"mkdirtemp utena-cp-", "removeall " + stageDir}, files.Calls())
		})
	}
}

func TestWorkspaceCp_StepThreeFailureNamesTheDestination(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		status   int
		wantCode int
	}{
		{"missing parent", 1, 4},
		{"rex usage", 2, 2},
		{"no session", 3, 3},
		{"other", 5, 4},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			runner := &rex.FakeRunner{}
			runner.OnRun = func([]string) ([]byte, error) {
				if len(runner.Calls()) == 1 {
					return nil, nil
				}
				return nil, &rex.ExitError{Status: tt.status, Stderr: "boom\n"}
			}
			files := &workspace.FakeFiles{Entries: []string{"a.md"}}
			code, _, stderr := runCp(context.Background(), runner, files, "ws1:a.md", "ws2:notes/")

			equal(t, tt.wantCode, code)
			equal(t, "utena-next: copy to ws2:notes/: boom\n", stderr)
			equal(t, 2, len(runner.Calls()))
			equal(t, "removeall "+stageDir, files.Calls()[len(files.Calls())-1])
		})
	}
}

func TestWorkspaceCp_ReportsUnreachableRexAsFour(t *testing.T) {
	t.Parallel()

	runner := &rex.FakeRunner{OnRun: func([]string) ([]byte, error) { return nil, context.DeadlineExceeded }}
	code, _, stderr := runCp(context.Background(), runner, &workspace.FakeFiles{}, "ws1:a.md", "ws2:")

	equal(t, 4, code)
	truth(t, strings.HasPrefix(stderr, "utena-next: copy from ws1:a.md: "), stderr)
}

func TestWorkspaceCp_RemovesTheStageWhenCancelled(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(context.Background())
	runner := &rex.FakeRunner{OnRun: func([]string) ([]byte, error) {
		cancel()
		return nil, context.Canceled
	}}
	files := &workspace.FakeFiles{}
	code, _, _ := runCp(ctx, runner, files, "ws1:a.md", "ws2:")

	equal(t, 4, code)
	equal(t, []string{"mkdirtemp utena-cp-", "removeall " + stageDir}, files.Calls())
	equal(t, []bool{true}, files.RemovedWithLiveContext())
}

func TestWorkspaceCp_RemovesTheStageAfterEveryOutcome(t *testing.T) {
	t.Parallel()

	failOn := func(n int) *rex.FakeRunner {
		runner := &rex.FakeRunner{}
		runner.OnRun = func([]string) ([]byte, error) {
			if len(runner.Calls()) == n {
				return nil, &rex.ExitError{Status: 1}
			}
			return nil, nil
		}
		return runner
	}
	for name, runner := range map[string]*rex.FakeRunner{"success": {}, "step two": failOn(1), "step three": failOn(2)} {
		files := &workspace.FakeFiles{Entries: []string{"a.md"}}
		runCp(context.Background(), runner, files, "ws1:a.md", "ws2:")

		calls := files.Calls()
		equal(t, "removeall "+stageDir, calls[len(calls)-1], name)
		equal(t, []bool{true}, files.RemovedWithLiveContext(), name)
	}
}

func TestWorkspaceCp_FailsWhenTheStageCannotBeMade(t *testing.T) {
	t.Parallel()

	runner := &rex.FakeRunner{}
	files := &workspace.FakeFiles{MkdirErr: errBoom}
	code, _, stderr := runCp(context.Background(), runner, files, "ws1:a.md", "ws2:")

	equal(t, 4, code)
	truth(t, strings.HasPrefix(stderr, "utena-next: copy: "), stderr)
	empty(t, runner.Calls())
}

func TestWorkspaceCp_FailsWhenNothingWasStaged(t *testing.T) {
	t.Parallel()

	runner := &rex.FakeRunner{}
	code, _, _ := runCp(context.Background(), runner, &workspace.FakeFiles{}, "ws1:a.md", "ws2:")

	equal(t, 4, code)
	equal(t, 1, len(runner.Calls()))
}

func TestWorkspaceCp_AppearsInHelp(t *testing.T) {
	t.Parallel()

	var stdout, stderr bytes.Buffer
	code := run(context.Background(), []string{"workspace", "cp", "--help"}, &stdout, &stderr, workspace.NewService(rex.NewClient(&rex.FakeRunner{}), &workspace.FakeFiles{}, workspace.FixedSuffix("t0")))

	equal(t, 0, code)
	contains(t, stdout.String(), "--src-server")
	contains(t, stdout.String(), "--dst-server")
	truth(t, slices.Contains(strings.Fields(stdout.String()), "SRC"))
}
