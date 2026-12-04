package main

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/rex"
	"github.com/eleonorayaya/utena/internal/workspace"
)

const parkPID = 4242

func rootWithPID(state string, pid int) string {
	return statusReply(fmt.Sprintf(`{"id":"","state":%q,"app":"x","owner":{"pid":%d,"name":"2.1.333"}}`, state, pid))
}

type parkWorld struct {
	*projectWorld
	w *world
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
	w.statuses["block:c1"] = rootWithPID("working", parkPID)
	return &parkWorld{projectWorld: p, w: w}
}

func (pw *parkWorld) run(args ...string) (int, string, string, *rex.FakeRunner) {
	pw.t.Helper()
	runner := pw.w.runner()
	code, stdout, stderr := runWithUtena(pw.t, pw.utenaWorld, runner, &workspace.FakeFiles{}, longLimit, args...)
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
		"no --then":            {"agent", "park", "-w", "ws", "c1", "--", "--ready"},
		"an empty --then":      {"agent", "park", "-w", "ws", "c1", "--then", " ", "--", "--ready"},
		"no watch arguments":   {"agent", "park", "-w", "ws", "c1", "--then", "go"},
		"nothing after --":     {"agent", "park", "-w", "ws", "c1", "--then", "go", "--"},
		"a bad filter":         {"agent", "park", "-w", "ws", "c1", "--then", "go", "--", "--ready", "--blocked"},
		"an unknown flag":      {"agent", "park", "-w", "ws", "c1", "--then", "go", "--", "--nope"},
		"an operand":           {"agent", "park", "-w", "ws", "c1", "--then", "go", "--", "ut-1"},
		"a bad tag":            {"agent", "park", "-w", "ws", "c1", "--then", "go", "--", "--tag", "project:x"},
		"a newline in --then":  {"agent", "park", "-w", "ws", "c1", "--then", "a\nb", "--", "--ready"},
		"a newline in a watch": {"agent", "park", "-w", "ws", "c1", "--then", "go", "--", "--tag", "a\nb"},
		"a bad name":           {"agent", "park", "-w", "ws", "Bad", "--then", "go", "--", "--ready"},
		"a bad workspace":      {"agent", "park", "-w", "Bad", "c1", "--then", "go", "--", "--ready"},
		"two names":            {"agent", "park", "-w", "ws", "c1", "c2", "--then", "go", "--", "--ready"},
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

			code, stdout, _, runner := pw.run(append([]string{"agent", "park", "-w", "ws", "c1", "--then", "go", "--"}, tc.args...)...)

			assert.Equal(t, tc.code, code)
			assert.Empty(t, stdout)
			assert.Empty(t, runner.Calls())
		})
	}
}

func TestAgentPark_AnUnknownAgentExitsThreeBeforeRex(t *testing.T) {
	t.Parallel()
	pw := newParkWorld(t)

	code, _, _, runner := pw.run("agent", "park", "-w", "ws", "ghost", "--then", "go", "--", "--ready")

	assert.Equal(t, 3, code)
	assert.Empty(t, runner.Calls())
}

func TestAgentPark_AnAlreadySatisfiedWaitPrintsTheItemsAndExitsTenWithoutParking(t *testing.T) {
	t.Parallel()
	pw := newParkWorld(t)
	pw.shim.ReplyWhen([]string{"ready", "--parent", "ut-1"}, list(item("ut-1.1", "A", "task", "open", "", "ut-1", "project:alpha")), "", 0)

	code, stdout, stderr, runner := pw.run("agent", "park", "-w", "ws", "c1", "--then", "go", "--", "--ready", "--json")

	assert.Equal(t, 10, code, stderr)
	assert.Equal(t, `{"items":[{"id":"ut-1.1","title":"A","type":"task","status":"open","projects":["alpha"],"tags":[],"parent":"ut-1","after":[]}]}`+"\n", stdout)
	assert.Empty(t, runner.Calls())
}

func TestAgentPark_ParksWithOneHostScriptCarryingThePidIdAndValuesAsArguments(t *testing.T) {
	t.Parallel()
	pw := newParkWorld(t)
	prompt := "it's \"done\" now; $(touch x)"

	code, stdout, stderr, runner := pw.run("agent", "park", "-w", "ws", "c1", "--then", prompt, "--", "--ready", "--tag", "a-b")

	assert.Equal(t, 0, code, stderr)
	assert.Equal(t, "c1\n", stdout)
	runs := scriptRuns(runner)
	require.Len(t, runs, 1)
	i := slices.Index(runs[0], "-c")
	assert.Equal(t, workspace.ParkScript, runs[0][i+1])
	assert.Equal(t, []string{"sh", "ws", "c1", "4242", claudeID, "--ready", "--tag", "a-b", prompt}, runs[0][i+2:])
	assert.NotContains(t, workspace.ParkScript, prompt)
	assert.Empty(t, callsOf(runner, "kill"))
}

func TestAgentPark_Refusals(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		name  string
		setup func(*parkWorld)
		code  int
		msg   string
	}{
		"an OpenCode agent":          {"o1", func(*parkWorld) {}, 2, "OpenCode agents can't be parked yet"},
		"a pane that is not running": {"c1", func(pw *parkWorld) { pw.w.blocks = blocksOf("o1", "block:o1") }, 3, "panes: c1 is not running"},
		"no root record":             {"c1", func(pw *parkWorld) { pw.w.statuses["block:c1"] = statusReply(recordJSON("child", "working", "", "")) }, 4, "c1 has no process id to stop; if agent ls shows it unknown after a Rex restart, run: utena agent stop -w ws c1 && utena agent resume -w ws c1"},
		"no process id":              {"c1", func(pw *parkWorld) { pw.w.statuses["block:c1"] = statusReply(recordJSON("", "working", "", "")) }, 4, "c1 has no process id to stop; if agent ls shows it unknown after a Rex restart, run: utena agent stop -w ws c1 && utena agent resume -w ws c1"},
		"not run by the wrapper":     {"c1", func(pw *parkWorld) { pw.w.scriptErr["park"] = &rex.ExitError{Status: 40} }, 4, "was not started by the wrapper; restart it (agent stop, agent resume)"},
		"a failed write":             {"c1", func(pw *parkWorld) { pw.w.scriptErr["park"] = &rex.ExitError{Status: 42} }, 4, "was not stopped"},
		"a failed kill":              {"c1", func(pw *parkWorld) { pw.w.scriptErr["park"] = &rex.ExitError{Status: 43} }, 4, "the request was removed"},
		"another script failure":     {"c1", func(pw *parkWorld) { pw.w.scriptErr["park"] = &rex.ExitError{Status: 9} }, 4, "park:"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			pw := newParkWorld(t)
			tc.setup(pw)

			code, stdout, stderr, _ := pw.run("agent", "park", "-w", "ws", tc.name, "--then", "go", "--", "--ready")

			assert.Equal(t, tc.code, code, stderr)
			assert.Empty(t, stdout)
			assert.Contains(t, stderr, tc.msg)
		})
	}
}

func TestAgentPark_AParkedAgentHasNoRootRecordSoItIsRefusedByTheRequestFileCheckWithExitOne(t *testing.T) {
	t.Parallel()
	pw := newParkWorld(t)
	pw.w.statuses["block:c1"] = statusReply()
	pw.w.parked["c1"] = true

	code, stdout, stderr, runner := pw.run("agent", "park", "-w", "ws", "c1", "--then", "go", "--", "--ready")

	assert.Equal(t, 1, code, stderr)
	assert.Empty(t, stdout)
	assert.Contains(t, stderr, "park: c1 is already parked")
	assert.Equal(t, []string{"sh", "ws", "c1"}, scriptRuns(runner)[0][slices.Index(scriptRuns(runner)[0], "-c")+2:])
	assert.Len(t, scriptRuns(runner), 1, "the park script did not run")
}

func TestAgentLs_ShowsParkedOnlyForAClaudeAgentWithAPaneNoRootRecordAndARequestFile(t *testing.T) {
	t.Parallel()
	pw := newParkWorld(t)
	pw.w.blocks = blocksOf("c1", "block:c1", "o1", "block:o1", "impl", "block:impl")
	pw.w.statuses["block:c1"] = statusReply(recordJSON("child", "working", "", ""))
	pw.w.statuses["block:o1"] = statusReply()
	pw.w.statuses["block:impl"] = statusReply(recordJSON("", "idle", "", ""))
	pw.w.parked["c1"] = true

	code, stdout, stderr, runner := pw.run("agent", "ls", "-w", "ws")

	assert.Equal(t, 0, code, stderr)
	assert.Equal(t, [][]string{{"c1", "claude", "parked", "-"}, {"impl", "claude", "idle", "-"}, {"o1", "opencode", "unknown", "-"}}, rowsOf(stdout))
	scripts := scriptRuns(runner)
	require.Len(t, scripts, 1, "only the Claude agent without a root record pays for the file check")
	assert.Equal(t, []string{"sh", "ws", "c1"}, scripts[0][slices.Index(scripts[0], "-c")+2:])
}

func TestAgentLs_AClaudeAgentWithNoRootRecordAndNoRequestFileIsUnknown(t *testing.T) {
	t.Parallel()
	pw := newParkWorld(t)
	pw.w.blocks = blocksOf("c1", "block:c1")
	pw.w.statuses["block:c1"] = statusReply()

	code, stdout, stderr, _ := pw.run("agent", "ls", "-w", "ws")

	assert.Equal(t, 0, code, stderr)
	assert.Equal(t, [][]string{{"c1", "claude", "unknown", "-"}, {"impl", "claude", "stopped", "-"}, {"o1", "opencode", "stopped", "-"}}, rowsOf(stdout))
}

func TestAgentResume_StartsAStoppedAgentThroughTheResumeScript(t *testing.T) {
	t.Parallel()
	pw := newParkWorld(t)
	pw.w.blocks = blocksOf("o1", "block:o1")

	code, stdout, stderr, runner := pw.run("agent", "resume", "-w", "ws", "c1")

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
		"running":             {"c1", false, nil, "c1 already has a pane; if agent ls shows it unknown after a Rex restart, run: utena agent stop -w ws c1 && utena agent resume -w ws c1"},
		"running with a host": {"c1", false, []string{"-S", "host-a"}, "run: utena agent stop -w ws -S HOST c1 && utena agent resume -w ws -S HOST c1"},
		"parked":              {"c1", true, nil, "c1 is parked; to wake it early run: utena agent stop -w ws c1 && utena agent resume -w ws c1"},
		"an OpenCode agent":   {"o1", false, nil, "o1 is already running"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			pw := newParkWorld(t)
			pw.w.parked[tc.agent] = tc.parked

			code, stdout, stderr, runner := pw.run(append([]string{"agent", "resume", "-w", "ws", tc.agent}, tc.extra...)...)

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

	code, _, _, _ := pw.run("agent", "resume", "-w", "ws", "ghost")
	assert.Equal(t, 3, code)
	code, _, _, runner := pw.run("agent", "resume", "-w", "ws", "Bad")
	assert.Equal(t, 2, code)
	assert.Empty(t, paneRun(runner))
}

func TestAgentLs_NamesEachClaudeAgentWithNoStatusOnStderrWithOneRecoveryLine(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		args   []string
		stderr string
	}{
		"several agents": {nil, "utena: agent ls: c1, impl report no status; if Rex restarted, run: for n in c1 impl; do utena agent stop -w ws \"$n\" && utena agent resume -w ws \"$n\" || break; done\n"},
		"with a host":    {[]string{"-S", "host-a"}, "utena: agent ls: c1, impl report no status; if Rex restarted, run: for n in c1 impl; do utena agent stop -w ws -S HOST \"$n\" && utena agent resume -w ws -S HOST \"$n\" || break; done\n"},
		"as JSON":        {[]string{"--json"}, "utena: agent ls: c1, impl report no status; if Rex restarted, run: for n in c1 impl; do utena agent stop -w ws \"$n\" && utena agent resume -w ws \"$n\" || break; done\n"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			pw := newParkWorld(t)
			pw.w.blocks = blocksOf("c1", "block:c1", "o1", "block:o1", "impl", "block:impl")
			pw.w.statuses["block:c1"] = statusReply()
			pw.w.statuses["block:o1"] = statusReply()
			pw.w.statuses["block:impl"] = statusReply()

			code, _, stderr, _ := pw.run(append([]string{"agent", "ls", "-w", "ws"}, tc.args...)...)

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

	code, _, stderr, _ := pw.run("agent", "ls", "-w", "ws")

	assert.Equal(t, 0, code)
	assert.Equal(t, "utena: agent ls: c1 reports no status; if Rex restarted, run: utena agent stop -w ws c1 && utena agent resume -w ws c1\n", stderr)
}

func TestAgentPark_NoProcessIDMessageCarriesTheHostWhenGiven(t *testing.T) {
	t.Parallel()
	pw := newParkWorld(t)
	pw.w.statuses["block:c1"] = statusReply(recordJSON("", "working", "", ""))

	code, _, stderr, _ := pw.run("agent", "park", "-w", "ws", "c1", "-S", "host-a", "--then", "go", "--", "--ready")

	assert.Equal(t, 4, code)
	assert.Contains(t, stderr, "c1 has no process id to stop; if agent ls shows it unknown after a Rex restart, run: utena agent stop -w ws -S HOST c1 && utena agent resume -w ws -S HOST c1")
	assert.NotContains(t, stderr, "host-a")
}

func TestAgentLs_NoRecoveryLineForAParkedAgentAnOpenCodeAgentOrAWorkingOne(t *testing.T) {
	t.Parallel()
	pw := newParkWorld(t)
	pw.w.statuses["block:c1"] = statusReply()
	pw.w.statuses["block:o1"] = statusReply()
	pw.w.parked["c1"] = true
	pw.w.blocks = blocksOf("c1", "block:c1", "o1", "block:o1", "impl", "block:impl")
	pw.w.statuses["block:impl"] = statusReply(recordJSON("", "working", "", ""))

	code, stdout, stderr, _ := pw.run("agent", "ls", "-w", "ws")

	assert.Equal(t, 0, code)
	assert.Equal(t, [][]string{{"c1", "claude", "parked", "-"}, {"impl", "claude", "working", "-"}, {"o1", "opencode", "unknown", "-"}}, rowsOf(stdout))
	assert.Empty(t, stderr)
}

func TestAgentRecovery_StopThenResumeRestartsARestoredPaneThroughTheResumeScript(t *testing.T) {
	t.Parallel()
	pw := newParkWorld(t)
	pw.w.statuses["block:c1"] = statusReply()

	code, _, stderr, _ := pw.run("agent", "stop", "-w", "ws", "c1")
	assert.Equal(t, 0, code, stderr)
	assert.Equal(t, []string{"close:block:c1"}, pw.w.operations()[:1])

	pw.w.blocks = blocksOf("o1", "block:o1")
	code, stdout, stderr, runner := pw.run("agent", "resume", "-w", "ws", "c1")

	assert.Equal(t, 0, code, stderr)
	assert.Equal(t, "c1\n", stdout)
	run := paneRun(runner)
	require.NotNil(t, run)
	assert.Equal(t, []string{wantClaudeResume, "sh", "ws", "c1", claudeID}, run[slices.Index(run, "-c")+1:])
}
