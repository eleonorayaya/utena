package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/eleonorayaya/utena/internal/rex"
	"github.com/eleonorayaya/utena/internal/workspace"
)

const (
	claudeID       = "7d3f0c1e-5b2a-4c8d-9e1f-0a1b2c3d4e5f"
	lifecycleStage = "/stage/ws-cp"
	ocRec          = "kind=opencode\nid=\n"
)

func claudeRec(id string) string { return "kind=claude\nid=" + id + "\n" }

func recordOf(kind string) string {
	if kind == "claude" {
		return claudeRec(claudeID)
	}
	return ocRec
}

// otherRecordOf is recordOf for a second agent: the server keeps one claude session id per agent.
func otherRecordOf(kind string) string {
	if kind == "claude" {
		return claudeRec("1a2b3c4d-0000-4000-8000-000000000009")
	}
	return ocRec
}

// recordFiles serves records the way the staged copy of .utena/agents would.
func recordFiles(records map[string]string) *workspace.FakeFiles {
	files := &workspace.FakeFiles{Contents: map[string]string{}}
	for name, text := range records {
		files.Entries = append(files.Entries, name)
		files.Contents[lifecycleStage+"/agents/"+name] = text
	}
	return files
}

func blocksOf(pairs ...string) string {
	var parts []string
	for i := 0; i < len(pairs); i += 2 {
		parts = append(parts, `{"block_id":"`+pairs[i+1]+`","label":"`+pairs[i]+`","flavor":"x"}`)
	}
	return `{"blocks":[` + strings.Join(parts, ",") + `]}`
}

func runLifecycle(t *testing.T, w *world, files *workspace.FakeFiles, args ...string) (int, string, string, *rex.FakeRunner) {
	t.Helper()
	runner := w.runner()
	code, stdout, stderr := runWith(t, runner, files, longLimit, args...)
	return code, stdout, stderr, runner
}

func runLifecycleRemote(t *testing.T, w *world, files *workspace.FakeFiles, args ...string) (int, string, string, *rex.FakeRunner) {
	t.Helper()
	runner := w.runner()
	code, stdout, stderr := runWithRemote(t, runner, files, longLimit, args...)
	return code, stdout, stderr, runner
}

func TestLifecycle_BadInputsExitTwoWithoutCallingRex(t *testing.T) {
	t.Parallel()

	refused := [][]string{{"-s", "x"}, {"--json"}, {"-b", "x"}, {"-C", "x"}, {"--timeout", "1s"}, {"-v"}, {"--color"}, {"--autostart"}}
	var tests [][]string
	tests = append(tests, []string{"agent", "ls", "Bad"}, []string{"agent", "ls"}, []string{"agent", "ls", "demo", "extra"})
	tests = append(tests,
		[]string{"agent", "stop", "Bad.a1"}, []string{"agent", "stop", "demo.Bad"}, []string{"agent", "stop"},
		[]string{"agent", "stop", "demo.a", "b"}, []string{"agent", "stop", "a1"},
		[]string{"agent", "rm", "Bad.a1"}, []string{"agent", "rm", "demo.Bad"}, []string{"agent", "rm"},
		[]string{"agent", "rm", "demo." + strings.Repeat("a", 64)}, []string{"agent", "rm", "a1"},
		[]string{"workspace", "stop", "Bad"}, []string{"workspace", "stop"}, []string{"workspace", "stop", "a", "b"},
		[]string{"workspace", "stop", "demo.demo"},
	)
	for _, flag := range refused {
		if flag[0] != "--json" {
			tests = append(tests, append([]string{"agent", "ls", "demo"}, flag...))
		}
		tests = append(tests,
			append([]string{"agent", "stop", "demo.a1"}, flag...),
			append([]string{"agent", "rm", "demo.a1"}, flag...),
			append([]string{"workspace", "stop", "demo"}, flag...),
		)
	}
	for _, args := range tests {
		for _, kind := range agentKinds {
			files := recordFiles(map[string]string{"a1": recordOf(kind)})
			code, stdout, stderr, runner := runLifecycle(t, newWorld(), files, args...)
			if code != 2 || stdout != "" || stderr == "" || len(runner.Calls()) != 0 || len(files.Calls()) != 0 {
				t.Errorf("args %q kind %s: exit %d, stdout %q, stderr %q, calls %q, files %q", args, kind, code, stdout, stderr, runner.Calls(), files.Calls())
			}
		}
	}
}

func TestAgentLs_ListsRecordsSortedWithStates(t *testing.T) {
	t.Parallel()

	w := newWorld()
	w.blocks = blocksOf("shell", "block:sh", "c1", "block:c1", "k1", "block:k1", "u1", "block:u1", "x1", "block:x1", "e1", "block:e1")
	w.statuses["block:c1"] = statusReply(recordJSON("child", "error", "", ""), recordJSON("", "working", "", ""))
	w.statuses["block:k1"] = statusReply(recordJSON("", "idle", "", ""))
	w.statuses["block:u1"] = statusReply(recordJSON("child", "error", "", ""))
	w.statuses["block:e1"] = statusReply(recordJSON("", "blocked", "permission", "x"))
	w.statuses["block:x1"] = statusReply(recordJSON("", "error", "", ""))
	files := recordFiles(map[string]string{"k2": ocRec, "u1": claudeRec(claudeID), "c1": claudeRec("1a2b3c4d-0000-4000-8000-000000000001"), "k1": ocRec, "c2": claudeRec("1a2b3c4d-0000-4000-8000-000000000002"), "e1": ocRec})
	code, stdout, stderr, runner := runLifecycleRemote(t, w, files, "agent", "ls", "demo")
	equal(t, 0, code, stderr)
	equal(t, "utena: agent ls: u1 reports no status (a parked agent has none and wakes by itself); if Rex restarted, run: utena agent stop demo.u1 && utena agent resume demo.u1 (this loses a parked agent's wake prompt)\n", stderr, "only the Claude agent with no root record is named, not the OpenCode agent that is also unknown")
	equal(t, "NAME  KIND      STATE    TASKS\nc1    claude    working  -\nc2    claude    stopped  -\ne1    opencode  blocked  -\nk1    opencode  idle     -\nk2    opencode  stopped  -\nu1    claude    unknown  -\n", stdout)
	for _, call := range runner.Calls() {
		if i := slices.Index(call, "-S"); i != 1 || call[2] != "unix:///x/r.sock" {
			t.Errorf("call %q lacks -S", call)
		}
	}
	for _, call := range callsOf(runner, "block") {
		if slices.Contains(call, "x1") || slices.Contains(call, "block:x1") || slices.Contains(call, "block:sh") {
			t.Errorf("a pane with no record was asked for its status: %q", call)
		}
	}
	equal(t, 0, len(callsOf(runner, "cp")), "the agents come from the utena server, not from host files")
	equal(t, 0, len(callsOf(runner, "run")), "agent ls opens no window, u1 with a pane and no root record included")
	equal(t, 0, len(files.Calls()))
}

func TestAgentLs_NoAgentsPrintsNothing(t *testing.T) {
	t.Parallel()

	code, stdout, stderr, _ := runLifecycle(t, newWorld(), &workspace.FakeFiles{}, "agent", "ls", "demo")
	equal(t, 0, code, stderr)
	equal(t, "", stdout)
}

func TestLifecycle_RecordsAndSessionFailuresAreTheSameForEveryCommand(t *testing.T) {
	t.Parallel()

	commands := [][]string{{"agent", "ls", "demo"}, {"agent", "stop", "demo.a1"}, {"agent", "rm", "demo.a1"}}
	for _, args := range commands {
		for _, kind := range agentKinds {
			files := func() *workspace.FakeFiles { return recordFiles(map[string]string{"a1": recordOf(kind)}) }

			w := newWorld()
			w.sessions = `{"sessions":[{"session_id":"s0","label":"boot"}]}`
			code, _, stderr, runner := runLifecycle(t, w, files(), args...)
			equal(t, 3, code, args)
			equal(t, "utena: list: workspace demo is not running\n", stderr)
			equal(t, 1, len(runner.Calls()))

			w = newWorld()
			rw := newUtenaWorld(t, "")
			runner = w.runner()
			code, stdout, stderr := runWithUtena(t, rw, runner, files(), longLimit, args...)
			equal(t, 3, code, args)
			equal(t, "", stdout)
			equal(t, "utena: server: workspace demo is not on the utena server\n", stderr)
			equal(t, 1, len(runner.Calls()), "only the session list ran")

			w = newWorld()
			rw = newUtenaWorld(t, "", "demo")
			rw.addAgent("demo", "a1", kind, map[string]string{"claude": claudeID}[kind])
			rw.utena.Close()
			runner = w.runner()
			code, stdout, stderr = runWithUtena(t, rw, runner, files(), longLimit, args...)
			equal(t, 4, code, args)
			equal(t, "", stdout)
			if !strings.HasPrefix(stderr, "utena: server: ") {
				t.Errorf("stderr %q", stderr)
			}
			equal(t, 0, len(callsOf(runner, "block")))
		}
	}
}

func TestAgentStop_ClosesThePaneByBlockIDAndKeepsTheRow(t *testing.T) {
	t.Parallel()

	for _, kind := range agentKinds {
		w := newWorld()
		w.blocks = blocksOf("shell", "block:sh", "a1", "block:a1", "a10", "block:a10")
		files := recordFiles(map[string]string{"a1": recordOf(kind), "a10": otherRecordOf(kind)})
		rw := newUtenaWorld(t, "", "demo")
		rw.seedFrom("demo", files)
		before := rw.agentRows()
		runner := w.runner()
		code, stdout, stderr := runWithUtena(t, rw, runner, files, longLimit, "agent", "stop", "demo.a1")
		equal(t, 0, code, stderr)
		equal(t, "a1\n", stdout)
		closeCall := []string{"--autostart=false", "block", "close", "-s", "s1", "block:a1"}
		if kind == "opencode" {
			equal(t, []string{"process", "close:block:a1", "script:kill"}, w.operations(), "the pid is read, the pane closed, then OpenCode ended")
			equal(t, [][]string{{"--autostart=false", "block", "call", "-s", "s1", "-b", "block:a1", "process"}, closeCall}, callsOf(runner, "block")[1:], kind)
			kill := callsOf(runner, "run")[0]
			equal(t, []string{"sh", "4242"}, kill[len(kill)-2:], "the pid reaches the script as an argument")
		} else {
			equal(t, []string{"close:block:a1"}, w.operations(), kind)
			equal(t, [][]string{closeCall}, callsOf(runner, "block")[1:], kind)
		}
		equal(t, before, rw.agentRows(), "stop keeps the row")
		equal(t, 2, len(before))
	}
}

func TestAgentStop_FailuresExitWithTheirCodes(t *testing.T) {
	t.Parallel()

	for _, kind := range agentKinds {
		records := func() *workspace.FakeFiles { return recordFiles(map[string]string{"a1": recordOf(kind)}) }

		w := newWorld()
		code, _, stderr, runner := runLifecycle(t, w, records(), "agent", "stop", "demo.zz")
		equal(t, 3, code)
		equal(t, "utena: records: zz is not an agent of demo\n", stderr)
		equal(t, 0, len(callsOf(runner, "block")))

		w = newWorld()
		code, _, stderr, _ = runLifecycle(t, w, records(), "agent", "stop", "demo.a1")
		equal(t, 3, code)
		equal(t, "utena: panes: a1 is not running\n", stderr)
		equal(t, []string(nil), w.operations())

		w = newWorld()
		w.blocks = blocksOf("a1", "block:a1")
		w.failOn["close"] = &rex.ExitError{Status: 3, Stderr: "boom\n"}
		code, stdout, stderr, _ := runLifecycle(t, w, records(), "agent", "stop", "demo.a1")
		equal(t, 4, code)
		equal(t, "", stdout)
		if !strings.HasPrefix(stderr, "utena: close: ") {
			t.Errorf("stderr %q", stderr)
		}
		if slices.Contains(w.operations(), "script:delete") {
			t.Error("the row was deleted")
		}

		w = newWorld()
		w.blocks = blocksOf("a1", "block:a1")
		w.failOn["close"] = nil
		files := records()
		runLifecycle(t, w, files, "agent", "stop", "demo.a1")
		w.blocks = blocksOf()
		code, _, stderr, _ = runLifecycle(t, w, records(), "agent", "stop", "demo.a1")
		equal(t, 3, code, "a second stop")
		equal(t, "utena: panes: a1 is not running\n", stderr)
	}
}

func TestAgentRm_ClosesThenDeletesTheOpenCodeDataThenTheRow(t *testing.T) {
	t.Parallel()

	for _, kind := range agentKinds {
		w := newWorld()
		w.blocks = blocksOf("a1", "block:a1")
		files := recordFiles(map[string]string{"a1": recordOf(kind), "a2": otherRecordOf(kind)})
		rw := newUtenaWorld(t, "", "demo")
		rw.seedFrom("demo", files)
		runner := w.runner()
		var rowsAtDelete []string
		inner := runner.OnRun
		runner.OnRun = func(args []string) ([]byte, error) {
			if cmd, _ := commandOf(args); cmd == "run" && scriptKind(args) == "delete" {
				rowsAtDelete = rw.agentRows()
			}
			return inner(args)
		}
		code, stdout, stderr := runWithUtena(t, rw, runner, files, longLimit, "agent", "rm", "demo.a1")
		equal(t, 0, code, stderr)
		equal(t, "a1\n", stdout)
		equal(t, closeOps(kind, false, "script:delete"), w.operations(), kind)
		equal(t, 2, len(rowsAtDelete), "the row goes after the directory")
		equal(t, 1, len(rw.agentRows()))
		var del []string
		for _, call := range callsOf(runner, "run") {
			if scriptKind(call) == "delete" {
				del = call
			}
		}
		equal(t, []string{"sh", "demo", "a1"}, del[len(del)-3:])
		script := del[slices.Index(del, "-c")+1]
		for _, want := range []string{".utena/opencode/$2", "rm -rf"} {
			if !strings.Contains(script, want) {
				t.Errorf("delete script %q lacks %q", script, want)
			}
		}
		if strings.Contains(script, ".utena/agents") {
			t.Errorf("delete script %q still touches the file records", script)
		}
	}
}

func TestAgentRm_StoppedAgentIsOnlyDeleted(t *testing.T) {
	t.Parallel()

	for _, kind := range agentKinds {
		w := newWorld()
		files := recordFiles(map[string]string{"a1": recordOf(kind)})
		rw := newUtenaWorld(t, "", "demo")
		rw.seedFrom("demo", files)
		code, stdout, stderr := runWithUtena(t, rw, w.runner(), files, longLimit, "agent", "rm", "demo.a1")
		equal(t, 0, code, stderr)
		equal(t, "a1\n", stdout)
		equal(t, []string{"script:delete"}, w.operations(), kind)
		equal(t, []string(nil), rw.agentRows())
	}
}

func TestAgentRm_Failures(t *testing.T) {
	t.Parallel()

	for _, kind := range agentKinds {
		seeded := func() (*utenaWorld, *workspace.FakeFiles) {
			files := recordFiles(map[string]string{"a1": recordOf(kind)})
			rw := newUtenaWorld(t, "", "demo")
			rw.seedFrom("demo", files)
			return rw, files
		}

		w := newWorld()
		rw, files := seeded()
		runner := w.runner()
		code, _, stderr := runWithUtena(t, rw, runner, files, longLimit, "agent", "rm", "demo.zz")
		equal(t, 3, code)
		equal(t, "utena: records: zz is not an agent of demo\n", stderr)
		equal(t, 0, len(callsOf(runner, "block")))

		w = newWorld()
		w.blocks = blocksOf("a1", "block:a1")
		w.failOn["close"] = &rex.ExitError{Status: 5, Stderr: "boom\n"}
		rw, files = seeded()
		code, _, stderr = runWithUtena(t, rw, w.runner(), files, longLimit, "agent", "rm", "demo.a1")
		equal(t, 4, code)
		if !strings.HasPrefix(stderr, "utena: close: ") {
			t.Errorf("stderr %q", stderr)
		}
		equal(t, closeOps(kind, true), w.operations(), "no delete after a failed close")
		equal(t, 1, len(rw.agentRows()))

		w = newWorld()
		w.blocks = blocksOf("a1", "block:a1")
		w.scriptErr["delete"] = &rex.ExitError{Status: 1, Stderr: "boom\n"}
		rw, files = seeded()
		code, stdout, stderr := runWithUtena(t, rw, w.runner(), files, longLimit, "agent", "rm", "demo.a1")
		equal(t, 4, code)
		equal(t, "", stdout)
		if !strings.HasPrefix(stderr, "utena: delete: ") {
			t.Errorf("stderr %q", stderr)
		}
		equal(t, closeOps(kind, false, "script:delete"), w.operations())
		equal(t, 1, len(rw.agentRows()), "a failed directory delete keeps the row")

		w = newWorld()
		w.blocks = blocksOf("a1", "block:a1")
		rw, files = seeded()
		runner = w.runner()
		inner := runner.OnRun
		runner.OnRun = func(args []string) ([]byte, error) {
			out, err := inner(args)
			if cmd, _ := commandOf(args); cmd == "run" && scriptKind(args) == "delete" {
				rw.utena.Close()
			}
			return out, err
		}
		code, stdout, stderr = runWithUtena(t, rw, runner, files, longLimit, "agent", "rm", "demo.a1")
		equal(t, 4, code)
		equal(t, "", stdout)
		if !strings.HasPrefix(stderr, "utena: server: ") {
			t.Errorf("stderr %q", stderr)
		}
		equal(t, closeOps(kind, false, "script:delete"), w.operations())
	}
}

// closeOps are the operations of closing the pane of agent a1: OpenCode's pid is read first and the
// process ended after the close (unless the close failed).
func closeOps(kind string, closeFailed bool, then ...string) []string {
	if kind != "opencode" {
		return append([]string{"close:block:a1"}, then...)
	}
	ops := []string{"process", "close:block:a1"}
	if !closeFailed {
		ops = append(ops, "script:kill")
	}
	return append(ops, then...)
}

func TestWorkspaceStop_KillsTheOneSessionByID(t *testing.T) {
	t.Parallel()

	for _, kind := range agentKinds {
		w := newWorld()
		files := recordFiles(map[string]string{"a1": recordOf(kind)})
		code, stdout, stderr, runner := runLifecycleRemote(t, w, files, "workspace", "stop", "demo")
		equal(t, 0, code, stderr)
		equal(t, "demo\n", stdout)
		equal(t, [][]string{
			{"--autostart=false", "-S", "unix:///x/r.sock", "ls", "--json"},
			{"--autostart=false", "-S", "unix:///x/r.sock", "kill", "s1"},
		}, runner.Calls(), "no record or pane is read")
		equal(t, 0, len(files.Calls()))
	}
}

func TestWorkspaceStop_Failures(t *testing.T) {
	t.Parallel()

	w := newWorld()
	w.sessions = `{"sessions":[{"session_id":"s0","label":"boot"}]}`
	code, stdout, stderr, runner := runLifecycle(t, w, &workspace.FakeFiles{}, "workspace", "stop", "demo")
	equal(t, 3, code)
	equal(t, "", stdout)
	equal(t, "utena: list: workspace demo is not running\n", stderr)
	equal(t, 0, len(callsOf(runner, "kill")))

	w = newWorld()
	w.sessions = `{"sessions":[{"session_id":"s2","label":"demo"},{"session_id":"s1","label":"demo"}]}`
	code, _, stderr, runner = runLifecycle(t, w, &workspace.FakeFiles{}, "workspace", "stop", "demo")
	equal(t, 0, code, stderr)
	kills := callsOf(runner, "kill")
	equal(t, 1, len(kills))
	equal(t, "s1", kills[0][len(kills[0])-1])

	w = newWorld()
	w.failOn["kill"] = &rex.ExitError{Status: 3, Stderr: "boom\n"}
	code, stdout, stderr, _ = runLifecycle(t, w, &workspace.FakeFiles{}, "workspace", "stop", "demo")
	equal(t, 4, code)
	equal(t, "", stdout)
	equal(t, "utena: kill: boom; session s1 was left\n", stderr)
}

func TestAgentRun_WritesTheRowBeforeThePane(t *testing.T) {
	t.Parallel()

	for _, kind := range agentKinds {
		w := newWorld()
		rw := newUtenaWorld(t, "", "demo")
		runner := w.runner()
		var rowsAtPane []string
		inner := runner.OnRun
		runner.OnRun = func(args []string) ([]byte, error) {
			if cmd, _ := commandOf(args); cmd == "run" && !slices.Contains(args, "--wait") {
				rowsAtPane = rw.agentRows()
			}
			return inner(args)
		}
		code, _, stderr := runWithUtena(t, rw, runner, &workspace.FakeFiles{}, longLimit, "agent", "new", "--no-wait", "--kind", kind, "demo.agent1", "reply")
		equal(t, 0, code, stderr)
		rows := rw.agentRows()
		if len(rows) != 1 {
			t.Fatalf("%s: rows %q", kind, rows)
		}
		equal(t, rows, rowsAtPane, kind)
		pane := paneRun(runner)
		if kind == "claude" {
			id := pane[len(pane)-1]
			if !uuidV4.MatchString(id) {
				t.Errorf("conversation id %q", id)
			}
			equal(t, "demo/agent1:claude:"+id+":{}", rows[0], "the id in the row is the id in the run call")
		} else {
			id := runTail(t, pane)[4]
			if !ocSessionID.MatchString(id) {
				t.Errorf("session id %q", id)
			}
			equal(t, "demo/agent1:opencode:"+id+":{}", rows[0], "the id in the row is the id in the run call")
		}
	}
}

func TestAgentRun_ARowThatAlreadyExistsExitsOneAndStartsNothing(t *testing.T) {
	t.Parallel()

	for _, kind := range agentKinds {
		w := newWorld()
		runner := w.runner()
		files := recordFiles(map[string]string{"agent1": recordOf(kind)})
		rw := newUtenaWorld(t, "", "demo")
		rw.seedFrom("demo", files)
		before := rw.agentRows()
		code, stdout, stderr := runWithUtena(t, rw, runner, files, longLimit, "agent", "new", "--no-wait", "--kind", kind, "demo.agent1")
		equal(t, 1, code, kind)
		equal(t, "", stdout)
		equal(t, "utena: server: agent agent1 already exists\n", stderr)
		equal(t, 0, len(callsOf(runner, "events")))
		if paneRun(runner) != nil {
			t.Error("a pane was started")
		}
		equal(t, before, rw.agentRows())
	}
}

func TestAgentRun_AWorkspaceWithNoRowExitsThreeAndStartsNothing(t *testing.T) {
	t.Parallel()

	for _, kind := range agentKinds {
		w := newWorld()
		runner := w.runner()
		rw := newUtenaWorld(t, "")
		code, stdout, stderr := runWithUtena(t, rw, runner, &workspace.FakeFiles{}, longLimit, "agent", "new", "--no-wait", "--kind", kind, "demo.agent1")
		equal(t, 3, code, kind)
		equal(t, "", stdout)
		equal(t, "utena: server: workspace demo is not on the utena server\n", stderr)
		equal(t, []string(nil), w.operations(), "not even the trust step ran")
		if paneRun(runner) != nil {
			t.Error("a pane was started")
		}
	}
}

func TestAgentRun_AStoppedWorkspaceThatIsNotOnTheUtenaServerExitsThreeWithTheStartError(t *testing.T) {
	t.Parallel()

	w := newWorld()
	w.sessions = `{"sessions":[{"session_id":"s0","label":"boot"}]}`
	rw := newUtenaWorld(t, "")
	code, _, stderr := runWithUtena(t, rw, w.runner(), &workspace.FakeFiles{}, longLimit, "agent", "new", "--no-wait", "demo.agent1")
	equal(t, 3, code)
	equal(t, "utena: server: workspace demo is not on the utena server; run workspace new demo to add it\n", stderr)
}

func TestAgentRun_AUtenaServerThatIsDownExitsFourAndStartsNothing(t *testing.T) {
	t.Parallel()

	for _, kind := range agentKinds {
		w := newWorld()
		runner := w.runner()
		rw := newUtenaWorld(t, "", "demo")
		rw.utena.Close()
		code, stdout, stderr := runWithUtena(t, rw, runner, &workspace.FakeFiles{}, longLimit, "agent", "new", "--no-wait", "--kind", kind, "demo.agent1")
		equal(t, 4, code, kind)
		equal(t, "", stdout)
		if !strings.HasPrefix(stderr, "utena: server: ") {
			t.Errorf("stderr %q", stderr)
		}
		if paneRun(runner) != nil || len(callsOf(runner, "events")) != 0 {
			t.Error("a pane was started")
		}
	}
}

func TestAgentRun_AWriteThatFailsAfterTheCheckStartsNothing(t *testing.T) {
	t.Parallel()

	w := newWorld()
	rw := newUtenaWorld(t, "", "demo")
	runner := w.runner()
	inner := runner.OnRun
	runner.OnRun = func(args []string) ([]byte, error) {
		out, err := inner(args)
		if cmd, _ := commandOf(args); cmd == "run" && slices.Contains(args, workspace.TrustScript) {
			rw.utena.Close()
		}
		return out, err
	}
	code, _, stderr := runWithUtena(t, rw, runner, &workspace.FakeFiles{}, longLimit, "agent", "new", "--no-wait", "demo.agent1")
	equal(t, 4, code)
	if !strings.HasPrefix(stderr, "utena: server: ") {
		t.Errorf("stderr %q", stderr)
	}
	if paneRun(runner) != nil || len(callsOf(runner, "events")) != 0 {
		t.Error("a pane was started")
	}
}

func TestAgentRunClaude_AFailingTrustStepLeavesNoRow(t *testing.T) {
	t.Parallel()

	w := newWorld()
	rw := newUtenaWorld(t, "", "demo")
	w.trustExit = 21
	code, _, _ := runWithUtena(t, rw, w.runner(), &workspace.FakeFiles{}, longLimit, "agent", "new", "--no-wait", "demo.agent1")
	equal(t, 4, code)
	equal(t, []string{"script:trust"}, w.operations())
	equal(t, []string(nil), rw.agentRows())
}

func TestAgentRun_AFailingPaneStartDeletesTheRow(t *testing.T) {
	t.Parallel()

	for _, kind := range agentKinds {
		w := newWorld()
		rw := newUtenaWorld(t, "", "demo")
		runner := w.runner()
		inner := runner.OnRun
		runner.OnRun = func(args []string) ([]byte, error) {
			if cmd, _ := commandOf(args); cmd == "run" && !slices.Contains(args, "--wait") {
				return nil, &rex.ExitError{Status: 5, Stderr: "boom\n"}
			}
			return inner(args)
		}
		code, _, stderr := runWithUtena(t, rw, runner, &workspace.FakeFiles{}, longLimit, "agent", "new", "--no-wait", "--kind", kind, "demo.agent1")
		equal(t, 4, code, kind)
		equal(t, "utena: start: boom\n", stderr)
		equal(t, []string(nil), rw.agentRows(), "the row is deleted")
		if ops := w.operations(); !slices.Contains(ops, "script:delete") {
			t.Errorf("%s: operations %q: the OpenCode data was not deleted", kind, ops)
		}

		w.scriptErr["delete"] = &rex.ExitError{Status: 1, Stderr: "x\n"}
		code, _, stderr = runWithUtena(t, rw, runner, &workspace.FakeFiles{}, longLimit, "agent", "new", "--no-wait", "--kind", kind, "demo.agent1")
		equal(t, 4, code)
		if !strings.Contains(stderr, "the utena server's row for agent1 was left") {
			t.Errorf("stderr %q", stderr)
		}
		equal(t, 1, len(rw.agentRows()), "a failed directory delete keeps the row")
	}
}

func TestAgentRun_AFailedReadyStepKeepsTheRow(t *testing.T) {
	t.Parallel()

	w := newWorld()
	rw := newUtenaWorld(t, "", "demo")
	w.status = statusReply(recordJSON("", "blocked", "permission", "trust this folder"))
	code, _, _ := runWithUtena(t, rw, w.runner(), &workspace.FakeFiles{}, longLimit, "agent", "new", "--no-wait", "demo.agent1")
	equal(t, 4, code)
	if slices.Contains(w.operations(), "script:delete") {
		t.Error("the row was deleted although the pane was left")
	}
	equal(t, 1, len(rw.agentRows()))
}

func TestAgentRun_ClaudeScriptHasTheIDBeforeTheDoubleDash(t *testing.T) {
	t.Parallel()

	i, j := strings.Index(wantClaudeScript, `--session-id "$i" "$@"`), strings.Index(wantClaudeScript, `-- "$p"`)
	if i < 0 || i > j {
		t.Fatalf("script %q", wantClaudeScript)
	}
}

func startWorld(records map[string]string) (*world, *workspace.FakeFiles) {
	w := newWorld()
	w.sessions = `{"sessions":[{"session_id":"s0","label":"boot"}]}`
	return w, recordFiles(records)
}

func resumeRuns(runner *rex.FakeRunner) [][]string {
	var out [][]string
	for _, call := range callsOf(runner, "run") {
		if !slices.Contains(call, "--wait") && !slices.Contains(call, workspace.WatchLabel) {
			out = append(out, call)
		}
	}
	return out
}

func TestWorkspaceStart_ResumesEachRecordInNameOrderWithItsKindsScript(t *testing.T) {
	t.Parallel()

	w, files := startWorld(map[string]string{"k1": ocRec, "c1": claudeRec(claudeID)})
	runner := w.runner()
	code, stdout, stderr := runWith(t, runner, files, longLimit, "workspace", "start", "demo")
	equal(t, 0, code, stderr)
	equal(t, "demo\n", stdout)
	equal(t, "", stderr)
	runs := resumeRuns(runner)
	if len(runs) != 2 {
		t.Fatalf("runs %q", runs)
	}
	equal(t, []string{"--autostart=false", "run", "-s", "session:new", "--label", "c1", "--focus=false", "--json", "--", "sh", "-c", wantClaudeResume, "sh", "demo", "c1", claudeID}, runs[0])
	equal(t, []string{"--autostart=false", "run", "-s", "session:new", "--label", "k1", "--focus=false", "--json", "--", "sh", "-c", wantOpenCodeScript}, runs[1][:12])
	equal(t, []string{"sh", "demo", "k1", "", ""}, runs[1][12:])
	if strings.Contains(wantClaudeResume, "exec") || strings.Index(wantClaudeResume, "--resume") > strings.Index(wantClaudeResume, "--session-id") {
		t.Errorf("resume script %q", wantClaudeResume)
	}
	equal(t, []string(nil), w.log, "nothing is read from a screen or sent")
	equal(t, []string{"script:trust"}, w.operations())
}

func TestWorkspaceStart_ClaudePrepareRunsOnceBeforeTheFirstClaudePaneAndNotForOpenCode(t *testing.T) {
	t.Parallel()

	w, files := startWorld(map[string]string{"c1": claudeRec(claudeID), "c2": claudeRec("0e7f3a52-1c6d-4b9e-8a40-5d2f7c1b9e63"), "k1": ocRec})
	runner := w.runner()
	code, _, stderr := runWith(t, runner, files, longLimit, "workspace", "start", "demo")
	equal(t, 0, code, stderr)
	var order []string
	for _, c := range runner.Calls() {
		cmd, _ := commandOf(c)
		switch {
		case cmd == "run" && slices.Contains(c, workspace.TrustScript):
			order = append(order, "trust")
		case cmd == "run" && !slices.Contains(c, "--wait"):
			order = append(order, c[slices.Index(c, "--label")+1])
		}
	}
	equal(t, []string{workspace.WatchLabel, "trust", "c1", "c2", "k1"}, order)

	w, files = startWorld(map[string]string{"k1": ocRec})
	runner = w.runner()
	code, _, stderr = runWith(t, runner, files, longLimit, "workspace", "start", "demo")
	equal(t, 0, code, stderr)
	equal(t, 0, len(trustCalls(runner)))
}

func TestWorkspaceStart_OneFailingResumeLeavesTheOthersAndTheSession(t *testing.T) {
	t.Parallel()

	for _, failing := range []string{"c1", "k1"} {
		w, files := startWorld(map[string]string{"k1": ocRec, "c1": claudeRec(claudeID)})
		runner := w.runner()
		inner := runner.OnRun
		runner.OnRun = func(args []string) ([]byte, error) {
			if cmd, _ := commandOf(args); cmd == "run" && !slices.Contains(args, "--wait") && slices.Contains(args, failing) {
				return nil, &rex.ExitError{Status: 5, Stderr: "boom\n"}
			}
			return inner(args)
		}
		code, stdout, stderr := runWith(t, runner, files, longLimit, "workspace", "start", "demo")
		equal(t, 4, code, failing)
		equal(t, "", stdout)
		equal(t, "utena: resume "+failing+": start: boom\n", stderr)
		equal(t, 2, len(resumeRuns(runner)), "the other agent is still tried")
		equal(t, 0, len(callsOf(runner, "kill")))
	}
}

func TestWorkspaceStart_AResumedClaudeAtTheTrustDialogFailsWithoutKeys(t *testing.T) {
	t.Parallel()

	w, files := startWorld(map[string]string{"c1": claudeRec(claudeID)})
	w.status = statusReply(recordJSON("", "blocked", "permission", "trust this folder"))
	code, _, stderr := runWith(t, w.runner(), files, longLimit, "workspace", "start", "demo")
	equal(t, 4, code)
	equal(t, "utena: resume c1: trust: the dialog is still showing (pane c1, "+paneID+", was left running)\n", stderr)
	equal(t, []string(nil), w.sent())
	equal(t, 0, len(callsOf(w.runner(), "kill")))
}

func TestWorkspaceStart_AFailingTrustStepFailsEveryClaudeAndNotOpenCode(t *testing.T) {
	t.Parallel()

	w, files := startWorld(map[string]string{"c1": claudeRec(claudeID), "c2": claudeRec("1a2b3c4d-0000-4000-8000-000000000002"), "k1": ocRec})
	w.trustExit = 21
	runner := w.runner()
	code, _, stderr := runWith(t, runner, files, longLimit, "workspace", "start", "demo")
	equal(t, 4, code)
	equal(t, "utena: resume c1: trust: ~/.claude.json not changed: not in the expected shape\nutena: resume c2: trust: ~/.claude.json not changed: not in the expected shape\n", stderr)
	equal(t, 1, len(resumeRuns(runner)), "OpenCode is still resumed")
	equal(t, 1, len(trustCalls(runner)))
}

func TestWorkspaceStart_AUtenaServerThatCannotBeReadOpensNothing(t *testing.T) {
	t.Parallel()

	w := newWorld()
	runner := w.runner()
	rw := newUtenaWorld(t, "")
	code, stdout, stderr := runWithUtena(t, rw, runner, &workspace.FakeFiles{}, longLimit, "workspace", "start", "demo")
	equal(t, 3, code)
	equal(t, "", stdout)
	equal(t, "utena: server: workspace demo is not on the utena server; run workspace new demo to add it\n", stderr)
	equal(t, [][]string(nil), runner.Calls(), "no session was opened")

	w = newWorld()
	runner = w.runner()
	rw = newUtenaWorld(t, "", "demo")
	rw.utena.Close()
	code, stdout, stderr = runWithUtena(t, rw, runner, &workspace.FakeFiles{}, longLimit, "workspace", "start", "demo")
	equal(t, 4, code)
	equal(t, "", stdout)
	if !strings.HasPrefix(stderr, "utena: server: ") {
		t.Errorf("stderr %q", stderr)
	}
	equal(t, [][]string(nil), runner.Calls(), "no session was opened")
}

func TestWorkspaceStart_NoRecordsStartsNothingAndPrintsWS(t *testing.T) {
	t.Parallel()

	w, files := startWorld(nil)
	runner := w.runner()
	code, stdout, stderr := runWith(t, runner, files, longLimit, "workspace", "start", "demo")
	equal(t, 0, code, stderr)
	equal(t, "demo\n", stdout)
	equal(t, 0, len(resumeRuns(runner)))
	equal(t, 0, len(trustCalls(runner)))
}
