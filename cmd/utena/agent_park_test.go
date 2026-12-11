package main

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/rex"
	"github.com/eleonorayaya/utena/internal/workspace"
)

const (
	wrapperPID       = 4242
	parkLimit        = 2 * time.Second
	parkShortLimit   = 300 * time.Millisecond
	exitDialogScreen = "  The following will stop when you exit:\n    shell: sleep 30\n\n  ❯ 1. Exit and stop tasks\n    2. Stay\n\n  Enter to confirm\n"
)

func wrapperRoot(state string) string {
	return statusReply(fmt.Sprintf(`{"state":%q,"app":"claude-code","owner":{"pid":%d,"name":"bash"}}`, state, wrapperPID))
}

func blockedRoot(kind, msg string) string {
	return statusReply(fmt.Sprintf(`{"state":"blocked","kind":%q,"msg":%q,"app":"claude-code","owner":{"pid":%d,"name":"bash"}}`, kind, msg, wrapperPID))
}

type parkWorld struct {
	*projectWorld
	w     *world
	limit time.Duration
}

func newParkWorld(t *testing.T, tags ...string) *parkWorld {
	t.Helper()
	p := newProjectWorld(t, "host-a")
	p.team(tags...)
	id := claudeID
	_, err := p.client.AddAgent(context.Background(), "ws", api.CreateAgentRequest{Name: "c1", Kind: "claude", ConversationID: &id, Tags: tags})
	require.NoError(t, err)
	_, err = p.client.AddAgent(context.Background(), "ws", api.CreateAgentRequest{Name: "o1", Kind: "opencode"})
	require.NoError(t, err)
	p.give("ws", "ut-1", "alpha")
	p.shim.Reply("[]", "", 0)
	w := newWorld()
	w.sessions = `{"sessions":[{"session_id":"s1","label":"ws"}]}`
	w.blocks = blocksOf("c1", "block:c1", "o1", "block:o1")
	w.statuses["block:c1"] = wrapperRoot("idle")
	return &parkWorld{projectWorld: p, w: w, limit: parkLimit}
}

func (pw *parkWorld) run(args ...string) (int, string, string, *rex.FakeRunner) {
	pw.t.Helper()
	runner := pw.w.runner()
	code, stdout, stderr := runWithUtena(pw.t, pw.utenaWorld, runner, &workspace.FakeFiles{}, pw.limit, args...)
	return code, stdout, stderr, runner
}

func rowsOf(table string) [][]string {
	var rows [][]string
	for _, line := range strings.Split(strings.TrimSpace(table), "\n")[1:] {
		rows = append(rows, strings.Fields(line))
	}
	return rows
}

func scriptRuns(runner *rex.FakeRunner) [][]string {
	var out [][]string
	for _, call := range callsOf(runner, "run") {
		if slices.Contains(call, "--wait") {
			out = append(out, call)
		}
	}
	return out
}

func TestAgentPark_UsageErrorsExitTwoWithoutCallingRexOrBd(t *testing.T) {
	t.Parallel()
	tests := map[string][]string{
		"no --then":            {"agent", "park", "ws.c1", "--", "--ready"},
		"an empty --then":      {"agent", "park", "ws.c1", " ", "--", "--ready"},
		"no watch arguments":   {"agent", "park", "ws.c1", "go"},
		"nothing after --":     {"agent", "park", "ws.c1", "go", "--"},
		"a bad filter":         {"agent", "park", "ws.c1", "go", "--", "--ready", "--blocked"},
		"an unknown flag":      {"agent", "park", "ws.c1", "go", "--", "--nope"},
		"an operand":           {"agent", "park", "ws.c1", "go", "--", "ut-1"},
		"a bad tag":            {"agent", "park", "ws.c1", "go", "--", "--tag", "project:x"},
		"a newline in --then":  {"agent", "park", "ws.c1", "a\nb", "--", "--ready"},
		"a newline in a watch": {"agent", "park", "ws.c1", "go", "--", "--tag", "a\nb"},
		"a bad name":           {"agent", "park", "ws.Bad", "go", "--", "--ready"},
		"a bad workspace":      {"agent", "park", "Bad.c1", "go", "--", "--ready"},
		"two names":            {"agent", "park", "ws.c1", "c2", "go", "--", "--ready"},
	}
	for name, args := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			pw := newParkWorld(t)

			code, stdout, _, runner := pw.run(args...)

			assert.Equal(t, 2, code)
			assert.Empty(t, stdout)
			assert.Empty(t, runner.Calls())
			assert.Empty(t, pw.shim.Calls())
		})
	}
}

func TestAgentPark_AServerRefusalOrAFailedPollIsAnErrorAndNothingIsKilled(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		args   []string
		reply  [3]any
		code   int
		agents bool
	}{
		"no tags on --mine --ready": {[]string{"--mine", "--ready"}, [3]any{"[]", "", 0}, 2, true},
		"bd refuses":                {[]string{"--blocked"}, [3]any{"", "refused", 1}, 1, true},
		"bd output is not a list":   {[]string{"--blocked"}, [3]any{"nope", "", 0}, 4, true},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			pw := newParkWorld(t)
			pw.shim.Reply(tc.reply[0].(string), tc.reply[1].(string), tc.reply[2].(int))

			code, stdout, _, runner := pw.run(append([]string{"agent", "park", "ws.c1", "go", "--"}, tc.args...)...)

			assert.Equal(t, tc.code, code)
			assert.Empty(t, stdout)
			assert.Empty(t, runner.Calls())
		})
	}
}

func TestAgentPark_AnUnknownAgentExitsThreeBeforeRex(t *testing.T) {
	t.Parallel()
	pw := newParkWorld(t)

	code, _, _, runner := pw.run("agent", "park", "ws.ghost", "go", "--", "--ready")

	assert.Equal(t, 3, code)
	assert.Empty(t, runner.Calls())
}

func TestAgentPark_AnAlreadySatisfiedWaitPrintsTheItemsAndExitsTenWithoutParking(t *testing.T) {
	t.Parallel()
	pw := newParkWorld(t)
	pw.shim.ReplyWhen([]string{"ready", "--parent", "ut-1"}, list(item("ut-1.1", "A", "task", "open", "", "ut-1", "project:alpha")), "", 0)

	code, stdout, stderr, runner := pw.run("agent", "park", "ws.c1", "go", "--", "--ready", "--json")

	assert.Equal(t, 10, code, stderr)
	assert.Equal(t, `{"items":[{"id":"ut-1.1","title":"A","type":"task","status":"open","projects":["alpha"],"tags":[],"parent":"ut-1","after":[]}]}`+"\n", stdout)
	assert.Empty(t, runner.Calls())
}

func TestAgentPark_OnItsAssigneeATaskMarkedDoneDoesNotCountAsHeld(t *testing.T) {
	t.Parallel()
	held := []string{"list", "--json", "--limit", "100", "--assignee", "ws.c1"}
	t.Run("marked done: it parks", func(t *testing.T) {
		t.Parallel()
		pw := newParkWorld(t)
		pw.shim.ReplyWhen(held, list(item("ut-1.1", "A", "task", "in_progress", "ws.c1", "ut-1", "project:alpha", "utena:done")), "", 0)

		code, stdout, stderr, runner := pw.run("agent", "park", "ws.c1", "go", "--", "--assignee", "ws.c1", "--once")

		assert.NotEqual(t, 10, code, stderr)
		assert.Empty(t, stdout)
		assert.NotEmpty(t, scriptRuns(runner), "the park script ran")
	})
	t.Run("not marked: exit 10", func(t *testing.T) {
		t.Parallel()
		pw := newParkWorld(t)
		pw.shim.ReplyWhen(held, list(item("ut-1.1", "A", "task", "in_progress", "ws.c1", "ut-1", "project:alpha")), "", 0)

		code, stdout, stderr, runner := pw.run("agent", "park", "ws.c1", "go", "--", "--assignee", "ws.c1", "--once")

		assert.Equal(t, 10, code, stderr)
		assert.Contains(t, stdout, "ut-1.1")
		assert.Empty(t, runner.Calls())
	})
}

func TestAgentPark_AParkedAgentHasNoRootRecordSoItIsRefusedByTheRequestFileCheckWithExitOne(t *testing.T) {
	t.Parallel()
	pw := newParkWorld(t)
	pw.w.statuses["block:c1"] = statusReply()
	pw.w.parked["c1"] = true

	code, stdout, stderr, runner := pw.run("agent", "park", "ws.c1", "go", "--", "--ready")

	assert.Equal(t, 1, code, stderr)
	assert.Empty(t, stdout)
	assert.Contains(t, stderr, "park: c1 is already parked")
	assert.Equal(t, []string{"sh", "ws", "c1"}, scriptRuns(runner)[0][slices.Index(scriptRuns(runner)[0], "-c")+2:])
	assert.Len(t, scriptRuns(runner), 1, "the park script did not run")
}

func TestAgentLs_ShowsAParkedAgentAsUnknownAndMakesNoRexRun(t *testing.T) {
	t.Parallel()
	pw := newParkWorld(t)
	pw.w.blocks = blocksOf("c1", "block:c1", "o1", "block:o1", "impl", "block:impl")
	pw.w.statuses["block:c1"] = statusReply(recordJSON("child", "working", "", ""))
	pw.w.statuses["block:o1"] = statusReply()
	pw.w.statuses["block:impl"] = statusReply(recordJSON("", "idle", "", ""))
	pw.w.parked["c1"] = true

	code, stdout, stderr, runner := pw.run("agent", "ls", "ws")

	assert.Equal(t, 0, code, stderr)
	assert.Equal(t, [][]string{{"c1", "claude", "unknown", "-"}, {"impl", "claude", "idle", "-"}, {"o1", "opencode", "unknown", "-"}}, rowsOf(stdout))
	assert.Empty(t, callsOf(runner, "run"), "agent ls makes no rex run")
}

func TestAgentLs_AClaudeAgentWithNoRootRecordAndNoRequestFileIsUnknown(t *testing.T) {
	t.Parallel()
	pw := newParkWorld(t)
	pw.w.blocks = blocksOf("c1", "block:c1")
	pw.w.statuses["block:c1"] = statusReply()

	code, stdout, stderr, _ := pw.run("agent", "ls", "ws")

	assert.Equal(t, 0, code, stderr)
	assert.Equal(t, [][]string{{"c1", "claude", "unknown", "-"}, {"impl", "claude", "stopped", "-"}, {"o1", "opencode", "stopped", "-"}}, rowsOf(stdout))
}

func TestAgentResume_StartsAStoppedAgentThroughTheResumeScript(t *testing.T) {
	t.Parallel()
	pw := newParkWorld(t)
	pw.w.blocks = blocksOf("o1", "block:o1")

	code, stdout, stderr, runner := pw.run("agent", "resume", "ws.c1")

	assert.Equal(t, 0, code, stderr)
	assert.Equal(t, "c1\n", stdout)
	run := paneRun(runner)
	require.NotNil(t, run)
	assert.Equal(t, []string{wantClaudeResume, "sh", "ws", "c1", claudeID}, run[slices.Index(run, "-c")+1:])
	assert.Equal(t, []string{"script:trust"}, pw.w.operations())
}

func TestAgentResume_RefusesAnAgentWhosePaneExistsAndSaysWhenItIsParked(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		agent  string
		parked bool
		extra  []string
		msg    string
	}{
		"running":           {"c1", false, nil, "c1 already has a pane; if agent ls shows it unknown after a Rex restart, run: utena agent stop ws.c1 && utena agent resume ws.c1"},
		"parked":            {"c1", true, nil, "c1 is parked; to wake it early run: utena agent stop ws.c1 && utena agent resume ws.c1"},
		"an OpenCode agent": {"o1", false, nil, "o1 is already running"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			pw := newParkWorld(t)
			pw.w.parked[tc.agent] = tc.parked

			code, stdout, stderr, runner := pw.run(append([]string{"agent", "resume", "ws." + tc.agent}, tc.extra...)...)

			assert.Equal(t, 1, code, stderr)
			assert.Empty(t, stdout)
			assert.Contains(t, stderr, tc.msg)
			if tc.agent == "o1" {
				assert.NotContains(t, stderr, "utena agent stop")
			}
			assert.NotContains(t, stderr, "host-a")
			assert.Nil(t, paneRun(runner))
		})
	}
}

func TestAgentResume_UnknownAgentAndBadNamesAreRefused(t *testing.T) {
	t.Parallel()
	pw := newParkWorld(t)

	code, _, _, _ := pw.run("agent", "resume", "ws.ghost")
	assert.Equal(t, 3, code)
	code, _, _, runner := pw.run("agent", "resume", "ws.Bad")
	assert.Equal(t, 2, code)
	assert.Empty(t, paneRun(runner))
}

func TestAgentLs_NamesEachClaudeAgentWithNoStatusOnStderrWithOneRecoveryLine(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		args   []string
		stderr string
	}{
		"several agents": {nil, "utena: agent ls: c1, impl report no status (a parked agent has none and wakes by itself); if Rex restarted, run: for n in c1 impl; do utena agent stop ws.$n && utena agent resume ws.$n || break; done (this loses a parked agent's wake prompt)\n"},
		"as JSON":        {[]string{"--json"}, "utena: agent ls: c1, impl report no status (a parked agent has none and wakes by itself); if Rex restarted, run: for n in c1 impl; do utena agent stop ws.$n && utena agent resume ws.$n || break; done (this loses a parked agent's wake prompt)\n"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			pw := newParkWorld(t)
			pw.w.blocks = blocksOf("c1", "block:c1", "o1", "block:o1", "impl", "block:impl")
			pw.w.statuses["block:c1"] = statusReply()
			pw.w.statuses["block:o1"] = statusReply()
			pw.w.statuses["block:impl"] = statusReply()

			code, _, stderr, _ := pw.run(append([]string{"agent", "ls", "ws"}, tc.args...)...)

			assert.Equal(t, 0, code)
			assert.Equal(t, tc.stderr, stderr)
		})
	}
}

func TestAgentLs_OneAgentWithNoStatusGetsTheSingleFormWithoutAHost(t *testing.T) {
	t.Parallel()
	pw := newParkWorld(t)
	pw.w.blocks = blocksOf("c1", "block:c1")
	pw.w.statuses["block:c1"] = statusReply()

	code, _, stderr, _ := pw.run("agent", "ls", "ws")

	assert.Equal(t, 0, code)
	assert.Equal(t, "utena: agent ls: c1 reports no status (a parked agent has none and wakes by itself); if Rex restarted, run: utena agent stop ws.c1 && utena agent resume ws.c1 (this loses a parked agent's wake prompt)\n", stderr)
}

func TestAgentLs_NoRecoveryLineForAnOpenCodeAgentOrAWorkingOne(t *testing.T) {
	t.Parallel()
	pw := newParkWorld(t)
	pw.w.statuses["block:c1"] = statusReply()
	pw.w.statuses["block:o1"] = statusReply()
	pw.w.blocks = blocksOf("o1", "block:o1", "impl", "block:impl")
	pw.w.statuses["block:impl"] = statusReply(recordJSON("", "working", "", ""))

	code, stdout, stderr, _ := pw.run("agent", "ls", "ws")

	assert.Equal(t, 0, code)
	assert.Equal(t, [][]string{{"c1", "claude", "stopped", "-"}, {"impl", "claude", "working", "-"}, {"o1", "opencode", "unknown", "-"}}, rowsOf(stdout))
	assert.Empty(t, stderr)
}

func TestAgentRecovery_StopThenResumeRestartsARestoredPaneThroughTheResumeScript(t *testing.T) {
	t.Parallel()
	pw := newParkWorld(t)
	pw.w.statuses["block:c1"] = statusReply()

	code, _, stderr, _ := pw.run("agent", "stop", "ws.c1")
	assert.Equal(t, 0, code, stderr)
	assert.Equal(t, []string{"close:block:c1"}, pw.w.operations()[:1])

	pw.w.blocks = blocksOf("o1", "block:o1")
	code, stdout, stderr, runner := pw.run("agent", "resume", "ws.c1")

	assert.Equal(t, 0, code, stderr)
	assert.Equal(t, "c1\n", stdout)
	run := paneRun(runner)
	require.NotNil(t, run)
	assert.Equal(t, []string{wantClaudeResume, "sh", "ws", "c1", claudeID}, run[slices.Index(run, "-c")+1:])
}
