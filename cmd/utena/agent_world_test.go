package main

import (
	"bytes"
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/eleonorayaya/utena/internal/rex"
	"github.com/eleonorayaya/utena/internal/workspace"
)

const (
	paneID           = "block:pane1"
	wantClaudeScript = `cd "$HOME/utena/workspaces/$1" && exec claude --settings '{"tui":"default"}' ${2:+-- "$2"}`
	wantCrushScript  = `cd "$HOME/utena/workspaces/$1" && mkdir -p .crush && { [ -e .crush/init ] || : > .crush/init; } && exec crush`

	claudeNoScreen  = " Quick safety check: Is this a project you created or one you trust?\n ❯ No, exit\n   Yes, I trust this folder\n Enter to confirm · Esc to cancel\n"
	claudeYesScreen = " Quick safety check: Is this a project you created or one you trust?\n   No, exit\n ❯ Yes, I trust this folder\n Enter to confirm · Esc to cancel\n"
	claudeIdle      = "  Claude Code\n\n ❯ reply with just the word ok\n"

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
	mu       sync.Mutex
	proc     *rex.FakeProcess
	sessions string
	blocks   string
	status   string
	screen   string
	log      []string
	failOn   map[string]error
	onKey    func(w *world, key string)
}

func newWorld() *world {
	return &world{
		proc:     rex.NewFakeProcess(1),
		sessions: `{"sessions":[{"session_id":"s0","label":"boot"},{"session_id":"s1","label":"demo"}]}`,
		blocks:   `{"blocks":[{"block_id":"block:shell","label":"shell","flavor":"com.superlogical.terminal.shell"}]}`,
		status:   statusReply(recordJSON("", "idle", "", "")),
		screen:   crushReady,
		failOn:   map[string]error{},
	}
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
	case "block":
		if sub == "ls" {
			return []byte(w.blocks), nil
		}
		return []byte(w.status), nil
	case "run":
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

func (w *world) claudeDialog(highlightNo bool) {
	w.status = statusReply(recordJSON("", "blocked", "permission", "trust this folder"))
	w.screen = claudeYesScreen
	if highlightNo {
		w.screen = claudeNoScreen
	}
	w.onKey = func(w *world, key string) {
		switch key {
		case "down":
			w.screen = claudeYesScreen
		case "enter":
			w.screen = claudeIdle
			w.proc.Push(statusEvent(paneID, "", "idle", "", ""))
		}
	}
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
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var stdout, stderr bytes.Buffer
	code := run(ctx, append([]string{"agent", "run"}, args...), &stdout, &stderr, workspace.NewService(rex.NewClient(runner), &workspace.FakeFiles{}, workspace.FixedSuffix("t0"), limit))
	return code, stdout.String(), stderr.String()
}
