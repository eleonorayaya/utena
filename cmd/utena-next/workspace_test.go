package main

import (
	"bytes"
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/eleonorayaya/utena/internal/rex"
	"github.com/eleonorayaya/utena/internal/send"
	"github.com/eleonorayaya/utena/internal/status"
	"github.com/eleonorayaya/utena/internal/workspace"
)

const wantScript = `cd "$HOME" && mkdir -p utena/workspaces && { mkdir "utena/workspaces/$1" 2>/dev/null || { [ -e "utena/workspaces/$1" ] && exit 9; exit 1; }; } && mkdir "utena/workspaces/$1/docs"`

func runWorkspaceCLI(t *testing.T, runner *rex.FakeRunner, args ...string) (int, string, string) {
	t.Helper()
	client := rex.NewClient(runner)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var stdout, stderr bytes.Buffer
	code := run(ctx, append([]string{"workspace"}, args...), &stdout, &stderr, services{
		send:      send.NewService(client),
		status:    status.NewService(client),
		workspace: workspace.NewService(client),
	})
	return code, stdout.String(), stderr.String()
}

func TestWorkspaceNew_CreatesAndPrintsHomeRelativePath(t *testing.T) {
	t.Parallel()

	runner := &rex.FakeRunner{OnRun: func([]string) ([]byte, error) { return []byte("/somewhere/else\n"), nil }}
	code, stdout, stderr := runWorkspaceCLI(t, runner, "new", "demo")

	if code != 0 || stdout != "~/utena/workspaces/demo/docs\n" || stderr != "" {
		t.Fatalf("got exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	want := []string{"--autostart=false", "run", "--wait", "--focus=false", "--", "sh", "-c", wantScript, "sh", "demo"}
	calls := runner.Calls()
	if len(calls) != 1 || !slices.Equal(calls[0], want) {
		t.Fatalf("got calls %q, want one call %q", calls, want)
	}
}

func TestWorkspaceNew_PassesServerAndSessionUnchanged(t *testing.T) {
	t.Parallel()

	runner := &rex.FakeRunner{}
	code, _, stderr := runWorkspaceCLI(t, runner, "new", "-S", "unix:///x/r.sock", "-s", "ws", "demo")

	if code != 0 {
		t.Fatalf("got exit %d (stderr %q)", code, stderr)
	}
	want := []string{"--autostart=false", "-S", "unix:///x/r.sock", "run", "-s", "ws", "--wait", "--focus=false", "--", "sh", "-c", wantScript, "sh", "demo"}
	if calls := runner.Calls(); len(calls) != 1 || !slices.Equal(calls[0], want) {
		t.Fatalf("got calls %q, want one call %q", calls, want)
	}
}

func TestWorkspaceNew_RejectsBadNamesWithoutCallingRex(t *testing.T) {
	t.Parallel()

	for _, name := range []string{"a/b", "..", "../x", "-x", "Upper", "", strings.Repeat("a", 64), "a b", "a_b"} {
		runner := &rex.FakeRunner{}
		code, stdout, stderr := runWorkspaceCLI(t, runner, "new", "--", name)

		if code != 2 || stdout != "" || !strings.HasPrefix(stderr, "utena-next: NAME ") {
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
	code, stdout, _ := runWorkspaceCLI(t, &rex.FakeRunner{}, "new", name)
	if code != 0 || stdout != "~/utena/workspaces/"+name+"/docs\n" {
		t.Fatalf("got exit %d, stdout %q", code, stdout)
	}
}

func TestWorkspaceNew_RejectsBadCommandLines(t *testing.T) {
	t.Parallel()

	tests := [][]string{
		nil,
		{"ls"},
		{"new"},
		{"new", "a", "b"},
		{"new", "demo", "-S", "h"},
		{"new", "--json", "demo"},
		{"new", "-b", "x", "demo"},
		{"new", "-C", "x", "demo"},
		{"new", "--timeout", "1s", "demo"},
		{"new", "--autostart", "demo"},
	}
	for _, args := range tests {
		runner := &rex.FakeRunner{}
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
		{"exists", 9, 1, "utena-next: create: workspace demo already exists\n"},
		{"script failed", 1, 4, "utena-next: create: boom\n"},
		{"rex usage", 2, 2, "utena-next: create: boom\n"},
		{"no session", 3, 3, "utena-next: create: boom\n"},
		{"other", 5, 4, "utena-next: create: boom\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			runner := &rex.FakeRunner{OnRun: func([]string) ([]byte, error) {
				return nil, &rex.ExitError{Status: tt.status, Stderr: "boom\n"}
			}}
			code, stdout, stderr := runWorkspaceCLI(t, runner, "new", "demo")

			if code != tt.wantCode || stdout != "" || stderr != tt.wantStderr {
				t.Fatalf("got exit %d, stdout %q, stderr %q; want exit %d, stderr %q", code, stdout, stderr, tt.wantCode, tt.wantStderr)
			}
		})
	}
}

func TestWorkspaceNew_ReportsUnreachableRexAsFour(t *testing.T) {
	t.Parallel()

	runner := &rex.FakeRunner{OnRun: func([]string) ([]byte, error) { return nil, context.DeadlineExceeded }}
	code, _, stderr := runWorkspaceCLI(t, runner, "new", "demo")

	if code != 4 || !strings.HasPrefix(stderr, "utena-next: create: ") {
		t.Fatalf("got exit %d, stderr %q", code, stderr)
	}
}
