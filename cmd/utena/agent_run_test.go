package main

import (
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/eleonorayaya/utena/internal/rex"
	"github.com/eleonorayaya/utena/internal/workspace"
)

var uuidV4 = regexp.MustCompile("^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$")

const (
	longLimit = 5 * time.Second
	prompt    = `it's "quoted"  with spaces; $HOME`
)

func TestAgentRun_BadInputsExitTwoWithoutCallingRex(t *testing.T) {
	t.Parallel()

	tests := [][]string{
		{"-w", "demo", "Bad"},
		{"-w", "demo", "-bad"},
		{"-w", "demo", strings.Repeat("a", 64)},
		{"-w", "Bad", "agent1"},
		{"agent1"},
		{"-w", "demo"},
		{"-w", "demo", "a", "b", "c"},
		{"-w", "demo", "--kind", "opencode", "agent1"},
		{"-w", "demo", "--kind", "", "agent1"},
		{"-w", "demo", "--kind", "Claude", "agent1"},
		{"-w", "demo", "-s", "x", "agent1"},
		{"-w", "demo", "--json", "agent1"},
		{"-w", "demo", "-b", "x", "agent1"},
		{"-w", "demo", "-C", "x", "agent1"},
		{"-w", "demo", "--timeout", "1s", "agent1"},
		{"-w", "demo", "-v", "agent1"},
		{"-w", "demo", "--color", "agent1"},
		{"-w", "demo", "--autostart", "agent1"},
		{"-w", "demo", "agent1", "-x text"},
	}
	for _, args := range tests {
		for _, kind := range agentKinds {
			runner := newWorld().runner()
			code, stdout, stderr := runAgentCLI(t, runner, longLimit, append([]string{"--kind", kind}, args...)...)
			if code != 2 || stdout != "" || stderr == "" || len(runner.Calls()) != 0 {
				t.Errorf("args %q kind %s: exit %d, stdout %q, stderr %q, calls %q", args, kind, code, stdout, stderr, runner.Calls())
			}
		}
	}
	runner := newWorld().runner()
	code, _, _ := runAgentCLI(t, runner, longLimit, "-w", "demo", "--kind", "opencode", "agent1")
	equal(t, 2, code)
	equal(t, 0, len(runner.Calls()))
}

func TestAgentRun_NoKindMeansClaude(t *testing.T) {
	t.Parallel()

	w := newWorld()
	runner := w.runner()
	code, stdout, stderr := runAgentCLI(t, runner, longLimit, "-w", "demo", "agent1")
	equal(t, 0, code, stderr)
	equal(t, "agent1\n", stdout)
	runs := [][]string{paneRun(runner)}
	if len(runs) != 1 || !slices.Contains(runs[0], wantClaudeScript) {
		t.Fatalf("calls %q", runner.Calls())
	}
}

func TestAgentRun_PromptMayStartWithADashAfterDoubleDash(t *testing.T) {
	t.Parallel()

	w := newWorld()
	runner := w.runner()
	code, _, stderr := runAgentCLI(t, runner, longLimit, "-w", "demo", "agent1", "--", "-x reply")
	equal(t, 0, code, stderr)
	runs := [][]string{paneRun(runner)}
	equal(t, "-x reply", runs[0][len(runs[0])-2])
}

func TestAgentRun_BothKindsShareTheSameBehaviour(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		only   string
		args   []string
		limit  time.Duration
		setup  func(w *world, kind string)
		code   int
		stderr func(kind string) string
		check  func(t *testing.T, kind string, w *world, runner *rex.FakeRunner)
	}{
		{
			name: "starts the pane in the workspace session and prints NAME",
			args: []string{"-w", "demo", "agent1"},
			check: func(t *testing.T, _ string, _ *world, runner *rex.FakeRunner) {
				runs := [][]string{paneRun(runner)}
				want := []string{"--autostart=false", "run", "-s", "demo", "--label", "agent1", "--focus=false", "--json", "--", "sh", "-c"}
				if len(runs) != 1 || !slices.Equal(runs[0][:len(want)], want) {
					t.Fatalf("run calls %q", runs)
				}
				equal(t, "sh", runs[0][len(want)+1])
				equal(t, "demo", runs[0][len(want)+2])
			},
		},
		{
			name: "no session labelled WS",
			args: []string{"-w", "demo", "agent1"},
			setup: func(w *world, _ string) {
				w.sessions = `{"sessions":[{"session_id":"s0","label":"boot"},{"session_id":"s2"}]}`
			},
			code:   3,
			stderr: func(string) string { return "utena: list: workspace demo is not running\n" },
			check: func(t *testing.T, _ string, _ *world, runner *rex.FakeRunner) {
				equal(t, 1, len(runner.Calls()))
			},
		},
		{
			name: "pane NAME already exists",
			args: []string{"-w", "demo", "agent1"},
			setup: func(w *world, _ string) {
				w.blocks = `{"blocks":[{"block_id":"block:x","label":"agent1"}]}`
			},
			code:   1,
			stderr: func(string) string { return "utena: panes: agent1 already exists\n" },
			check: func(t *testing.T, _ string, _ *world, runner *rex.FakeRunner) {
				equal(t, 0, len(callsOf(runner, "run")))
				equal(t, 0, len(callsOf(runner, "events")))
			},
		},
		{
			name: "an empty PROMPT counts as absent",
			args: []string{"-w", "demo", "agent1", ""},
			check: func(t *testing.T, kind string, w *world, runner *rex.FakeRunner) {
				run := paneRun(runner)
				if kind == "claude" {
					equal(t, []string{"sh", "demo", ""}, run[len(run)-4:len(run)-1])
				} else {
					equal(t, []string{"sh", "demo", "agent1"}, run[len(run)-3:])
				}
				equal(t, []string(nil), w.sent())
			},
		},
		{
			name: "WS and PROMPT are separate arguments and never in the script text",
			args: []string{"-w", "demo", "agent1", "--", "-" + prompt},
			check: func(t *testing.T, kind string, w *world, runner *rex.FakeRunner) {
				run := paneRun(runner)
				script := run[slices.Index(run, "-c")+1]
				if strings.Contains(script, "demo") || strings.Contains(script, prompt) {
					t.Errorf("script %q", script)
				}
				if kind == "claude" {
					equal(t, []string{"sh", "demo", "-" + prompt}, run[len(run)-4:len(run)-1])
					return
				}
				equal(t, []string{"sh", "demo", "agent1"}, run[len(run)-3:])
				equal(t, []string{"send:-" + prompt, "key:enter"}, w.sent())
			},
		},
		{
			name: "records from other panes and children are ignored",
			args: []string{"-w", "demo", "agent1"},
			setup: func(w *world, _ string) {
				w.status = statusReply(recordJSON("child", "error", "", ""))
				w.proc.Push(
					statusEvent("block:other", "", "blocked", "permission", "trust this folder"),
					statusEvent("block:other", "", "error", "", ""),
					statusEvent(paneID, "child1", "error", "", ""),
					statusEvent(paneID, "", "idle", "", ""),
				)
			},
			check: func(t *testing.T, _ string, w *world, _ *rex.FakeRunner) {
				equal(t, []string(nil), w.sent())
			},
		},
		{
			name:  "nothing changes within the limit",
			args:  []string{"-w", "demo", "agent1"},
			limit: 50 * time.Millisecond,
			setup: func(w *world, _ string) {
				w.status = statusReply()
			},
			code: 4,
			stderr: func(kind string) string {
				return "utena: ready: " + "timed out waiting for agent1 (pane agent1, " + paneID + ", was left running)\n"
			},
			check: func(t *testing.T, _ string, w *world, _ *rex.FakeRunner) {
				equal(t, []string(nil), w.sent())
			},
		},
		{
			name: "a failing send-key after the pane started",
			only: "crush",
			args: []string{"-w", "demo", "agent1", "x"},
			setup: func(w *world, _ string) {
				w.failOn["send-key"] = &rex.ExitError{Status: 3, Stderr: "boom\n"}
			},
			code: 4,
		},
		{
			name: "a failing send after the pane started",
			only: "crush",
			args: []string{"-w", "demo", "agent1", "x"},
			setup: func(w *world, _ string) {
				w.failOn["send"] = &rex.ExitError{Status: 2, Stderr: "boom\n"}
			},
			code: 4,
		},
		{
			name: "-S is on every rex call",
			args: []string{"-S", "sock", "-w", "demo", "agent1", "x"},
			check: func(t *testing.T, kind string, w *world, runner *rex.FakeRunner) {
				calls := runner.Calls()
				if len(calls) < 6 {
					t.Fatalf("calls %q", calls)
				}
				for _, call := range calls {
					if i := slices.Index(call, "-S"); i != 1 || call[2] != "unix:///x/r.sock" {
						t.Errorf("call %q lacks -S unix:///x/r.sock (the record entry for sock)", call)
					}
				}
			},
		},
	}
	for _, tt := range tests {
		for _, kind := range agentKinds {
			if tt.only != "" && tt.only != kind {
				continue
			}
			t.Run(tt.name+"/"+kind, func(t *testing.T) {
				t.Parallel()
				w := newWorld()
				if tt.setup != nil {
					tt.setup(w, kind)
				}
				runner := w.runner()
				limit := tt.limit
				if limit == 0 {
					limit = longLimit
				}
				code, stdout, stderr := runAgentCLI(t, runner, limit, append([]string{"--kind", kind}, tt.args...)...)
				equal(t, tt.code, code, stderr)
				if tt.code == 0 {
					equal(t, "agent1\n", stdout)
					equal(t, "", stderr)
				} else {
					equal(t, "", stdout)
				}
				if tt.stderr != nil {
					equal(t, tt.stderr(kind), stderr)
				}
				if tt.code == 4 && tt.limit == 0 && (!strings.Contains(stderr, "agent1") || !strings.Contains(stderr, paneID)) {
					t.Errorf("stderr %q", stderr)
				}
				if tt.check != nil {
					tt.check(t, kind, w, runner)
				}
			})
		}
	}
}

func TestAgentRun_ExitCodesOfRexStepsPassThrough(t *testing.T) {
	t.Parallel()

	for _, kind := range agentKinds {
		for status, want := range map[int]int{2: 2, 3: 3, 5: 4} {
			for _, step := range []string{"ls", "block", "run"} {
				w := newWorld()
				runner := w.runner()
				inner := runner.OnRun
				runner.OnRun = func(args []string) ([]byte, error) {
					if cmd, _ := commandOf(args); cmd == step && !slices.Contains(args, "--wait") {
						return nil, &rex.ExitError{Status: status, Stderr: "boom\n"}
					}
					return inner(args)
				}
				code, _, stderr := runAgentCLI(t, runner, longLimit, "-w", "demo", "--kind", kind, "agent1")
				name := map[string]string{"ls": "list", "block": "panes", "run": "start"}[step]
				if code != want || !strings.HasPrefix(stderr, "utena: "+name+": ") {
					t.Errorf("%s %s %d: exit %d, stderr %q", kind, step, status, code, stderr)
				}
			}
		}
	}
}

func TestAgentRunClaude_LaunchScriptAndPromptArguments(t *testing.T) {
	t.Parallel()

	for _, p := range []string{"", "reply"} {
		w := newWorld()
		runner := w.runner()
		args := []string{"-w", "demo", "agent1"}
		if p != "" {
			args = append(args, p)
		}
		code, _, stderr := runAgentCLI(t, runner, longLimit, args...)
		equal(t, 0, code, stderr)
		run := paneRun(runner)
		equal(t, wantClaudeScript, run[slices.Index(run, "-c")+1])
		tail := run[slices.Index(run, "-c")+2:]
		equal(t, []string{"sh", "demo", p}, tail[:3])
		equal(t, 4, len(tail))
		if !uuidV4.MatchString(tail[3]) {
			t.Errorf("session id %q is not a version 4 UUID", tail[3])
		}
	}
	if !strings.Contains(wantClaudeScript, "-- \"$2\"") {
		t.Fatal("the script has no -- before the prompt expansion")
	}
}

func TestAgentRunCrush_LaunchScriptCreatesInitBeforeExecAndTakesNoPrompt(t *testing.T) {
	t.Parallel()

	w := newWorld()
	runner := w.runner()
	code, _, stderr := runAgentCLI(t, runner, longLimit, "--kind", "crush", "-w", "demo", "agent1", "reply")
	equal(t, 0, code, stderr)
	run := paneRun(runner)
	script := run[slices.Index(run, "-c")+1]
	equal(t, wantCrushScript, script)
	initAt := strings.Index(script, "/init")
	if initAt < 0 || initAt > strings.Index(script, "exec crush") || !strings.HasSuffix(script, "--continue") || !strings.Contains(script, "exec crush --data-dir") {
		t.Errorf("script %q", script)
	}
	equal(t, []string{"sh", "demo", "agent1"}, run[slices.Index(run, "-c")+2:])
}

func TestAgentRunCrush_ReadyScreenWithoutPromptSendsNothing(t *testing.T) {
	t.Parallel()

	w := newWorld()
	code, stdout, stderr := runAgentCLI(t, w.runner(), longLimit, "--kind", "crush", "-w", "demo", "agent1")
	equal(t, 0, code, stderr)
	equal(t, "agent1\n", stdout)
	equal(t, []string{"capture"}, w.log)
}

func TestAgentRunCrush_PromptIsSentOnceThenEnterAndDoesNotWaitForDone(t *testing.T) {
	t.Parallel()

	for _, p := range []string{"reply with just the word ok", prompt, "-x reply", "/help"} {
		w := newWorld()
		code, _, stderr := runAgentCLI(t, w.runner(), longLimit, "--kind", "crush", "-w", "demo", "agent1", "--", p)
		equal(t, 0, code, stderr)
		equal(t, []string{"capture", "send:" + p, "key:enter"}, w.log)
	}
}

func TestAgentRunCrush_ScreensThatAreNotReadySendNothing(t *testing.T) {
	t.Parallel()

	screens := map[string]string{
		"picker":                 crushPicker,
		"init":                   crushInit,
		"permission":             crushPerm,
		"blank":                  "",
		"claude":                 claudeIdle,
		"picker with the marker": crushPicker + " / or ctrl+p commands\n",
	}
	for name, screen := range screens {
		for _, p := range []string{"", "reply"} {
			w := newWorld()
			w.screen = screen
			args := []string{"--kind", "crush", "-w", "demo", "agent1"}
			if p != "" {
				args = append(args, p)
			}
			code, stdout, stderr := runAgentCLI(t, w.runner(), longLimit, args...)
			equal(t, 4, code, name)
			equal(t, "", stdout)
			equal(t, "utena: ready: the screen is not the ready screen (pane agent1, "+paneID+", was left running)\n", stderr, name)
			equal(t, []string{"capture"}, w.log, name)
		}
	}
}

func TestAgentRunCrush_FirstRecordThatIsNotIdleSendsNothing(t *testing.T) {
	t.Parallel()

	for _, state := range []string{"error", "working", "blocked", "done"} {
		w := newWorld()
		w.status = statusReply(recordJSON("", state, "", ""))
		code, _, stderr := runAgentCLI(t, w.runner(), longLimit, "--kind", "crush", "-w", "demo", "agent1", "reply")
		equal(t, 4, code, state)
		equal(t, "utena: ready: state "+state+" (pane agent1, "+paneID+", was left running)\n", stderr)
		equal(t, []string(nil), w.log)
	}
}

func TestAgentRunCrush_WaitsForTheFirstRecordFromEvents(t *testing.T) {
	t.Parallel()

	w := newWorld()
	w.status = statusReply()
	w.proc.Push(statusEvent(paneID, "", "idle", "", ""))
	code, _, stderr := runAgentCLI(t, w.runner(), longLimit, "--kind", "crush", "-w", "demo", "agent1", "reply")
	equal(t, 0, code, stderr)
	equal(t, []string{"capture", "send:reply", "key:enter"}, w.log)
}

func trustCalls(runner *rex.FakeRunner) [][]string {
	var out [][]string
	for _, call := range callsOf(runner, "run") {
		if slices.Contains(call, "--wait") && slices.Contains(call, workspace.TrustScript) {
			out = append(out, call)
		}
	}
	return out
}

func TestAgentRunClaude_TrustStepIsOneWaitingRunBeforeSubscribeAndThePane(t *testing.T) {
	t.Parallel()

	w := newWorld()
	runner := w.runner()
	code, _, stderr := runAgentCLI(t, runner, longLimit, "-S", "h", "-w", "demo", "agent1", "reply")
	equal(t, 0, code, stderr)
	trust := trustCalls(runner)
	if len(trust) != 1 {
		t.Fatalf("trust calls %q", trust)
	}
	call := trust[0]
	want := []string{"--autostart=false", "-S", "h", "run", "-s", "demo", "--wait", "--focus=false", "--", "sh", "-c", workspace.TrustScript, "sh", workspace.TrustProgram}
	equal(t, want, call)
	if strings.Contains(workspace.TrustScript, "demo") || strings.Contains(workspace.TrustScript, "perl -e '") || strings.Contains(workspace.TrustScript, "hasTrustDialogAccepted") {
		t.Errorf("script %q", workspace.TrustScript)
	}
	var order []string
	for _, c := range runner.Calls() {
		cmd, _ := commandOf(c)
		switch {
		case cmd == "run" && slices.Contains(c, workspace.TrustScript):
			order = append(order, "trust")
		case cmd == "run" && slices.Contains(c, "--wait"):
			order = append(order, "record")
		case cmd == "run":
			order = append(order, "pane")
		case cmd == "events":
			order = append(order, "events")
		}
	}
	equal(t, []string{"record", "trust", "record", "events", "pane"}, order)
}

func TestAgentRunCrush_MakesNoTrustCall(t *testing.T) {
	t.Parallel()

	w := newWorld()
	runner := w.runner()
	code, _, stderr := runAgentCLI(t, runner, longLimit, "--kind", "crush", "-w", "demo", "agent1")
	equal(t, 0, code, stderr)
	equal(t, 0, len(trustCalls(runner)))
}

func TestAgentRunClaude_TrustScriptExitsMapToExitCodes(t *testing.T) {
	t.Parallel()

	tests := []struct {
		status int
		code   int
		msg    string
	}{
		{8, 4, "utena: trust: ~/utena not found on the host\n"},
		{20, 4, "utena: trust: ~/.claude.json not found on the host; run claude there once\n"},
		{21, 4, "utena: trust: ~/.claude.json not changed: not in the expected shape\n"},
		{22, 4, "utena: trust: could not write ~/.claude.json; it was left as it was\n"},
		{23, 4, "utena: trust: ~/.claude.json kept changing; try again\n"},
		{24, 4, "utena: trust: perl with JSON::PP not found on the host\n"},
		{2, 2, ""},
		{3, 3, ""},
		{5, 4, ""},
	}
	for _, tt := range tests {
		w := newWorld()
		w.trustExit = tt.status
		runner := w.runner()
		code, stdout, stderr := runAgentCLI(t, runner, longLimit, "-w", "demo", "agent1", "reply")
		equal(t, tt.code, code, tt.status)
		equal(t, "", stdout)
		if tt.msg != "" {
			equal(t, tt.msg, stderr, tt.status)
		} else if !strings.HasPrefix(stderr, "utena: trust: ") {
			t.Errorf("status %d: stderr %q", tt.status, stderr)
		}
		equal(t, 0, len(callsOf(runner, "events")), "nothing subscribed")
		if paneRun(runner) != nil {
			t.Errorf("a pane was started: %q", runner.Calls())
		}
		equal(t, []string(nil), w.log)
	}
}

func TestAgentRunClaude_NeverCapturesOrSendsKeys(t *testing.T) {
	t.Parallel()

	for _, record := range []string{recordJSON("", "idle", "", ""), recordJSON("", "blocked", "permission", "trust this folder")} {
		w := newWorld()
		w.status = statusReply(record)
		runAgentCLI(t, w.runner(), longLimit, "-w", "demo", "agent1", "reply")
		equal(t, []string(nil), w.log)
	}
}

func TestAgentRunClaude_FirstRecordDecides(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		record string
		code   int
		stderr string
	}{
		{"trust dialog", recordJSON("", "blocked", "permission", "trust this folder"), 4, "utena: trust: the dialog is still showing (pane agent1, " + paneID + ", was left running)\n"},
		{"idle", recordJSON("", "idle", "", ""), 0, ""},
		{"working", recordJSON("", "working", "", ""), 0, ""},
		{"done", recordJSON("", "done", "", ""), 0, ""},
		{"another permission prompt", recordJSON("", "blocked", "permission", "allow network: example.com"), 0, ""},
		{"auth", recordJSON("", "blocked", "auth", "sign in"), 0, ""},
	}
	for _, tt := range tests {
		w := newWorld()
		w.status = statusReply(tt.record)
		code, _, stderr := runAgentCLI(t, w.runner(), longLimit, "-w", "demo", "agent1")
		equal(t, tt.code, code, tt.name)
		equal(t, tt.stderr, stderr, tt.name)
	}
}

func TestAgentRunClaude_FirstRecordMayComeFromEvents(t *testing.T) {
	t.Parallel()

	w := newWorld()
	w.status = statusReply()
	w.proc.Push(statusEvent(paneID, "", "blocked", "permission", "trust this folder"))
	code, _, stderr := runAgentCLI(t, w.runner(), longLimit, "-w", "demo", "agent1")
	equal(t, 4, code)
	equal(t, "utena: trust: the dialog is still showing (pane agent1, "+paneID+", was left running)\n", stderr)

	w = newWorld()
	w.status = statusReply()
	w.proc.Push(statusEvent(paneID, "", "idle", "", ""))
	code, _, _ = runAgentCLI(t, w.runner(), longLimit, "-w", "demo", "agent1")
	equal(t, 0, code)
}
