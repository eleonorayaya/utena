package main

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/workspace"
)

func runTail(t *testing.T, run []string) []string {
	t.Helper()
	i := slices.Index(run, "-c")
	require.GreaterOrEqual(t, i, 0, "no pane run call: %q", run)
	return run[i+2:]
}

func TestAgentRunClaude_TheMergeAndMoveProgramsAreArgumentsAndNotScriptText(t *testing.T) {
	t.Parallel()

	rw := newUtenaWorld(t, "", "demo")
	runner := newWorld().runner()
	code, _, stderr := runWithUtena(t, rw, runner, &workspace.FakeFiles{}, longLimit, "agent", "run", "-w", "demo", "agent1", "go")
	equal(t, 0, code, stderr)

	var run []string
	for _, call := range callsOf(runner, "run") {
		if !slices.Contains(call, "--wait") {
			run = call
		}
	}
	require.NotNil(t, run)
	script := run[slices.Index(run, "-c")+1]
	tail := run[slices.Index(run, "-c")+2:]
	equal(t, []string{"sh", "demo", "agent1", "go"}, tail[:4])
	equal(t, []string{workspace.MergeProgram, workspace.MoveProgram}, tail[5:7])
	if strings.Contains(script, "JSON::PP") || strings.Contains(script, "realpath") {
		t.Errorf("a program is in the script text: %q", script)
	}
}

func onlyLaunch(t *testing.T, rw *utenaWorld) string {
	t.Helper()
	agents, err := rw.client.ListAgents(context.Background(), "demo")
	require.NoError(t, err)
	require.Len(t, agents, 1)
	return string(agents[0].Launch)
}

func TestAgentRunClaude_ModelPassThroughAndPromptAreSeparateArguments(t *testing.T) {
	t.Parallel()

	rw := newUtenaWorld(t, "", "demo")
	runner := newWorld().runner()
	code, _, stderr := runWithUtena(t, rw, runner, &workspace.FakeFiles{}, longLimit, "agent", "run", "--kind", "claude", "-w", "demo", "--model", "opus", "agent1", "reply", "--", "--settings", `{"a":1}`, "--verbose")
	equal(t, 0, code, stderr)

	tail := runTail(t, paneRun(runner))
	require.Len(t, tail, 10)
	require.True(t, uuidV4.MatchString(tail[4]), "ID %q", tail[4])
	equal(t, []string{"sh", "demo", "agent1", "reply"}, tail[:4])
	equal(t, []string{"--model", "opus", "--settings", `{"a":1}`, "--verbose"}, tail[5:])
	require.JSONEq(t, `{"model":"opus","args":["--settings","{\"a\":1}","--verbose"]}`, onlyLaunch(t, rw))
}

func TestAgentRunClaude_ModelOnlyAndPassThroughOnly(t *testing.T) {
	t.Parallel()

	rw := newUtenaWorld(t, "", "demo")
	runner := newWorld().runner()
	code, _, stderr := runWithUtena(t, rw, runner, &workspace.FakeFiles{}, longLimit, "agent", "run", "-w", "demo", "--model", "opus", "agent1")
	equal(t, 0, code, stderr)
	tail := runTail(t, paneRun(runner))
	require.Len(t, tail, 7)
	require.True(t, uuidV4.MatchString(tail[4]))
	equal(t, []string{"sh", "demo", "agent1", ""}, tail[:4])
	equal(t, []string{"--model", "opus"}, tail[5:])
	require.JSONEq(t, `{"model":"opus"}`, onlyLaunch(t, rw))

	rw = newUtenaWorld(t, "", "demo")
	runner = newWorld().runner()
	code, _, stderr = runWithUtena(t, rw, runner, &workspace.FakeFiles{}, longLimit, "agent", "run", "-w", "demo", "agent1", "--", "--verbose")
	equal(t, 0, code, stderr)
	tail = runTail(t, paneRun(runner))
	require.Len(t, tail, 6)
	require.True(t, uuidV4.MatchString(tail[4]))
	equal(t, []string{"sh", "demo", "agent1", ""}, tail[:4])
	equal(t, []string{"--verbose"}, tail[5:])
	require.JSONEq(t, `{"args":["--verbose"]}`, onlyLaunch(t, rw))
}

func TestAgentRunClaude_PassThroughKeepsQuotesAndSpacesOutOfTheScript(t *testing.T) {
	t.Parallel()

	rw := newUtenaWorld(t, "", "demo")
	runner := newWorld().runner()
	code, _, stderr := runWithUtena(t, rw, runner, &workspace.FakeFiles{}, longLimit, "agent", "run", "-w", "demo", "agent1", "--", "--append-system-prompt", prompt)
	equal(t, 0, code, stderr)
	run := paneRun(runner)
	equal(t, wantClaudeScript, run[slices.Index(run, "-c")+1])
	tail := runTail(t, run)
	require.Len(t, tail, 7)
	equal(t, []string{"--append-system-prompt", prompt}, tail[5:])
	require.JSONEq(t, mustJSON(t, map[string]any{"args": []string{"--append-system-prompt", prompt}}), onlyLaunch(t, rw))
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	data, err := json.Marshal(v)
	require.NoError(t, err)
	return string(data)
}

func TestAgentRunOpenCode_PassThroughFollowsTheFixedArguments(t *testing.T) {
	t.Parallel()

	rw := newUtenaWorld(t, "", "demo")
	w := newWorld()
	runner := w.runner()
	code, _, stderr := runWithUtena(t, rw, runner, &workspace.FakeFiles{}, longLimit, "agent", "run", "--kind", "opencode", "-w", "demo", "agent1", "reply", "--", "--agent", "plan", "-y")
	equal(t, 0, code, stderr)
	equal(t, []string{"sh", "demo", "agent1", "PORT", "--agent", "plan", "-y"}, withoutPort(t, runTail(t, paneRun(runner))))
	equal(t, []string{"send:reply", "key:enter"}, w.sent())
	require.JSONEq(t, `{"args":["--agent","plan","-y"]}`, onlyLaunch(t, rw))
}

func TestAgentRunOpenCode_ModelBecomesDashMBeforeThePassThrough(t *testing.T) {
	t.Parallel()

	rw := newUtenaWorld(t, "", "demo")
	runner := newWorld().runner()
	code, _, stderr := runWithUtena(t, rw, runner, &workspace.FakeFiles{}, longLimit, "agent", "run", "--kind", "opencode", "-w", "demo", "--model", "local/model", "agent1", "--", "--agent", "plan")
	equal(t, 0, code, stderr)
	equal(t, []string{"sh", "demo", "agent1", "PORT", "-m", "local/model", "--agent", "plan"}, withoutPort(t, runTail(t, paneRun(runner))))
	require.JSONEq(t, `{"model":"local/model","args":["--agent","plan"]}`, onlyLaunch(t, rw))
	for _, text := range runner.Calls() {
		require.NotContains(t, strings.Join(text, " "), "-m local/model opencode")
	}
}

func TestAgentRunOpenCode_AnEmptyModelExitsTwoWithoutCallingRexOrWritingARow(t *testing.T) {
	t.Parallel()

	rw := newUtenaWorld(t, "", "demo")
	runner := newWorld().runner()
	code, stdout, stderr := runWithUtena(t, rw, runner, &workspace.FakeFiles{}, longLimit, "agent", "run", "--kind", "opencode", "-w", "demo", "--model", "", "agent1")
	equal(t, 2, code)
	equal(t, "", stdout)
	require.Contains(t, stderr, "--model must not be empty")
	equal(t, 0, len(runner.Calls()))
	agents, err := rw.client.ListAgents(context.Background(), "demo")
	require.NoError(t, err)
	require.Empty(t, agents)
}

func TestAgentRun_NoOptionsAddsNoArgumentsAndStoresAnEmptyLaunch(t *testing.T) {
	t.Parallel()

	for _, kind := range agentKinds {
		rw := newUtenaWorld(t, "", "demo")
		runner := newWorld().runner()
		code, _, stderr := runWithUtena(t, rw, runner, &workspace.FakeFiles{}, longLimit, "agent", "run", "--kind", kind, "-w", "demo", "agent1")
		equal(t, 0, code, stderr)
		tail := runTail(t, paneRun(runner))
		if kind == "claude" {
			require.Len(t, tail, 5)
			equal(t, []string{"sh", "demo", "agent1", ""}, tail[:4])
			require.True(t, uuidV4.MatchString(tail[4]))
		} else {
			equal(t, []string{"sh", "demo", "agent1", "PORT"}, withoutPort(t, tail))
		}
		require.JSONEq(t, `{}`, onlyLaunch(t, rw), kind)
	}
}

func addAgent(t *testing.T, rw *utenaWorld, name, kind, id, launch string) {
	t.Helper()
	req := api.CreateAgentRequest{Name: name, Kind: kind, Launch: json.RawMessage(launch)}
	if id != "" {
		req.ConversationID = &id
	}
	_, err := rw.client.AddAgent(context.Background(), "demo", req)
	require.NoError(t, err)
}

func TestWorkspaceStart_ResumeAppliesTheSavedLaunchOptions(t *testing.T) {
	t.Parallel()

	rw := newUtenaWorld(t, "", "demo")
	addAgent(t, rw, "c1", "claude", claudeID, `{"model":"opus","args":["--verbose"]}`)
	addAgent(t, rw, "k1", "opencode", "", `{"model":"p/m","args":["-y"]}`)
	w, _ := startWorld(nil)
	runner := w.runner()
	code, _, stderr := runWithUtena(t, rw, runner, &workspace.FakeFiles{}, longLimit, "workspace", "start", "demo")
	equal(t, 0, code, stderr)

	runs := resumeRuns(runner)
	require.Len(t, runs, 2)
	equal(t, []string{wantClaudeResume, "sh", "demo", "c1", claudeID, "--model", "opus", "--verbose"}, runs[0][len(runs[0])-8:])
	equal(t, wantOpenCodeScript, runs[1][slices.Index(runs[1], "-c")+1])
	equal(t, []string{"sh", "demo", "k1", "PORT", "--continue", "-m", "p/m", "-y"}, withoutPort(t, runTail(t, runs[1])))
}

func TestWorkspaceStart_AnUnreadableLaunchFailsOnlyThatAgent(t *testing.T) {
	t.Parallel()

	rw := newUtenaWorld(t, "", "demo")
	addAgent(t, rw, "c1", "claude", claudeID, `{"model":1}`)
	addAgent(t, rw, "k1", "opencode", "", `{}`)
	w, _ := startWorld(nil)
	runner := w.runner()
	code, _, stderr := runWithUtena(t, rw, runner, &workspace.FakeFiles{}, longLimit, "workspace", "start", "demo")
	equal(t, 4, code)
	require.True(t, strings.HasPrefix(stderr, "utena: resume c1: launch: "), stderr)
	runs := resumeRuns(runner)
	require.Len(t, runs, 1)
	equal(t, []string{"sh", "demo", "k1", "PORT", "--continue"}, withoutPort(t, runTail(t, runs[0])))

	rw = newUtenaWorld(t, "", "demo")
	addAgent(t, rw, "k1", "opencode", "", `{"args":["--port=1"]}`)
	w, _ = startWorld(nil)
	runner = w.runner()
	code, _, stderr = runWithUtena(t, rw, runner, &workspace.FakeFiles{}, longLimit, "workspace", "start", "demo")
	equal(t, 4, code)
	require.Contains(t, stderr, "resume k1: --port is set by utena and can't be passed to kind opencode")
	require.Empty(t, resumeRuns(runner))
}
