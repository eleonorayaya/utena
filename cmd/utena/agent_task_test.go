package main

import (
	"context"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/rex"
	"github.com/eleonorayaya/utena/internal/workspace"
)

// taskWorld is a utena server with the workspace demo, which holds goal ut-1.
func taskWorld(t *testing.T) *projectWorld {
	t.Helper()
	p := newProjectWorld(t, "host-a")
	p.add("host-a", "alpha")
	_, err := p.client.AddWorkspace(context.Background(), "demo", "host-a")
	require.NoError(t, err)
	p.give("demo", "ut-1", "alpha")
	return p
}

func TestAgentNewTask_StartsTheAgentAndAssignsTheTask(t *testing.T) {
	t.Parallel()
	p := taskWorld(t)
	p.shim.ReplyFor("show", list(taskWith("ut-1.2", "open", "", dep("ut-1", "parent-child", "open"))), "", 0)
	p.shim.ReplyFor("update", "", "", 0)
	runner := newWorld().runner()

	code, stdout, stderr := runWithUtena(t, p.utenaWorld, runner, &workspace.FakeFiles{}, longLimit, "agent", "new", "--no-wait", "--task", "ut-1.2", "demo.impl", "go")

	equal(t, 0, code, stderr)
	assert.Equal(t, "impl\n", stdout)
	assert.Equal(t, [][]string{
		p.call("owner", "show", "ut-1.2", "--json", "--readonly"),
		p.call("demo.impl", "update", "ut-1.2", "--claim"),
	}, p.args())
	assert.Equal(t, []string{"impl"}, agentNames(t, p))
}

func TestAgentNew_RenamesTheTabToTheAgentName(t *testing.T) {
	t.Parallel()
	p := taskWorld(t)
	w := newWorld()
	runner := w.runner()

	code, _, stderr := runWithUtena(t, p.utenaWorld, runner, &workspace.FakeFiles{}, longLimit, "agent", "new", "--no-wait", "demo.impl", "go")

	equal(t, 0, code, stderr)
	assert.Contains(t, w.operations(), "rename:window:w=impl")
	calls := callsOf(runner, "window")
	require.Len(t, calls, 1)
	assert.Equal(t, []string{"window", "rename", "-s", "demo", "window:w", "impl"}, calls[0][len(calls[0])-6:])
}

// The assignment happens before the pane is started, so the prompt typed at launch finds the task.
func TestAgentNewTask_TheTaskIsAssignedBeforeThePromptIsTyped(t *testing.T) {
	t.Parallel()
	p := taskWorld(t)
	p.shim.ReplyFor("show", list(taskWith("ut-1.2", "open", "", dep("ut-1", "parent-child", "open"))), "", 0)
	p.shim.ReplyFor("update", "", "", 0)
	runner := newWorld().runner()
	var claimedAtLaunch int
	inner := runner.OnRun
	runner.OnRun = func(args []string) ([]byte, error) {
		if !slices.Contains(args, "--wait") && slices.Contains(args, "-c") && claimedAtLaunch == 0 {
			claimedAtLaunch = len(p.args())
		}
		return inner(args)
	}

	code, _, stderr := runWithUtena(t, p.utenaWorld, runner, &workspace.FakeFiles{}, longLimit, "agent", "new", "--no-wait", "--task", "ut-1.2", "demo.impl", "go")

	equal(t, 0, code, stderr)
	assert.Equal(t, 2, claimedAtLaunch, "the claim is written before the pane run")
}

func TestAgentNewTask_ARefusedAssignFailsLikeWorkAssignAndLeavesTheAgentRunning(t *testing.T) {
	t.Parallel()
	p := taskWorld(t)
	p.shim.ReplyFor("show", list(taskWith("ut-1.2", "open", "", dep("ut-1.1", "blocks", "open"), dep("ut-1", "parent-child", "open"))), "", 0)
	runner := newWorld().runner()

	code, stdout, stderr := runWithUtena(t, p.utenaWorld, runner, &workspace.FakeFiles{}, longLimit, "agent", "new", "--no-wait", "--task", "ut-1.2", "demo.impl")

	assert.Equal(t, 1, code, stderr)
	assert.Equal(t, "impl\n", stdout)
	assert.Contains(t, stderr, "utena: work assign: ")
	assert.Contains(t, stderr, "ut-1.2 is not ready: it waits for ut-1.1 (open)")
	assert.Equal(t, []string{"impl"}, agentNames(t, p), "the agent row stays")
	assert.NotNil(t, rawPaneRun(runner), "the agent was started")
	assert.Empty(t, p.writes())
}

// A pane that fails to start after a successful assign leaves nothing behind: the task is released
// (through the same path agent rm uses) and the row is forgotten.
func TestAgentNewTask_APaneThatFailsToStartReleasesTheTask(t *testing.T) {
	t.Parallel()
	p := taskWorld(t)
	p.shim.ReplyFor("show", list(taskWith("ut-1.2", "open", "", dep("ut-1", "parent-child", "open"))), "", 0)
	p.shim.ReplyFor("update", "", "", 0)
	p.shim.ReplyFor("list", briefList(heldItem("ut-1.2", "demo.impl")), "", 0)
	runner := newWorld().runner()
	inner := runner.OnRun
	runner.OnRun = func(args []string) ([]byte, error) {
		if cmd, _ := commandOf(args); cmd == "run" && !slices.Contains(args, "--wait") {
			return nil, &rex.ExitError{Status: 5, Stderr: "boom\n"}
		}
		return inner(args)
	}

	code, _, stderr := runWithUtena(t, p.utenaWorld, runner, &workspace.FakeFiles{}, longLimit, "agent", "new", "--no-wait", "--task", "ut-1.2", "demo.impl", "go")

	assert.Equal(t, 4, code, stderr)
	assert.Contains(t, p.args(), p.call("demo.impl", "update", "ut-1.2", "--claim"), "the task was assigned")
	assert.Contains(t, p.args(), p.call("demo.impl", "unclaim", "ut-1.2"), "and released again")
	assert.Empty(t, agentNames(t, p), "the row is forgotten")
}

func TestAgentNewTask_FlagParsing(t *testing.T) {
	t.Parallel()
	p := taskWorld(t)
	runner := newWorld().runner()

	code, _, stderr := runWithUtena(t, p.utenaWorld, runner, &workspace.FakeFiles{}, longLimit, "agent", "new", "--no-wait", "--task", "not an id", "demo.impl")
	assert.NotEqual(t, 0, code)
	assert.Contains(t, stderr, "--task")
	code, _, _ = runWithUtena(t, p.utenaWorld, runner, &workspace.FakeFiles{}, longLimit, "agent", "new", "--no-wait", "--task", "", "demo.impl")
	assert.NotEqual(t, 0, code)
	code, _, stderr = runWithUtena(t, p.utenaWorld, runner, &workspace.FakeFiles{}, longLimit, "agent", "new", "--no-wait", "--task")
	assert.NotEqual(t, 0, code, stderr)
	assert.Empty(t, agentNames(t, p), "a bad flag starts nothing")
	assert.Empty(t, runner.Calls())
}

func agentNames(t *testing.T, p *projectWorld) []string {
	t.Helper()
	agents, err := p.client.ListAgents(context.Background(), "demo")
	require.NoError(t, err)
	names := []string{}
	for _, a := range agents {
		names = append(names, a.Name)
	}
	return names
}
