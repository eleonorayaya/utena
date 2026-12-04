package main

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/eleonorayaya/utena/internal/rex"
)

func paneLabelPad(stdout, label string) int {
	return strings.Index(stdout, "STATE") - len(label)
}

type seqBlock struct {
	id     string
	label  string
	screen string
	cat    bool
	status string
}

type seqWorld struct {
	mu     sync.Mutex
	blocks []*seqBlock
	proc   *rex.FakeProcess
	t      *testing.T
	ocs    []*fakeOpenCode
}

func newSeqWorld(t *testing.T) *seqWorld {
	return &seqWorld{
		t:      t,
		proc:   rex.NewFakeProcess(1),
		blocks: []*seqBlock{{id: "block:shell", label: "shell", status: `{"records":[]}`}},
	}
}

func (w *seqWorld) runner() *rex.FakeRunner {
	return &rex.FakeRunner{OnRun: w.onRun, Proc: w.proc}
}

func (w *seqWorld) find(target string) (*seqBlock, error) {
	var matches []*seqBlock
	for _, b := range w.blocks {
		if b.id == target || b.label == target {
			matches = append(matches, b)
		}
	}
	switch len(matches) {
	case 0:
		return nil, &rex.ExitError{Status: 3, Stderr: fmt.Sprintf("Error: block target %q not found\n", target)}
	case 1:
		return matches[0], nil
	}
	return nil, &rex.ExitError{Status: 3, Stderr: fmt.Sprintf("Error: block target %q is ambiguous\n", target)}
}

func (w *seqWorld) setStatus(label, status string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	b, err := w.find(label)
	if err != nil {
		w.t.Fatal(err)
	}
	b.status = status
}

func (w *seqWorld) onRun(args []string) ([]byte, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	cmd, sub := commandOf(args)
	last := args[len(args)-1]
	flag := func(name string) string { return args[slices.Index(args, name)+1] }
	switch {
	case cmd == "ls":
		return []byte(`{"sessions":[{"session_id":"s0","label":"boot"},{"session_id":"s1","label":"demo"}]}`), nil
	case cmd == "block" && sub == "ls":
		var items []string
		for _, b := range w.blocks {
			items = append(items, blockJSON(b.id, b.label, terminal))
		}
		return []byte(`{"blocks":[` + strings.Join(items, ",") + `]}`), nil
	case cmd == "block" && sub == "call":
		b, err := w.find(flag("-b"))
		if err != nil {
			return nil, err
		}
		return []byte(b.status), nil
	case cmd == "block" && sub == "close":
		b, err := w.find(last)
		if err != nil {
			return nil, err
		}
		w.blocks = slices.DeleteFunc(w.blocks, func(o *seqBlock) bool { return o == b })
		return nil, nil
	case cmd == "cp":
		return nil, nil
	case cmd == "run" && slices.Contains(args, "--wait"):
		return nil, nil
	case cmd == "run":
		b := &seqBlock{id: fmt.Sprintf("block:%03d", len(w.blocks)), label: flag("--label"), status: `{"records":[]}`}
		script := args[slices.Index(args, "-c")+1]
		switch {
		case strings.Contains(script, "exec claude"):
			b.screen, b.status = claudeIdle, string(rex.Fixture(w.t, "status-e2-idle"))
		case strings.Contains(script, "exec opencode"):
			b.screen, b.status = ocReadyScreen, string(rex.Fixture(w.t, "status-app-idle"))
			port, err := strconv.Atoi(last)
			if err != nil {
				return nil, err
			}
			w.ocs = append(w.ocs, newOpenCode(port))
		default:
			b.cat = last == "cat"
		}
		w.blocks = append(w.blocks, b)
		return []byte(`{"block_ids":["` + b.id + `"]}`), nil
	case cmd == "send":
		b, err := w.find(flag("-b"))
		if err != nil {
			return nil, err
		}
		b.screen += last
		if b.cat && strings.HasSuffix(last, "\n") {
			b.screen += last
		}
		return nil, nil
	case cmd == "capture":
		b, err := w.find(flag("-b"))
		if err != nil {
			return nil, err
		}
		return []byte(b.screen), nil
	}
	return nil, fmt.Errorf("unexpected call %q", args)
}

func plainRuns(runner *rex.FakeRunner, label string) [][]string {
	var out [][]string
	for _, call := range callsOf(runner, "run") {
		if !slices.Contains(call, "--wait") && slices.Contains(call, label) {
			out = append(out, call)
		}
	}
	return out
}

func statusCalls(runner *rex.FakeRunner) [][]string {
	var out [][]string
	for _, call := range runner.Calls() {
		if slices.Contains(call, "program_status") && slices.Contains(call, "call") {
			out = append(out, call)
		}
	}
	return out
}

func TestPane_WholeSequenceOnAFakeRex(t *testing.T) {
	t.Parallel()

	w := newSeqWorld(t)
	runner := w.runner()
	pane := func(args ...string) (int, string, string) { return paneCLI(t, runner, args...) }

	code, stdout, stderr := pane("run", "-w", "demo", "--label", "p1", "--", "sh", "-c", "cat")
	equal(t, 0, code, stderr)
	equal(t, "p1\n", stdout)
	code, stdout, _ = pane("ls", "-w", "demo")
	equal(t, 0, code)
	equal(t, "LABEL  STATE\nshell  -\np1     -\n", stdout)

	code, _, stderr = pane("send", "-w", "demo", "-b", "p1", "hello\n")
	equal(t, 0, code, stderr)
	code, stdout, _ = pane("capture", "-w", "demo", "-b", "p1")
	equal(t, 0, code)
	equal(t, "hello\nhello\n", stdout)

	code, _, stderr = pane("run", "-w", "demo", "--label", "p1", "--", "sh", "-c", "cat")
	equal(t, 1, code)
	equal(t, "utena: panes: p1 already exists\n", stderr)
	equal(t, 1, len(plainRuns(runner, "p1")))

	code, stdout, stderr = pane("rm", "-w", "demo", "-b", "p1")
	equal(t, 0, code, stderr)
	equal(t, "", stdout)
	code, stdout, _ = pane("ls", "-w", "demo")
	equal(t, 0, code)
	equal(t, "LABEL  STATE\nshell  -\n", stdout)
	code, _, _ = pane("send", "-w", "demo", "-b", "p1", "x\n")
	equal(t, 3, code)

	code, _, stderr = pane("run", "-w", "demo", "--label", "sh1")
	equal(t, 0, code, stderr)
	run := plainRuns(runner, "sh1")[0]
	equal(t, []string{"sh", "demo"}, run[slices.Index(run, "-c")+2:])

	for _, kind := range []struct{ name, idle, working string }{
		{"claude", "status-e2-idle", ""},
		{"opencode", "status-app-idle", "status-app-working"},
	} {
		label := "agent-" + kind.name
		code, stdout, stderr = runAgentCLI(t, runner, longLimit, "-w", "demo", "--kind", kind.name, label)
		equal(t, 0, code, kind.name+": "+stderr)
		equal(t, label+"\n", stdout)

		code, stdout, stderr = pane("ls", "-w", "demo")
		equal(t, 0, code, stderr)
		if !slices.Contains(strings.Split(stdout, "\n"), label+strings.Repeat(" ", paneLabelPad(stdout, label))+"idle") {
			t.Errorf("%s: ls %q", kind.name, stdout)
		}
		if kind.working != "" {
			w.setStatus(label, string(rex.Fixture(t, kind.working)))
			_, stdout, _ = pane("ls", "-w", "demo")
			if !slices.Contains(strings.Split(stdout, "\n"), label+strings.Repeat(" ", paneLabelPad(stdout, label))+"working") {
				t.Errorf("%s: ls %q", kind.name, stdout)
			}
		}

		want := claudeIdle
		if kind.name == "opencode" {
			want = ocReadyScreen
		}
		code, stdout, _ = pane("capture", "-w", "demo", "-b", label)
		equal(t, 0, code)
		equal(t, want, stdout)

		before := len(callsOf(runner, "run"))
		code, _, stderr = pane("run", "-w", "demo", "--label", label)
		equal(t, 1, code)
		equal(t, "utena: panes: "+label+" already exists\n", stderr)
		equal(t, before, len(callsOf(runner, "run")))
	}

	for _, call := range statusCalls(runner) {
		if got := call[slices.Index(call, "-b")+1]; !strings.HasPrefix(got, "block:") {
			t.Errorf("status asked for %q, not a block ID: %q", got, call)
		}
	}
}
