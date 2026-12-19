package main

import (
	"bytes"
	"context"
	"io"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/rex"
	"github.com/eleonorayaya/utena/internal/testsupport"
	"github.com/eleonorayaya/utena/internal/workspace"
)

const (
	watchBlocks = `{"blocks":[{"block_id":"block:a1","label":"a1"},{"block_id":"block:lead","label":"lead"}]}`
	a1Pane      = "block:a1"
	leadPane    = "block:lead"
	watchStuck  = 200 * time.Millisecond
)

// watchRunner is a fake Rex whose first event stream plays the scripted events once the watcher
// has connected and discarded the backlog, then ends; later streams (a send's) are empty and live.
type watchRunner struct {
	*rex.FakeRunner
	mu     sync.Mutex
	starts int
	first  *scriptedProc
}

type scriptedProc struct {
	*rex.FakeProcess
	events [][]byte
}

func (p *scriptedProc) Discard() {
	p.FakeProcess.Discard()
	p.Push(p.events...)
	p.End(io.EOF)
}

func (r *watchRunner) Start(ctx context.Context, args []string) (rex.Process, error) {
	_, _ = r.FakeRunner.Start(ctx, args)
	r.mu.Lock()
	defer r.mu.Unlock()
	r.starts++
	if r.starts == 1 {
		return r.first, nil
	}
	p := rex.NewFakeProcess(1)
	p.Push(connected())
	return p, nil
}

type watchCase struct {
	w      *world
	files  *workspace.FakeFiles
	runner *watchRunner
	stderr string
}

func claudeScreen(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile("../../internal/workspace/testdata/claude_screen_short.txt")
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// watchRun runs agent watch demo over the events, with a1 reporting to parent (empty: no parent file)
// and from as the from of its turn, and returns what happened.
func watchRun(t *testing.T, parent, from string, setup func(*world), events ...[]byte) *watchCase {
	t.Helper()
	return watchRunWith(t, parent, from, setup, nil, events...)
}

// watchRunWith is watchRun with a hook that changes the fake runner before it runs.
func watchRunWith(t *testing.T, parent, from string, setup func(*world), hook func(*watchRunner, *world), events ...[]byte) *watchCase {
	t.Helper()
	w := newWorld()
	w.blocks = watchBlocks
	w.screen = claudeScreen(t)
	w.statuses[leadPane] = statusReply(recordJSON("", "idle", "", ""))
	if setup != nil {
		setup(w)
	}
	proc := rex.NewFakeProcess(1)
	proc.Push(connected())
	runner := &watchRunner{FakeRunner: &rex.FakeRunner{OnRun: w.onRun, Proc: w.proc}, first: &scriptedProc{FakeProcess: proc, events: events}}
	if hook != nil {
		hook(runner, w)
	}
	files := &workspace.FakeFiles{Dir: "/stage/t", Contents: map[string]string{}}
	if parent != "" {
		files.Entries = append(files.Entries, "parent")
		files.Contents["/stage/t/a1/parent"] = parent + "\n"
	}
	if from != "" {
		files.Entries = append(files.Entries, "from.taken")
		files.Contents["/stage/t/a1/from.taken"] = from + "\n"
	}
	rw := newUtenaWorld(t, "", "demo")
	rw.addAgent("demo", "a1", "claude", "id1")
	rw.addAgent("demo", "lead", "claude", "id2")
	ctx, cancel := context.WithTimeout(context.Background(), testsupport.PatientTimeout)
	defer cancel()
	var stdout, stderr bytes.Buffer
	client := rex.NewClient(runner)
	svc := workspace.NewService(client, files, workspace.FixedSuffix("t0"), longLimit, rw.client, testLocal())
	svc.StuckAfter = watchStuck
	runWithEnvironment(ctx, []string{"agent", "watch", "demo"}, &stdout, &stderr, services{workspace: svc, rex: client, utena: rw.client}, rw.env)
	return &watchCase{w: w, files: files, runner: runner, stderr: dropLines(stderr.String())}
}

// dropLines is the lines of the watcher about a dropped report; the command itself ends with a
// line about the scripted stream ending.
func dropLines(stderr string) string {
	var out []string
	for _, line := range strings.Split(stderr, "\n") {
		if strings.HasPrefix(line, "utena: agent watch:") {
			out = append(out, line)
		}
	}
	return strings.Join(out, "\n")
}

func (c *watchCase) scripts(kind string) int {
	n := 0
	for _, call := range c.runner.Calls() {
		if cmd, _ := commandOf(call); cmd == "run" && scriptKind(call) == kind {
			n++
		}
	}
	return n
}

func working(block string) []byte { return statusEvent(block, "", "working", "", "") }
func ended(block, state string) []byte {
	return statusEvent(block, "", state, "", "")
}

const wantReport = "send:[report from demo.a1]\nPong! What would you like to work on?"

func TestAgentWatch_DeliversOneReportPerUnwaitedTurnEnd(t *testing.T) {
	t.Parallel()

	c := watchRun(t, "demo.lead", "", nil, working(a1Pane), ended(a1Pane, "done"))

	equal(t, []string{wantReport, "key:enter"}, c.w.sent())
	equal(t, 1, c.scripts("count"))
	equal(t, 1, c.scripts("claim"))
	equal(t, 1, c.scripts("from"))
	equal(t, []string{"send"}, turnCalls(c.runner.FakeRunner), "a report writes no parent and takes no lease")
}

func TestAgentWatch_IdleEndsAndTwoTurnsMakeTwoReports(t *testing.T) {
	t.Parallel()

	c := watchRun(t, "demo.lead", "", nil, working(a1Pane), ended(a1Pane, "idle"), working(a1Pane), ended(a1Pane, "done"))

	equal(t, 2, c.scripts("count"))
	equal(t, 2, c.scripts("claim"))
	equal(t, []string{wantReport, "key:enter", wantReport, "key:enter"}, c.w.sent())
}

func TestAgentWatch_ABlockedDialogInsideATurnIsNotANewTurn(t *testing.T) {
	t.Parallel()

	c := watchRun(t, "demo.lead", "", nil, working(a1Pane), ended(a1Pane, "blocked"), working(a1Pane), ended(a1Pane, "done"))

	equal(t, 1, c.scripts("count"))
	equal(t, 1, c.scripts("claim"))
}

func TestAgentWatch_NothingForAnEndWithoutATurn(t *testing.T) {
	t.Parallel()

	c := watchRun(t, "demo.lead", "", nil, ended(a1Pane, "idle"), ended(leadPane, "done"))

	equal(t, 0, c.scripts("claim"))
	equal(t, []string(nil), c.w.sent())
}

func TestAgentWatch_NothingWhenACallWaited(t *testing.T) {
	t.Parallel()

	c := watchRun(t, "demo.lead", "", func(w *world) {
		w.scriptErr["claim"] = &rex.ExitError{Status: 10}
	}, working(a1Pane), ended(a1Pane, "done"))

	equal(t, 1, c.scripts("claim"))
	equal(t, []string(nil), c.w.sent())
	equal(t, "", c.stderr)
}

func TestAgentWatch_TwoReportsToOneParentAreTypedOneAfterTheOther(t *testing.T) {
	t.Parallel()

	c := watchRunWith(t, "demo.lead", "", func(w *world) {}, func(r *watchRunner, w *world) {
		first := true
		r.OnRun = func(args []string) ([]byte, error) {
			if cmd, _ := commandOf(args); cmd == "send-key" && first {
				first = false
				// Give a second, unserialized delivery the time to type its text in between.
				<-time.After(150 * time.Millisecond)
			}
			return w.onRun(args)
		}
	}, working(a1Pane), ended(a1Pane, "done"), working(a1Pane), ended(a1Pane, "done"))

	equal(t, []string{wantReport, "key:enter", wantReport, "key:enter"}, c.w.sent())
}

func TestAgentWatch_AnUnconfiguredClientFailsAtStartWithAMessage(t *testing.T) {
	t.Parallel()

	w := agentWorld("idle", "", "")
	runner := w.runner()
	ctx, cancel := context.WithTimeout(context.Background(), testsupport.PatientTimeout)
	defer cancel()
	var stdout, stderr bytes.Buffer
	client := rex.NewClient(runner)
	svc := services{workspace: workspace.NewService(client, &workspace.FakeFiles{}, workspace.FixedSuffix("t0"), longLimit, unset(), testLocal()), rex: client}
	code := runWithEnvironment(ctx, []string{"agent", "watch", "demo"}, &stdout, &stderr, svc, testEnv())

	// The not-configured refusal of requireServer, not the server error a call would give.
	if code != 2 || !strings.Contains(stderr.String(), api.ErrNoServer.Error()) {
		t.Errorf("exit %d, stderr %q", code, stderr.String())
	}
	equal(t, 0, len(runner.Calls()))
}

func TestAgentWatch_AnUnreachableServerFailsAtStart(t *testing.T) {
	t.Parallel()

	// The env reaches a live server, so the workspace lookup succeeds; the service's own client does not.
	rw := newUtenaWorld(t, "", "demo")
	dead := newUtenaWorld(t, "", "demo")
	dead.utena.Close()
	w := agentWorld("idle", "", "")
	runner := w.runner()
	ctx, cancel := context.WithTimeout(context.Background(), testsupport.PatientTimeout)
	defer cancel()
	var stdout, stderr bytes.Buffer
	client := rex.NewClient(runner)
	svc := services{workspace: workspace.NewService(client, &workspace.FakeFiles{}, workspace.FixedSuffix("t0"), longLimit, dead.client, testLocal()), rex: client, utena: rw.client}
	code := runWithEnvironment(ctx, []string{"agent", "watch", "demo"}, &stdout, &stderr, svc, rw.env)

	if code != 4 || !strings.HasPrefix(stderr.String(), "utena: server:") {
		t.Errorf("exit %d, stderr %q", code, stderr.String())
	}
	equal(t, 0, len(callsOf(runner, "events")))
}

func TestAgentWatch_ABlockLabelledLaterIsReported(t *testing.T) {
	t.Parallel()

	c := watchRunWith(t, "demo.lead", "", nil, func(r *watchRunner, w *world) {
		listed := false
		r.OnRun = func(args []string) ([]byte, error) {
			r.mu.Lock()
			live := r.starts > 0
			r.mu.Unlock()
			// Only the watcher's lookup, after its stream is live, gets the empty label.
			if cmd, sub := commandOf(args); cmd == "block" && sub == "ls" && live && !listed {
				listed = true
				return []byte(`{"blocks":[{"block_id":"block:a1","label":""}]}`), nil
			}
			return w.onRun(args)
		}
	}, working(a1Pane), ended(a1Pane, "done"))

	equal(t, 1, c.scripts("claim"))
	equal(t, []string{wantReport, "key:enter"}, c.w.sent())
}

func TestAgentWatch_APaneLabelThatIsNotAnAgentNameIsIgnored(t *testing.T) {
	t.Parallel()

	c := watchRun(t, "demo.lead", "", func(w *world) {
		w.blocks = `{"blocks":[{"block_id":"block:x","label":"../x"}]}`
	}, working("block:x"), ended("block:x", "done"))

	equal(t, 0, c.scripts("count"))
	equal(t, 0, c.scripts("claim"))
}

func TestAgentWatch_ABusyParentGetsTheReportAtOnce(t *testing.T) {
	t.Parallel()

	c := watchRun(t, "demo.lead", "", func(w *world) {
		w.statuses[leadPane] = statusReply(recordJSON("", "working", "", ""))
	}, working(a1Pane), ended(a1Pane, "done"))

	equal(t, []string{wantReport, "key:enter"}, c.w.sent())
}

func TestAgentWatch_ABlockedParentIsRetriedThenTheReportIsDropped(t *testing.T) {
	t.Parallel()

	c := watchRun(t, "demo.lead", "", func(w *world) {
		w.statuses[leadPane] = statusReply(recordJSON("", "blocked", "permission", "x"))
	}, working(a1Pane), ended(a1Pane, "done"))

	equal(t, []string(nil), c.w.sent())
	if !strings.Contains(c.stderr, "demo.lead stayed blocked on a dialog") {
		t.Errorf("stderr %q", c.stderr)
	}
}

func TestAgentWatch_ABlockedParentThatClearsGetsTheReport(t *testing.T) {
	t.Parallel()

	c := watchRun(t, "demo.lead", "", func(w *world) {
		w.statusSeq[leadPane] = []statusStep{
			{reply: statusReply(recordJSON("", "blocked", "permission", "x"))},
			{reply: statusReply(recordJSON("", "idle", "", ""))},
		}
	}, working(a1Pane), ended(a1Pane, "done"))

	equal(t, []string{wantReport, "key:enter"}, c.w.sent())
	equal(t, "", c.stderr)
}

func TestAgentWatch_AGoneParentDropsTheReportWithALine(t *testing.T) {
	t.Parallel()

	c := watchRun(t, "demo.lead", "", func(w *world) {
		w.blocks = `{"blocks":[{"block_id":"block:a1","label":"a1"}]}`
	}, working(a1Pane), ended(a1Pane, "done"))

	equal(t, []string(nil), c.w.sent())
	if !strings.Contains(c.stderr, "report dropped: demo.lead is gone") {
		t.Errorf("stderr %q", c.stderr)
	}
}

func TestAgentWatch_AParentWithoutStatusDropsTheReport(t *testing.T) {
	t.Parallel()

	c := watchRun(t, "demo.lead", "", func(w *world) {
		w.statuses[leadPane] = statusReply()
	}, working(a1Pane), ended(a1Pane, "done"))

	equal(t, []string(nil), c.w.sent())
	if !strings.Contains(c.stderr, "demo.lead reports no status") {
		t.Errorf("stderr %q", c.stderr)
	}
}

func TestAgentWatch_APersonParentOrNoParentIsSkipped(t *testing.T) {
	t.Parallel()

	for _, parent := range []string{"person:ann", ""} {
		c := watchRun(t, parent, "", nil, working(a1Pane), ended(a1Pane, "done"))

		equal(t, 1, c.scripts("claim"))
		equal(t, []string(nil), c.w.sent())
		equal(t, "", c.stderr)
	}
}

func TestAgentWatch_ATurnBegunByTheParentsReportIsNotReportedBack(t *testing.T) {
	t.Parallel()

	c := watchRun(t, "demo.lead", "demo.lead", nil, working(a1Pane), ended(a1Pane, "done"))

	equal(t, []string(nil), c.w.sent())
	equal(t, "", c.stderr)
}

func TestAgentWatch_ABlankFinalMessageIsNotDelivered(t *testing.T) {
	t.Parallel()

	c := watchRun(t, "demo.lead", "", func(w *world) { w.screen = "" }, working(a1Pane), ended(a1Pane, "done"))

	equal(t, 1, c.scripts("claim"))
	equal(t, []string(nil), c.w.sent())
}

func TestAgentWatch_TheWatchPaneItselfIsNotAnAgent(t *testing.T) {
	t.Parallel()

	c := watchRun(t, "demo.lead", "", func(w *world) {
		w.blocks = `{"blocks":[{"block_id":"block:w","label":"turn-watch"}]}`
	}, working("block:w"), ended("block:w", "done"))

	equal(t, 0, c.scripts("count"))
	equal(t, 0, c.scripts("claim"))
}
