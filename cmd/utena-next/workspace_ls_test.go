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

type lsFake struct {
	list    func() ([]byte, error)
	newRep  func() ([]byte, error)
	run     func() ([]byte, error)
	wait    func() ([]byte, error)
	capture func() ([]byte, error)
	kill    func() ([]byte, error)
}

func (f lsFake) runner() *rex.FakeRunner {
	return &rex.FakeRunner{OnRun: func(args []string) ([]byte, error) {
		pick := func(fn func() ([]byte, error), def string) ([]byte, error) {
			if fn != nil {
				return fn()
			}
			return []byte(def), nil
		}
		for _, a := range args {
			switch a {
			case "ls":
				return pick(f.list, `{"sessions":[{"session_id":"s0","label":"boot"}]}`)
			case "new":
				return pick(f.newRep, `{"session_id":"session:ls"}`)
			case "run":
				return pick(f.run, `{"block_ids":["block:1"]}`)
			case "wait":
				return pick(f.wait, "")
			case "capture":
				return pick(f.capture, "utena-ls-begin\nutena-ls-end\n")
			case "kill":
				return pick(f.kill, "")
			}
		}
		return nil, errors.New("unexpected call")
	}}
}

func listing(names ...string) func() ([]byte, error) {
	return reply("utena-ls-begin\n" + strings.Join(names, "\n") + "\nutena-ls-end\n")
}

func sessionsReply(labels ...string) func() ([]byte, error) {
	var parts []string
	for _, l := range labels {
		if l == "" {
			parts = append(parts, `{"session_id":"x"}`)
		} else {
			parts = append(parts, `{"session_id":"x","label":"`+l+`"}`)
		}
	}
	return reply(`{"sessions":[` + strings.Join(parts, ",") + `]}`)
}

func TestWorkspaceLs_RunsSixCallsInOrder(t *testing.T) {
	t.Parallel()

	for _, server := range []string{"", "unix:///x/r.sock"} {
		runner := lsFake{capture: listing("a")}.runner()
		args := []string{"ls"}
		pre := []string{"--autostart=false"}
		if server != "" {
			args = append(args, "-S", server)
			pre = append(pre, "-S", server)
		}
		code, stdout, stderr := runWorkspaceCLI(t, runner, args...)
		equal(t, 0, code, stderr)
		equal(t, "a\tstopped\n", stdout)
		equal(t, "", stderr)
		equal(t, [][]string{
			append(slices.Clone(pre), "ls", "--json"),
			append(slices.Clone(pre), "new", "UTENA-LS", "--json"),
			append(slices.Clone(pre), "run", "-s", "session:ls", "--focus=false", "--keep-open", "--shell=none", "--json", "--", "sh", "-c", workspace.ListScript, "sh"),
			append(slices.Clone(pre), "wait", "-s", "session:ls", "block:1"),
			append(slices.Clone(pre), "capture", "-s", "session:ls", "-b", "block:1", "--trim", "--unwrap"),
			append(slices.Clone(pre), "kill", "session:ls"),
		}, runner.Calls(), server)
	}
}

func TestWorkspaceLs_ParsesAndSorts(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		capture string
		want    string
	}{
		{"sorted bytewise", "utena-ls-begin\nab\na1\na-b\nutena-ls-end\n", "a-b\tstopped\na1\tstopped\nab\tstopped\n"},
		{"none", "utena-ls-begin\nutena-ls-end\n", ""},
		{"noise", "noise\nutena-ls-begin\nx\nBad Name\n-no\nwhat\nutena-ls-end\ntrailing\n", "what\tstopped\nx\tstopped\n"},
		{"repeats once", "utena-ls-begin\nx\nx\nutena-ls-end\n", "x\tstopped\n"},
		{"too long", "utena-ls-begin\n" + strings.Repeat("a", 64) + "\nutena-ls-end\n", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			code, stdout, stderr := runWorkspaceCLI(t, lsFake{capture: reply(tt.capture)}.runner(), "ls")
			equal(t, 0, code, stderr)
			equal(t, tt.want, stdout)
		})
	}
}

func TestWorkspaceLs_BadMarkersAreErrors(t *testing.T) {
	t.Parallel()

	for _, c := range []string{"", "x\n", "utena-ls-begin\nx\n", "x\nutena-ls-end\n", "utena-ls-begin\nutena-ls-begin\nutena-ls-end\n", "utena-ls-begin\nutena-ls-end\nutena-ls-end\n", "utena-ls-end\nx\nutena-ls-begin\n"} {
		runner := lsFake{capture: reply(c)}.runner()
		code, stdout, stderr := runWorkspaceCLI(t, runner, "ls")
		if code != 4 || stdout != "" || !strings.HasPrefix(stderr, "utena-next: capture: ") {
			t.Errorf("capture %q: exit %d, stdout %q, stderr %q", c, code, stdout, stderr)
		}
		last := runner.Calls()[len(runner.Calls())-1]
		equal(t, []string{"--autostart=false", "kill", "session:ls"}, last)
	}
}

func TestWorkspaceLs_RunningMatchesExactLabelsOnly(t *testing.T) {
	t.Parallel()

	runner := lsFake{
		list:    sessionsReply("UTENA-LS", "other", "Demo", "", "beta"),
		capture: listing("beta", "demo"),
	}.runner()
	code, stdout, _ := runWorkspaceCLI(t, runner, "ls")
	equal(t, 0, code)
	equal(t, "beta\trunning\ndemo\tstopped\n", stdout)
}

func TestWorkspaceLs_ErrorsMapPerStep(t *testing.T) {
	t.Parallel()

	steps := map[string]func(func() ([]byte, error)) lsFake{
		"list":    func(f func() ([]byte, error)) lsFake { return lsFake{list: f} },
		"new":     func(f func() ([]byte, error)) lsFake { return lsFake{newRep: f} },
		"run":     func(f func() ([]byte, error)) lsFake { return lsFake{run: f} },
		"capture": func(f func() ([]byte, error)) lsFake { return lsFake{capture: f} },
		"kill":    func(f func() ([]byte, error)) lsFake { return lsFake{kill: f} },
	}
	for step, mk := range steps {
		for status, want := range map[int]int{2: 2, 3: 3, 5: 4} {
			code, stdout, stderr := runWorkspaceCLI(t, mk(fail(status)).runner(), "ls")
			if step == "kill" {
				want = 0
			}
			if code != want || !strings.HasPrefix(stderr, "utena-next: "+step+": ") && step != "kill" {
				t.Errorf("%s %d: exit %d, stderr %q", step, status, code, stderr)
			}
			if step != "kill" && stdout != "" {
				t.Errorf("%s %d: stdout %q", step, status, stdout)
			}
		}
	}
}

func TestWorkspaceLs_WaitFailureIsAlwaysExit4(t *testing.T) {
	t.Parallel()

	for _, status := range []int{2, 3, 5} {
		code, stdout, stderr := runWorkspaceCLI(t, lsFake{wait: fail(status)}.runner(), "ls")
		if code != 4 || stdout != "" || !strings.HasPrefix(stderr, "utena-next: wait: ") {
			t.Errorf("status %d: exit %d, stderr %q", status, code, stderr)
		}
	}
}

func TestWorkspaceLs_UnreadableRepliesAreExit4(t *testing.T) {
	t.Parallel()

	for _, r := range []string{"nope", "{}", ""} {
		code, _, stderr := runWorkspaceCLI(t, lsFake{list: reply(r)}.runner(), "ls")
		if code != 4 || !strings.HasPrefix(stderr, "utena-next: list: ") {
			t.Errorf("ls %q: exit %d, stderr %q", r, code, stderr)
		}
	}
	for _, r := range []string{"{}", `{"block_ids":[]}`, `{"block_ids":["a","b"]}`} {
		code, _, stderr := runWorkspaceCLI(t, lsFake{run: reply(r)}.runner(), "ls")
		if code != 4 || !strings.HasPrefix(stderr, "utena-next: run: ") {
			t.Errorf("run %q: exit %d, stderr %q", r, code, stderr)
		}
	}
}

func TestWorkspaceLs_UnreadableNewReplyDoesNoKill(t *testing.T) {
	t.Parallel()

	runner := lsFake{newRep: reply("nope")}.runner()
	code, stdout, stderr := runWorkspaceCLI(t, runner, "ls")
	if code != 4 || stdout != "" || !strings.HasPrefix(stderr, "utena-next: new: ") || !strings.Contains(stderr, "UTENA-LS may be left") {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
	equal(t, 2, len(runner.Calls()))
}

func TestWorkspaceLs_KillsAfterFailedRunWaitCapture(t *testing.T) {
	t.Parallel()

	for name, f := range map[string]lsFake{
		"run":     {run: fail(1)},
		"wait":    {wait: fail(1)},
		"capture": {capture: fail(1)},
	} {
		runner := f.runner()
		runWorkspaceCLI(t, runner, "ls")
		calls := runner.Calls()
		equal(t, []string{"--autostart=false", "kill", "session:ls"}, calls[len(calls)-1], name)
	}
}

func TestWorkspaceLs_KillsWithCancelledContext(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(context.Background())
	runner := lsFake{wait: func() ([]byte, error) {
		cancel()
		return nil, errors.New("cancelled")
	}}.runner()
	var stderr strings.Builder
	code := run(ctx, []string{"workspace", "ls"}, &strings.Builder{}, &stderr, workspace.NewService(rex.NewClient(runner), &workspace.FakeFiles{}, workspace.FixedSuffix("t0")))
	equal(t, 4, code)
	calls := runner.Calls()
	equal(t, []string{"--autostart=false", "kill", "session:ls"}, calls[len(calls)-1])
	if strings.Contains(stderr.String(), "was left") {
		t.Errorf("kill failed under the cancelled context: %q", stderr.String())
	}
}

func TestWorkspaceLs_FailedKillAfterGoodListingWarns(t *testing.T) {
	t.Parallel()

	code, stdout, stderr := runWorkspaceCLI(t, lsFake{capture: listing("a"), kill: fail(1)}.runner(), "ls")
	equal(t, 0, code)
	equal(t, "a\tstopped\n", stdout)
	if !strings.Contains(stderr, "session session:ls was left") {
		t.Errorf("stderr %q", stderr)
	}
}

func TestWorkspaceLs_FailedKillAfterFailedStepJoinsMessage(t *testing.T) {
	t.Parallel()

	code, stdout, stderr := runWorkspaceCLI(t, lsFake{wait: fail(5), kill: fail(1)}.runner(), "ls")
	if code != 4 || stdout != "" || !strings.HasPrefix(stderr, "utena-next: wait: ") || !strings.Contains(stderr, "session session:ls was left") {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
}

func TestWorkspaceLs_RejectsBadCommandLinesWithoutCallingRex(t *testing.T) {
	t.Parallel()

	for _, args := range [][]string{{"ls", "x"}, {"ls", "-s", "x"}, {"ls", "-w", "x"}, {"ls", "--json"}} {
		runner := lsFake{}.runner()
		code, stdout, _ := runWorkspaceCLI(t, runner, args...)
		if code != 2 || stdout != "" || len(runner.Calls()) != 0 {
			t.Errorf("args %q: exit %d, calls %q", args, code, runner.Calls())
		}
	}
}

func TestWorkspaceLs_HelpExitsZero(t *testing.T) {
	t.Parallel()

	for _, flag := range []string{"-h", "--help"} {
		runner := lsFake{}.runner()
		code, stdout, _ := runWorkspaceCLI(t, runner, "ls", flag)
		if code != 0 || !strings.Contains(stdout, "ls") || len(runner.Calls()) != 0 {
			t.Errorf("%s: exit %d, stdout %q", flag, code, stdout)
		}
	}
}
