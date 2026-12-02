package main

import (
	"bytes"
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/eleonorayaya/utena/internal/rex"
	"github.com/eleonorayaya/utena/internal/workspace"
)

const (
	paneID           = "block:pane1"
	wantClaudeScript = `cd "$HOME/utena/workspaces/$1" && p=$2 && i=$3 && shift 3 && exec claude --settings '{"tui":"default"}' --session-id "$i" "$@" ${p:+-- "$p"}`
	wantCrushScript  = `cd "$HOME/utena/workspaces/$1" && n=$2 && shift 2 && mkdir -p ".utena/crush/$n" && { [ -e ".utena/crush/$n/init" ] || : > ".utena/crush/$n/init"; } && exec crush --data-dir ".utena/crush/$n" --continue "$@"`
	wantClaudeResume = `cd "$HOME/utena/workspaces/$1" || exit 1; i=$2; shift 2; claude --settings '{"tui":"default"}' "$@" --resume "$i" || claude --settings '{"tui":"default"}' "$@" --session-id "$i"`

	claudeIdle = "  Claude Code\n\n ❯ reply with just the word ok\n"

	crushReady  = "   /tmp/ws\n\n  ◇ m via Fake\n\n   > Ready?\n :::\n\n tab change focus • / or ctrl+p commands • shift+tab mode • ctrl+m models …\n"
	crushPicker = " Charm™  v0.104.0\n\n To start, let's choose a provider and model.\n\n > Find your fave\n\n ↑/↓ choose • enter confirm\n"
	crushInit   = " Would you like to initialize this project?\n\n   Yep!   Nope\n\n ctrl+c quit • ctrl+g more\n"
	crushPerm   = " Permission Required\n Tool bash\n Allow / Allow touch for Session / Deny\n esc cancel • tab focus chat • shift+tab mode • / or ctrl+p commands …\n"
)

var agentKinds = []string{"claude", "crush"}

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
	trustExit int
	statuses  map[string]string
	scriptErr map[string]*rex.ExitError
}

func newWorld() *world {
	return &world{
		proc:      rex.NewFakeProcess(1),
		sessions:  `{"sessions":[{"session_id":"s0","label":"boot"},{"session_id":"s1","label":"demo"}]}`,
		blocks:    `{"blocks":[{"block_id":"block:shell","label":"shell","flavor":"com.superlogical.terminal.shell"}]}`,
		status:    statusReply(recordJSON("", "idle", "", "")),
		screen:    crushReady,
		failOn:    map[string]error{},
		statuses:  map[string]string{},
		scriptErr: map[string]*rex.ExitError{},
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
			if status, ok := w.statuses[args[i+1]]; ok {
				return []byte(status), w.failOn["status"]
			}
		}
		return []byte(w.status), w.failOn["status"]
	case "run":
		if slices.Contains(args, "--wait") {
			kind := scriptKind(args)
			if kind != "other" {
				w.ops = append(w.ops, "script:"+kind)
			}
			if kind == "trust" && w.trustExit != 0 {
				return nil, &rex.ExitError{Status: w.trustExit, Stderr: "boom\n"}
			}
			if err := w.scriptErr[kind]; err != nil {
				return nil, err
			}
		}
		return []byte(`{"window_id":"window:w","block_ids":["` + paneID + `"],"revision":2}`), nil
	case "capture":
		w.log = append(w.log, "capture")
		return []byte(w.screen), w.failOn["capture"]
	case "send":
		w.log = append(w.log, "send:"+last)
		return nil, w.failOn["send"]
	case "send-key":
		w.log = append(w.log, "key:"+last)
		if err := w.failOn["send-key"]; err != nil {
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

func runAgentCLI(t *testing.T, runner *rex.FakeRunner, limit time.Duration, args ...string) (int, string, string) {
	t.Helper()
	return runWith(t, runner, &workspace.FakeFiles{}, limit, append([]string{"agent", "run"}, args...)...)
}

func runWith(t *testing.T, runner *rex.FakeRunner, files *workspace.FakeFiles, limit time.Duration, args ...string) (int, string, string) {
	t.Helper()
	rw := newRecWorld(t, "", "demo")
	rw.seedFrom("demo", files)
	return runWithRec(t, rw, runner, files, limit, args...)
}

func runWithRec(t *testing.T, rw *recWorld, runner *rex.FakeRunner, files *workspace.FakeFiles, limit time.Duration, args ...string) (int, string, string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var stdout, stderr bytes.Buffer
	client := rex.NewClient(runner)
	svc := services{workspace: workspace.NewService(client, files, workspace.FixedSuffix("t0"), limit, rw.client), rex: client, record: rw.client}
	code := runWithEnvironment(ctx, args, &stdout, &stderr, svc, rw.env)
	return code, stdout.String(), stderr.String()
}

func paneRun(runner *rex.FakeRunner) []string {
	for _, call := range callsOf(runner, "run") {
		if !slices.Contains(call, "--wait") {
			return call
		}
	}
	return nil
}

func (w *world) operations() []string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return slices.Clone(w.ops)
}
