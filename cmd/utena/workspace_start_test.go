package main

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/eleonorayaya/utena/internal/rex"
	"github.com/eleonorayaya/utena/internal/workspace"
)

const (
	wantStartScript = `true`
	wantCheckScript = `[ -d "$HOME/utena/workspaces/$1/docs" ] || exit 8`

	wantReadRecordsScript = `[ -d "$HOME/utena/workspaces/$1/docs" ] || exit 8
mkdir -p "$HOME/utena/workspaces/$1/.utena/agents"`
)

type startFake struct {
	list     func() ([]byte, error)
	newReply func() ([]byte, error)
	check    func() ([]byte, error)
	kill     func() ([]byte, error)
}

func (f startFake) runner() *rex.FakeRunner {
	return &rex.FakeRunner{OnRun: func(args []string) ([]byte, error) {
		for _, a := range args {
			switch a {
			case "ls":
				if f.list != nil {
					return f.list()
				}
				return []byte(`{"sessions":[{"session_id":"s0","label":"boot"}]}`), nil
			case "new":
				if f.newReply != nil {
					return f.newReply()
				}
				return []byte(`{"session_id":"session:new"}`), nil
			case "run":
				if f.check != nil {
					return f.check()
				}
				return []byte(`{"window_id":"window:w","block_ids":["block:w"],"revision":2}`), nil
			case "cp":
				return nil, nil
			case "kill":
				if f.kill != nil {
					return f.kill()
				}
				return nil, nil
			}
		}
		return nil, errors.New("unexpected call")
	}}
}

func reply(s string) func() ([]byte, error) { return func() ([]byte, error) { return []byte(s), nil } }

func fail(status int) func() ([]byte, error) {
	return func() ([]byte, error) { return nil, &rex.ExitError{Status: status, Stderr: "boom\n"} }
}

func TestWorkspaceStart_RunsListNewCheckAndPrintsWS(t *testing.T) {
	t.Parallel()

	for _, server := range []string{"", "unix:///x/r.sock"} {
		runner := startFake{}.runner()
		args := []string{"start"}
		pre := []string{"--autostart=false"}
		if server != "" {
			pre = append(pre, "-S", server)
		}
		code, stdout, stderr := runWorkspaceCLIFor(t, server != "", runner, append(args, "demo")...)

		equal(t, 0, code, server)
		equal(t, "demo\n", stdout)
		equal(t, "", stderr)
		want := [][]string{
			append(slices.Clone(pre), "ls", "--json"),
			append(slices.Clone(pre), "new", "demo", "--json", "--", "sh", "-c", wantStartScript, "sh"),
			append(slices.Clone(pre), "ls", "--json"),
			append(slices.Clone(pre), "run", "-s", "session:new", "--wait", "--focus=false", "--", "sh", "-c", wantCheckScript, "sh", "demo"),
			append(slices.Clone(pre), "run", "-s", "session:new", "--wait", "--focus=false", "--", "sh", "-c", workspace.SettingsScript, "sh", workspace.MergeProgram, "demo", workspace.SettingsFixed()),
			append(slices.Clone(pre), "run", "-s", "session:new", "--label", workspace.WatchLabel, "--focus=false", "--json", "--", "sh", "-c", workspace.WatchLoop, "sh", "demo"),
		}
		equal(t, want, runner.Calls(), server)
	}
}

func TestWorkspaceStart_ListReplyMustDecode(t *testing.T) {
	t.Parallel()

	for _, r := range []string{"nope", "{}", `{"sessions":null}`, ""} {
		runner := startFake{list: reply(r)}.runner()
		code, stdout, stderr := runWorkspaceCLI(t, runner, "start", "demo")
		if code != 4 || stdout != "" || !strings.HasPrefix(stderr, "utena: list: ") || len(runner.Calls()) != 1 {
			t.Errorf("reply %q: exit %d, stdout %q, stderr %q, calls %q", r, code, stdout, stderr, runner.Calls())
		}
	}
}

func TestWorkspaceStart_EntryWithoutLabelDoesNotMatch(t *testing.T) {
	t.Parallel()

	runner := startFake{list: reply(`{"sessions":[{"session_id":"s1"},{"session_id":"s2","label":null}]}`)}.runner()
	code, stdout, _ := runWorkspaceCLI(t, runner, "start", "demo")
	if code != 0 || stdout != "demo\n" || len(runner.Calls()) != 6 {
		t.Fatalf("exit %d, stdout %q, calls %q", code, stdout, runner.Calls())
	}
}

func TestWorkspaceStart_AlreadyRunningExitsOne(t *testing.T) {
	t.Parallel()

	runner := startFake{list: reply(`{"sessions":[{"session_id":"s1","label":"demo"}]}`)}.runner()
	code, stdout, stderr := runWorkspaceCLI(t, runner, "start", "demo")
	equal(t, 1, code)
	equal(t, "", stdout)
	equal(t, "utena: list: workspace demo is already running\n", stderr)
	equal(t, 1, len(runner.Calls()))
}

func TestWorkspaceStart_OtherLabelsDoNotCount(t *testing.T) {
	t.Parallel()

	runner := startFake{list: reply(`{"sessions":[{"session_id":"s1","label":"demo-2"},{"session_id":"s2","label":"xdemo"},{"session_id":"s3","label":"Demo"}]}`)}.runner()
	code, _, _ := runWorkspaceCLI(t, runner, "start", "demo")
	equal(t, 0, code)
	equal(t, 6, len(runner.Calls()))
}

func TestWorkspaceStart_MissingWorkspaceKillsSession(t *testing.T) {
	t.Parallel()

	for _, server := range []string{"", "unix:///x/r.sock"} {
		runner := startFake{check: fail(8)}.runner()
		args := []string{"start"}
		want := []string{"--autostart=false"}
		if server != "" {
			want = append(want, "-S", server)
		}
		code, stdout, stderr := runWorkspaceCLIFor(t, server != "", runner, append(args, "demo")...)

		equal(t, 3, code, server)
		equal(t, "", stdout)
		equal(t, "utena: check: workspace demo not found\n", stderr)
		calls := runner.Calls()
		if len(calls) != 5 {
			t.Fatalf("calls %q", calls)
		}
		equal(t, append(want, "kill", "session:new"), calls[4])
	}
}

func TestWorkspaceStart_OtherCheckFailuresKillSessionAndMap(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		fn   func() ([]byte, error)
		code int
	}{
		{"rex 2", fail(2), 2},
		{"rex 3", fail(3), 3},
		{"script 1", fail(1), 4},
		{"other", fail(5), 4},
		{"unreachable", func() ([]byte, error) { return nil, errors.New("gone") }, 4},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			runner := startFake{check: tt.fn}.runner()
			code, _, stderr := runWorkspaceCLI(t, runner, "start", "demo")
			equal(t, tt.code, code)
			if !strings.HasPrefix(stderr, "utena: check: ") {
				t.Errorf("stderr %q", stderr)
			}
			calls := runner.Calls()
			if len(calls) != 5 || !slices.Equal(calls[4], []string{"--autostart=false", "kill", "session:new"}) {
				t.Errorf("calls %q", calls)
			}
		})
	}
}

func TestWorkspaceStart_FailedKillSaysSessionLeft(t *testing.T) {
	t.Parallel()

	runner := startFake{check: fail(8), kill: fail(1)}.runner()
	code, _, stderr := runWorkspaceCLI(t, runner, "start", "demo")
	if code != 4 || !strings.Contains(stderr, "check: workspace demo not found") || !strings.Contains(stderr, "session session:new was left") {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
}

func TestWorkspaceStart_BadNewReplyKillsByLabel(t *testing.T) {
	t.Parallel()

	for _, r := range []string{"nope", "{}", `{"session_id":""}`} {
		runner := startFake{newReply: reply(r)}.runner()
		code, stdout, stderr := runWorkspaceCLIAt(t, "sock", "h", runner, "start", "demo")
		if code != 4 || stdout != "" || !strings.HasPrefix(stderr, "utena: start: ") || strings.Contains(stderr, "left") {
			t.Errorf("reply %q: exit %d, stderr %q", r, code, stderr)
		}
		calls := runner.Calls()
		if len(calls) != 3 || !slices.Equal(calls[2], []string{"--autostart=false", "-S", "h", "kill", "demo"}) {
			t.Errorf("reply %q: calls %q", r, calls)
		}
	}
}

func TestWorkspaceStart_BadNewReplyWithFailedKillSaysSessionLeft(t *testing.T) {
	t.Parallel()

	runner := startFake{newReply: reply("nope"), kill: fail(1)}.runner()
	code, _, stderr := runWorkspaceCLI(t, runner, "start", "demo")
	if code != 4 || !strings.HasPrefix(stderr, "utena: start: ") || !strings.Contains(stderr, "labelled demo was left") {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
}

func TestWorkspaceStart_FailedNewIsNotKilled(t *testing.T) {
	t.Parallel()

	runner := startFake{newReply: fail(1)}.runner()
	code, _, stderr := runWorkspaceCLI(t, runner, "start", "demo")
	if code != 4 || stderr != "utena: start: boom\n" || len(runner.Calls()) != 2 {
		t.Fatalf("exit %d, stderr %q, calls %q", code, stderr, runner.Calls())
	}
}

func TestWorkspaceStart_PassesRex2And3FromEveryStep(t *testing.T) {
	t.Parallel()

	for status, want := range map[int]int{2: 2, 3: 3, 5: 4} {
		for step, f := range map[string]startFake{
			"list":  {list: fail(status)},
			"start": {newReply: fail(status)},
		} {
			code, _, stderr := runWorkspaceCLI(t, f.runner(), "start", "demo")
			if code != want || !strings.HasPrefix(stderr, "utena: "+step+": ") {
				t.Errorf("%s %d: exit %d, stderr %q", step, status, code, stderr)
			}
		}
	}
}

func TestWorkspaceStart_RejectsBadNamesWithoutCallingRex(t *testing.T) {
	t.Parallel()

	for _, name := range []string{"", "Upper", "a/b", "..", "-x", strings.Repeat("a", 64), "a_b"} {
		runner := startFake{}.runner()
		code, stdout, stderr := runWorkspaceCLI(t, runner, "start", "--", name)
		if code != 2 || stdout != "" || !strings.HasPrefix(stderr, "utena: WS ") || len(runner.Calls()) != 0 {
			t.Errorf("name %q: exit %d, stderr %q, calls %q", name, code, stderr, runner.Calls())
		}
	}
}

func TestWorkspaceStart_AcceptsLongestName(t *testing.T) {
	t.Parallel()

	name := strings.Repeat("a", 63)
	rw := newUtenaWorld(t, "h", name)
	code, stdout, _ := runAppOn(context.Background(), rw.env, rw.client, startFake{}.runner(), &workspace.FakeFiles{}, "workspace", "start", name)
	equal(t, 0, code)
	equal(t, name+"\n", stdout)
}

func TestWorkspaceStart_RejectsBadCommandLines(t *testing.T) {
	t.Parallel()

	tests := [][]string{
		{"start"},
		{"start", "a", "b"},
		{"start", "-s", "x", "demo"},
		{"start", "--json", "demo"},
		{"start", "-b", "x", "demo"},
		{"start", "-C", "x", "demo"},
		{"start", "--timeout", "1s", "demo"},
		{"start", "-v", "demo"},
		{"start", "--color", "demo"},
		{"start", "--autostart", "demo"},
		{"start", "-w", "x", "demo"},
	}
	for _, args := range tests {
		runner := startFake{}.runner()
		code, _, _ := runWorkspaceCLI(t, runner, args...)
		if code != 2 || len(runner.Calls()) != 0 {
			t.Errorf("args %q: exit %d, calls %q", args, code, runner.Calls())
		}
	}
}

func TestWorkspaceStart_LosingARaceKillsItsOwnSessionAndReportsRunning(t *testing.T) {
	t.Parallel()

	lists := 0
	var killed []string
	fake := startFake{
		list: func() ([]byte, error) {
			lists++
			if lists == 1 {
				return []byte(`{"sessions":[{"session_id":"session:01a0","label":"boot"}]}`), nil
			}
			return []byte(`{"sessions":[{"session_id":"session:01a0","label":"boot"},{"session_id":"session:01a1","label":"demo"},{"session_id":"session:new","label":"demo"}]}`), nil
		},
	}
	runner := fake.runner()
	inner := runner.OnRun
	runner.OnRun = func(args []string) ([]byte, error) {
		if slices.Contains(args, "kill") {
			killed = append(killed, args[len(args)-1])
		}
		return inner(args)
	}
	code, _, stderr := runWorkspaceCLIFor(t, false, runner, "start", "demo")

	equal(t, int(workspace.ExitExists), code)
	if !strings.Contains(stderr, "already running") {
		t.Fatalf("stderr %q", stderr)
	}
	equal(t, []string{"session:new"}, killed)
}
