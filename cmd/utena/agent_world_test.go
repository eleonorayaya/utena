package main

import (
	"bytes"
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/eleonorayaya/utena/internal/rex"
	"github.com/eleonorayaya/utena/internal/testsupport"
	"github.com/eleonorayaya/utena/internal/workspace"
)

const (
	paneID = "block:pane1"

	claudeIdle = "  Claude Code\n\n ❯ reply with just the word ok\n"
)

var (
	wantClaudeScript, _ = workspace.Claude{}.Launch("", "", "", "", workspace.LaunchOptions{})
	wantClaudeResume, _ = workspace.Claude{}.Resume("", "", "", workspace.LaunchOptions{})
	agentKinds          = []string{"claude", "opencode"}
	statusKinds         = []string{"claude", "other"}
)

func recordJSON(id, state, kind, msg string) string {
	s := fmt.Sprintf(`{"id":%q,"state":%q`, id, state)
	if kind != "" {
		s += fmt.Sprintf(`,"kind":%q`, kind)
	}
	if msg != "" {
		s += fmt.Sprintf(`,"msg":%q`, msg)
	}
	return s + `,"app":"x"}`
}

func statusReply(records ...string) string {
	return `{"records":[` + strings.Join(records, ",") + `]}`
}

func statusEvent(block, id, state, kind, msg string) []byte {
	return []byte(fmt.Sprintf(`{"type":"session_event","payload":{"session_id":"session:s1","event":{"type":"block_event","payload":{"block_id":%q,"name":"program_status_changed","payload":{"id":%q,"record":%s,"reason":"report"}}}}}`,
		block, id, strings.Replace(recordJSON("", state, kind, msg), `"id":"",`, "", 1)))
}

type statusStep struct {
	reply string
	err   error
}

type world struct {
	mu        sync.Mutex
	proc      *rex.FakeProcess
	sessions  string
	blocks    string
	status    string
	screen    string
	log       []string
	ops       []string
	failOn    map[string]error
	onKey     func(w *world, key string)
	onText    func(w *world, text string)
	trustExit int
	statuses  map[string]string
	statusSeq map[string][]statusStep
	keys      int
	keyFail   map[int]error
	scriptErr map[string]*rex.ExitError
	parked    map[string]bool
	ocs       []*fakeOpenCode
	ocSetup   func(o *fakeOpenCode)
	onNew     func(w *world)
}

func (w *world) opencode() *fakeOpenCode {
	w.mu.Lock()
	defer w.mu.Unlock()
	if len(w.ocs) == 0 {
		return nil
	}
	return w.ocs[len(w.ocs)-1]
}

func newWorld() *world {
	return &world{
		proc:      rex.NewFakeProcess(1),
		sessions:  `{"sessions":[{"session_id":"s0","label":"boot"},{"session_id":"s1","label":"demo"}]}`,
		blocks:    `{"blocks":[{"block_id":"block:shell","label":"shell","flavor":"com.superlogical.terminal.shell"}]}`,
		status:    statusReply(recordJSON("", "idle", "", "")),
		screen:    ocReadyScreen,
		failOn:    map[string]error{},
		statuses:  map[string]string{},
		statusSeq: map[string][]statusStep{},
		keyFail:   map[int]error{},
		scriptErr: map[string]*rex.ExitError{},
		parked:    map[string]bool{},
	}
}

func scriptKind(args []string) string {
	i := slices.Index(args, "-c")
	if i < 0 || i+1 >= len(args) {
		return ""
	}
	script := args[i+1]
	switch {
	case script == workspace.TrustScript:
		return "trust"
	case strings.Contains(script, "mkdir -p \"$HOME/utena/workspaces/$1/.utena/agents\"") && strings.Contains(script, "exit 8"):
		return "read"
	case strings.Contains(script, "printf 'kind="):
		return "write"
	case strings.Contains(script, "rm -rf"):
		return "delete"
	case script == workspace.ParkScript:
		return "park"
	case strings.Contains(script, ".utena/park/$2") && strings.Contains(script, "exit 20"):
		return "parked"
	case strings.HasPrefix(script, "rm -f ") && strings.Contains(script, ".utena/park/$2"):
		return "unpark"
	}
	return "other"
}

func (w *world) runner() *rex.FakeRunner {
	return &rex.FakeRunner{OnRun: w.onRun, Proc: w.proc}
}

func commandOf(args []string) (string, string) {
	i := 0
	if i < len(args) && args[i] == "--autostart=false" {
		i++
	}
	if i < len(args) && args[i] == "-S" {
		i += 2
	}
	if i >= len(args) {
		return "", ""
	}
	if i+1 < len(args) {
		return args[i], args[i+1]
	}
	return args[i], ""
}

func (w *world) onRun(args []string) ([]byte, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	cmd, sub := commandOf(args)
	last := args[len(args)-1]
	switch cmd {
	case "ls":
		return []byte(w.sessions), nil
	case "new":
		if w.onNew != nil {
			w.onNew(w)
		}
		return []byte(`{"session_id":"session:new"}`), nil
	case "kill":
		w.ops = append(w.ops, "kill:"+last)
		return nil, w.failOn["kill"]
	case "cp":
		return nil, w.failOn["cp"]
	case "block":
		switch sub {
		case "ls":
			return []byte(w.blocks), nil
		case "close":
			w.ops = append(w.ops, "close:"+last)
			return nil, w.failOn["close"]
		}
		if i := slices.Index(args, "-b"); i >= 0 {
			block := args[i+1]
			if steps := w.statusSeq[block]; len(steps) > 0 {
				step := steps[0]
				if len(steps) > 1 {
					w.statusSeq[block] = steps[1:]
				}
				return []byte(step.reply), step.err
			}
			if status, ok := w.statuses[block]; ok {
				return []byte(status), w.failOn["status"]
			}
		}
		return []byte(w.status), w.failOn["status"]
	case "window":
		if sub == "rename" {
			w.ops = append(w.ops, "rename:"+args[len(args)-2]+"="+last)
		}
		return nil, nil
	case "run":
		if slices.Contains(args, "--wait") {
			kind := scriptKind(args)
			if kind != "other" {
				w.ops = append(w.ops, "script:"+kind)
			}
			if kind == "parked" && !w.parked[last] {
				return nil, &rex.ExitError{Status: 20}
			}
			if kind == "trust" && w.trustExit != 0 {
				return nil, &rex.ExitError{Status: w.trustExit, Stderr: "boom\n"}
			}
			if err := w.scriptErr[kind]; err != nil {
				return nil, err
			}
		}
		if i := slices.Index(args, wantOpenCodeScript); i >= 0 && !slices.Contains(args, "--wait") {
			port, err := strconv.Atoi(args[i+4])
			if err != nil {
				return nil, err
			}
			oc := newOpenCode(port)
			if w.ocSetup != nil {
				w.ocSetup(oc)
			}
			w.ocs = append(w.ocs, oc)
		}
		return []byte(`{"window_id":"window:w","block_ids":["` + paneID + `"],"revision":2}`), nil
	case "capture":
		w.log = append(w.log, "capture")
		return []byte(w.screen), w.failOn["capture"]
	case "send":
		w.log = append(w.log, "send:"+last)
		if w.onText != nil {
			w.onText(w, last)
		}
		return nil, w.failOn["send"]
	case "send-key":
		w.log = append(w.log, "key:"+last)
		w.keys++
		if err := w.failOn["send-key"]; err != nil {
			return nil, err
		}
		if err := w.keyFail[w.keys]; err != nil {
			return nil, err
		}
		if w.onKey != nil {
			w.onKey(w, last)
		}
		return nil, nil
	}
	return nil, fmt.Errorf("unexpected call %q", args)
}

func (w *world) sent() []string {
	w.mu.Lock()
	defer w.mu.Unlock()
	var out []string
	for _, entry := range w.log {
		if entry != "capture" {
			out = append(out, entry)
		}
	}
	return out
}

func callsOf(runner *rex.FakeRunner, cmd string) [][]string {
	var out [][]string
	for _, call := range runner.Calls() {
		if c, _ := commandOf(call); c == cmd {
			out = append(out, call)
		}
	}
	return out
}

func runAgentCLIRemote(t *testing.T, runner *rex.FakeRunner, limit time.Duration, args ...string) (int, string, string) {
	t.Helper()
	return runWithRemote(t, runner, &workspace.FakeFiles{}, limit, append([]string{"agent", "new", "--no-wait"}, args...)...)
}

func runAgentCLI(t *testing.T, runner *rex.FakeRunner, limit time.Duration, args ...string) (int, string, string) {
	t.Helper()
	return runWith(t, runner, &workspace.FakeFiles{}, limit, append([]string{"agent", "new", "--no-wait"}, args...)...)
}

func runWith(t *testing.T, runner *rex.FakeRunner, files *workspace.FakeFiles, limit time.Duration, args ...string) (int, string, string) {
	t.Helper()
	rw := newUtenaWorld(t, "", "demo")
	rw.seedFrom("demo", files)
	return runWithUtena(t, rw, runner, files, limit, args...)
}

// runWithRemote is runWith with this machine on host "h" and demo on the host "sock", so
// every call reaches Rex through the endpoint unix:///x/r.sock.
func runWithRemote(t *testing.T, runner *rex.FakeRunner, files *workspace.FakeFiles, limit time.Duration, args ...string) (int, string, string) {
	t.Helper()
	rw := newUtenaWorld(t, "h", "demo")
	rw.placeOn("demo", "sock")
	rw.seedFrom("demo", files)
	return runWithUtena(t, rw, runner, files, limit, args...)
}

func runWithUtena(t *testing.T, rw *utenaWorld, runner *rex.FakeRunner, files *workspace.FakeFiles, limit time.Duration, args ...string) (int, string, string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), testsupport.PatientTimeout)
	defer cancel()
	var stdout, stderr bytes.Buffer
	client := rex.NewClient(runner)
	svc := services{workspace: workspace.NewService(client, files, workspace.FixedSuffix("t0"), limit, rw.client, testLocal()), rex: client, utena: rw.client}
	code := runWithStuck(ctx, args, &stdout, &stderr, svc, rw.env)
	return code, stdout.String(), stderr.String()
}

// withoutPrograms drops the two embedded Claude programs (merge.pl and move.pl) from a run call, so
// tests that count arguments see the workspace, the name, the prompt and the ID as before.
func withoutPrograms(call []string) []string {
	return slices.DeleteFunc(slices.Clone(call), func(arg string) bool {
		return arg == workspace.MergeProgram || arg == workspace.MoveProgram
	})
}

// rawPaneRun is the call that starts the agent's pane (the first `run` without `--wait`), as made.
func rawPaneRun(runner *rex.FakeRunner) []string {
	for _, call := range callsOf(runner, "run") {
		if !slices.Contains(call, "--wait") {
			return call
		}
	}
	return nil
}

func paneRun(runner *rex.FakeRunner) []string {
	if call := rawPaneRun(runner); call != nil {
		return withoutPrograms(call)
	}
	return nil
}

func (w *world) operations() []string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return slices.Clone(w.ops)
}
