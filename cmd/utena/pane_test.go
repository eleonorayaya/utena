package main

import (
	"bytes"
	"context"
	"fmt"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/eleonorayaya/utena/internal/rex"
	"github.com/eleonorayaya/utena/internal/testsupport"
	"github.com/eleonorayaya/utena/internal/workspace"
)

const terminal = rex.TerminalFlavor

type paneWorld struct {
	sessions string
	blocks   string
	status   map[string]string
	failOn   map[string]error
	captured string
}

func newPaneWorld() *paneWorld {
	return &paneWorld{
		sessions: `{"sessions":[{"session_id":"s0","label":"boot"},{"session_id":"s1","label":"demo"}]}`,
		blocks:   `{"blocks":[]}`,
		status:   map[string]string{},
		failOn:   map[string]error{},
		captured: "hello\nhello\n",
	}
}

func (w *paneWorld) runner() *rex.FakeRunner {
	return &rex.FakeRunner{OnRun: func(args []string) ([]byte, error) {
		cmd, sub := commandOf(args)
		key := cmd
		if cmd == "block" {
			key = "block " + sub
		}
		if err := w.failOn[key]; err != nil {
			return nil, err
		}
		switch key {
		case "ls":
			return []byte(w.sessions), nil
		case "block ls":
			return []byte(w.blocks), nil
		case "block call":
			id := args[slices.Index(args, "-b")+1]
			reply, ok := w.status[id]
			if !ok {
				reply = statusReply()
			}
			return []byte(reply), nil
		case "run":
			return []byte(`{"block_ids":["` + paneID + `"]}`), nil
		case "capture":
			return []byte(w.captured), nil
		}
		return nil, nil
	}}
}

func runPaneCLI(t *testing.T, env environment, runner *rex.FakeRunner, args ...string) (int, string, string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), testsupport.PatientTimeout)
	defer cancel()
	var stdout, stderr bytes.Buffer
	client := rex.NewClient(runner)
	svc := services{workspace: workspace.NewService(client, &workspace.FakeFiles{}, workspace.FixedSuffix("t0"), longLimit, unset(), testLocal()), rex: client}
	code := runWithEnvironment(ctx, append([]string{"pane"}, args...), &stdout, &stderr, svc, env)
	return code, stdout.String(), stderr.String()
}

func paneCLI(t *testing.T, runner *rex.FakeRunner, args ...string) (int, string, string) {
	t.Helper()
	return runPaneCLI(t, testEnv(), runner, args...)
}

func blockJSON(id, label, flavor string) string {
	return fmt.Sprintf(`{"block_id":%q,"label":%q,"flavor":%q}`, id, label, flavor)
}

func TestPane_BadInputsExitTwoWithoutCallingRex(t *testing.T) {
	t.Parallel()

	tests := [][]string{
		{"run", "-w", "Bad", "--label", "p1"},
		{"run", "-w", "demo", "--label", "Bad"},
		{"run", "-w", "demo", "--label", "-x"},
		{"run", "-w", "demo", "--label", strings.Repeat("a", 64)},
		{"run", "--label", "p1"},
		{"run", "-w", "demo"},
		{"run", "-w", "demo", "--label", "block:abc"},
		{"send", "-w", "Bad", "-b", "p1", "x"},
		{"send", "-w", "demo", "-b", "Bad", "x"},
		{"send", "-w", "demo", "-b", "block:XYZ", "x"},
		{"send", "-w", "demo", "-b", "p1", ""},
		{"send", "-w", "demo", "-b", "p1"},
		{"send", "-w", "demo", "-b", "p1", "a", "b"},
		{"send", "-w", "demo", "x"},
		{"send", "-w", "demo", "-b", "", "x"},
		{"capture", "-w", "Bad", "-b", "p1"},
		{"capture", "-w", "demo"},
		{"capture", "-w", "demo", "-b", "p1", "extra"},
		{"ls"},
		{"ls", "-w", "Bad"},
		{"ls", "-w", "demo", "extra"},
		{"rm", "-w", "demo"},
		{"rm", "-w", "demo", "-b", "Bad"},
		{"rm", "-w", "Bad", "-b", "p1"},
		{"run", "-w", "demo", "--label", "p1", "-s", "x"},
		{"send", "-w", "demo", "-b", "p1", "--json", "x"},
		{"capture", "-w", "demo", "-b", "p1", "-C", "x"},
		{"ls", "-w", "demo", "-s", "x"},
		{"rm", "-w", "demo", "-b", "p1", "--json"},
	}
	for _, args := range tests {
		runner := newPaneWorld().runner()
		code, stdout, stderr := paneCLI(t, runner, args...)
		if code != 2 || stdout != "" || stderr == "" || len(runner.Calls()) != 0 {
			t.Errorf("args %q: exit %d, stdout %q, stderr %q, calls %q", args, code, stdout, stderr, runner.Calls())
		}
	}
}

func TestPaneRun_StartsTheProgramInTheWorkspaceSession(t *testing.T) {
	t.Parallel()

	w := newPaneWorld()
	runner := w.runner()
	code, stdout, stderr := paneCLI(t, runner, "run", "-w", "demo", "--label", "p1", "--", "sh", "-c", "cat")
	equal(t, 0, code, stderr)
	equal(t, "p1\n", stdout)
	runs := callsOf(runner, "run")
	equal(t, 1, len(runs))
	want := []string{"--autostart=false", "run", "-s", "demo", "--label", "p1", "--focus=false", "--json", "--", "sh", "-c", paneScriptText, "sh", "demo", "sh", "-c", "cat"}
	equal(t, want, runs[0])
}

const paneScriptText = `cd "$HOME/utena/workspaces/$1" && shift && { [ $# -gt 0 ] || set -- "${SHELL:-/bin/sh}"; } && exec "$@"`

func TestPaneRun_ArgumentsStaySeparateAndOutOfTheScript(t *testing.T) {
	t.Parallel()

	command := []string{"printf", "-x", "a b", "it's", "$HOME", `"q"`}
	runner := newPaneWorld().runner()
	code, _, stderr := paneCLI(t, runner, append([]string{"run", "-w", "demo", "--label", "p1", "--"}, command...)...)
	equal(t, 0, code, stderr)
	run := callsOf(runner, "run")[0]
	script := run[slices.Index(run, "-c")+1]
	equal(t, paneScriptText, script)
	equal(t, append([]string{"sh", "demo"}, command...), run[slices.Index(run, "-c")+2:])
}

func TestPaneRun_NoCommandSendsOnlyTheWorkspace(t *testing.T) {
	t.Parallel()

	runner := newPaneWorld().runner()
	code, _, stderr := paneCLI(t, runner, "run", "-w", "demo", "--label", "p1")
	equal(t, 0, code, stderr)
	run := callsOf(runner, "run")[0]
	equal(t, []string{"sh", "demo"}, run[slices.Index(run, "-c")+2:])
}

func TestPaneRun_RefusesWhenTheWorkspaceIsNotRunning(t *testing.T) {
	t.Parallel()

	w := newPaneWorld()
	w.sessions = `{"sessions":[{"session_id":"s0","label":"boot"}]}`
	runner := w.runner()
	code, stdout, stderr := paneCLI(t, runner, "run", "-w", "demo", "--label", "p1")
	equal(t, 3, code)
	equal(t, "", stdout)
	equal(t, "utena: list: workspace demo is not running\n", stderr)
	equal(t, 0, len(callsOf(runner, "run")))
}

func TestPaneRun_RefusesATakenLabel(t *testing.T) {
	t.Parallel()

	w := newPaneWorld()
	w.blocks = `{"blocks":[` + blockJSON("block:x", "p1", terminal) + `]}`
	runner := w.runner()
	code, stdout, stderr := paneCLI(t, runner, "run", "-w", "demo", "--label", "p1")
	equal(t, 1, code)
	equal(t, "", stdout)
	equal(t, "utena: panes: p1 already exists\n", stderr)
	equal(t, 0, len(callsOf(runner, "run")))
}

func TestPaneRun_ExitCodesOfRexStepsPassThrough(t *testing.T) {
	t.Parallel()

	for status, want := range map[int]int{2: 2, 3: 3, 5: 4} {
		for step, name := range map[string]string{"ls": "list", "block ls": "panes", "run": "start"} {
			w := newPaneWorld()
			w.failOn[step] = &rex.ExitError{Status: status, Stderr: "boom\n"}
			code, _, stderr := paneCLI(t, w.runner(), "run", "-w", "demo", "--label", "p1")
			if code != want || stderr != "utena: "+name+": boom\n" {
				t.Errorf("%s %d: exit %d, stderr %q", step, status, code, stderr)
			}
		}
	}
}

func TestPaneSendCaptureRm_OneRexCallEach(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		args   []string
		want   []string
		stdout string
		step   string
		key    string
	}{
		{"send", []string{"send", "-w", "demo", "-b", "p1", "--", "-x hi\n"}, []string{"--autostart=false", "send", "-s", "demo", "-b", "p1", "--", "-x hi\n"}, "", "send", "send"},
		{"send block id", []string{"send", "-w", "demo", "-b", "block:0a-1f", "hi"}, []string{"--autostart=false", "send", "-s", "demo", "-b", "block:0a-1f", "--", "hi"}, "", "send", "send"},
		{"capture", []string{"capture", "-w", "demo", "-b", "p1"}, []string{"--autostart=false", "capture", "-s", "demo", "-b", "p1", "--trim", "--unwrap"}, "hello\nhello\n", "capture", "capture"},
		{"rm", []string{"rm", "-w", "demo", "-b", "p1"}, []string{"--autostart=false", "block", "close", "-s", "demo", "p1"}, "", "close", "block close"},
		{"rm block id", []string{"rm", "-w", "demo", "-b", "block:0a-1f"}, []string{"--autostart=false", "block", "close", "-s", "demo", "block:0a-1f"}, "", "close", "block close"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			w := newPaneWorld()
			runner := w.runner()
			code, stdout, stderr := paneCLI(t, runner, tt.args...)
			equal(t, 0, code, stderr)
			equal(t, tt.stdout, stdout)
			equal(t, "", stderr)
			equal(t, [][]string{tt.want}, runner.Calls())

			for status, wantCode := range map[int]int{3: 3, 2: 2, 1: 4, 7: 4} {
				w := newPaneWorld()
				w.failOn[tt.key] = &rex.ExitError{Status: status, Stderr: "boom\n"}
				code, stdout, stderr := paneCLI(t, w.runner(), tt.args...)
				if code != wantCode || stdout != "" || stderr != "utena: "+tt.step+": boom\n" {
					t.Errorf("status %d: exit %d, stdout %q, stderr %q", status, code, stdout, stderr)
				}
			}
			w = newPaneWorld()
			w.failOn[tt.key] = fmt.Errorf("not a rex error")
			code, _, _ = paneCLI(t, w.runner(), tt.args...)
			equal(t, 4, code)
		})
	}
}

func TestPaneLs_ListsTerminalPanesWithTheirRootState(t *testing.T) {
	t.Parallel()

	w := newPaneWorld()
	w.blocks = `{"blocks":[` + strings.Join([]string{
		blockJSON("block:a", "p1", terminal),
		blockJSON("block:note", "notes", "com.superlogical.note"),
		blockJSON("block:b", "agent1", terminal),
		blockJSON("block:c", "", terminal),
		blockJSON("block:d", "quiet", terminal),
	}, ",") + `]}`
	w.status["block:a"] = statusReply(recordJSON("", "working", "", ""), recordJSON("child", "error", "", ""))
	w.status["block:b"] = statusReply(recordJSON("child", "error", "", ""), recordJSON("", "idle", "", ""))
	w.status["block:c"] = statusReply(recordJSON("child", "blocked", "", ""))
	w.status["block:d"] = statusReply()
	runner := w.runner()
	code, stdout, stderr := paneCLI(t, runner, "ls", "-w", "demo")
	equal(t, 0, code, stderr)
	equal(t, "LABEL    STATE\np1       working\nagent1   idle\nblock:c  -\nquiet    -\n", stdout)
	equal(t, 0, len(callsOf(runner, "ls")))
	for _, call := range callsOf(runner, "block") {
		if slices.Contains(call, "call") && slices.Contains(call, "block:note") {
			t.Errorf("status asked for a non-terminal block: %q", call)
		}
	}
	calls := 0
	for _, call := range runner.Calls() {
		if slices.Contains(call, "call") {
			calls++
			equal(t, []string{"--autostart=false", "block", "call", "-s", "demo", "-b"}, call[:6])
			equal(t, "program_status", call[len(call)-1])
			if id := call[6]; !slices.Contains([]string{"block:a", "block:b", "block:c", "block:d"}, id) {
				t.Errorf("status asked for %q, not a block ID from the listing: %q", id, call)
			}
		}
	}
	equal(t, 4, calls)
}

func TestPaneLs_AGoneBlockIsSkipped(t *testing.T) {
	t.Parallel()

	w := newPaneWorld()
	w.blocks = `{"blocks":[` + blockJSON("block:a", "p1", terminal) + "," + blockJSON("block:g", "gone", terminal) + "," + blockJSON("block:b", "p2", terminal) + `]}`
	w.status["block:a"] = statusReply(recordJSON("", "idle", "", ""))
	w.status["block:b"] = statusReply(recordJSON("", "done", "", ""))
	runner := w.runner()
	inner := runner.OnRun
	runner.OnRun = func(args []string) ([]byte, error) {
		if slices.Contains(args, "block:g") {
			return nil, &rex.ExitError{Status: 3, Stderr: "Error: block target \"block:g\" not found\n"}
		}
		return inner(args)
	}
	code, stdout, stderr := paneCLI(t, runner, "ls", "-w", "demo")
	equal(t, 0, code, stderr)
	equal(t, "LABEL  STATE\np1     idle\np2     done\n", stdout)
}

func TestPaneLs_OtherStatusFailuresExitFourNamingTheBlock(t *testing.T) {
	t.Parallel()

	failures := map[string]error{
		"ambiguous": &rex.ExitError{Status: 3, Stderr: "block target is ambiguous\n"},
		"exit 1":    &rex.ExitError{Status: 1, Stderr: "boom\n"},
		"exit 2":    &rex.ExitError{Status: 2, Stderr: "boom\n"},
		"non-rex":   fmt.Errorf("pipe broke"),
	}
	for name, failure := range failures {
		w := newPaneWorld()
		w.blocks = `{"blocks":[` + blockJSON("block:a", "p1", terminal) + `]}`
		runner := w.runner()
		runner.OnRun = func(args []string) ([]byte, error) {
			if slices.Contains(args, "call") {
				return nil, failure
			}
			return w.runner().OnRun(args)
		}
		code, stdout, stderr := paneCLI(t, runner, "ls", "-w", "demo")
		if code != 4 || stdout != "" || !strings.HasPrefix(stderr, "utena: status: block:a: ") {
			t.Errorf("%s: exit %d, stdout %q, stderr %q", name, code, stdout, stderr)
		}
	}
}

func TestPaneLs_ListFailuresPassThrough(t *testing.T) {
	t.Parallel()

	for status, want := range map[int]int{2: 2, 3: 3, 5: 4} {
		w := newPaneWorld()
		w.failOn["block ls"] = &rex.ExitError{Status: status, Stderr: "boom\n"}
		code, _, stderr := paneCLI(t, w.runner(), "ls", "-w", "demo")
		if code != want || stderr != "utena: panes: boom\n" {
			t.Errorf("%d: exit %d, stderr %q", status, code, stderr)
		}
	}
}

func TestPane_ServerFlagIsLookedUpAndOnEveryRexCall(t *testing.T) {
	t.Parallel()

	commands := map[string][]string{
		"run":     {"run", "-w", "demo", "--label", "p1", "--", "cat"},
		"send":    {"send", "-w", "demo", "-b", "p1", "x"},
		"capture": {"capture", "-w", "demo", "-b", "p1"},
		"rm":      {"rm", "-w", "demo", "-b", "p1"},
		"ls":      {"ls", "-w", "demo"},
	}
	for name, args := range commands {
		w := newPaneWorld()
		w.blocks = `{"blocks":[` + blockJSON("block:a", "q1", terminal) + `]}`
		runner := w.runner()
		withServer := slices.Insert(slices.Clone(args), 1, "-S", "sock")
		code, _, stderr := paneCLI(t, runner, withServer...)
		equal(t, 0, code, name+": "+stderr)
		calls := runner.Calls()
		if len(calls) == 0 {
			t.Fatalf("%s: no calls", name)
		}
		for _, call := range calls {
			if call[0] != "--autostart=false" || call[1] != "-S" || call[2] != "unix:///x/r.sock" {
				t.Errorf("%s: call %q lacks --autostart=false -S unix:///x/r.sock", name, call)
			}
		}
	}
}

func TestPane_WithoutServerFlagTheUtenaServerIsNotContacted(t *testing.T) {
	t.Parallel()

	var hits atomic.Int64
	env := fakeEnv(t, fakeHandler(knownHosts, &hits), nil)
	for _, args := range [][]string{
		{"run", "-w", "demo", "--label", "p1"},
		{"send", "-w", "demo", "-b", "p1", "x"},
		{"capture", "-w", "demo", "-b", "p1"},
		{"rm", "-w", "demo", "-b", "p1"},
		{"ls", "-w", "demo"},
	} {
		runner := newPaneWorld().runner()
		code, _, stderr := runPaneCLI(t, env, runner, args...)
		equal(t, 0, code, stderr)
		for _, call := range runner.Calls() {
			if slices.Contains(call, "-S") {
				t.Errorf("%q has -S", call)
			}
		}
	}
	equal(t, int64(0), hits.Load())

	code, _, _ := runPaneCLI(t, env, newPaneWorld().runner(), "ls", "-w", "demo", "-S", "sock")
	equal(t, 0, code)
	equal(t, int64(1), hits.Load())
}

func TestPane_UnknownHostExitsTwoWithoutCallingRex(t *testing.T) {
	t.Parallel()

	runner := newPaneWorld().runner()
	code, _, stderr := paneCLI(t, runner, "ls", "-w", "demo", "-S", "nosuch")
	equal(t, 2, code, stderr)
	equal(t, 0, len(runner.Calls()))
}
