package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/testsupport"
	"github.com/eleonorayaya/utena/internal/workspace"
)

func dep(id, kind, status string) string {
	return fmt.Sprintf("{\"id\":%q,\"dependency_type\":%q,\"status\":%q}", id, kind, status)
}

func taskWith(id, status, assignee string, deps ...string) string {
	s := fmt.Sprintf("{\"id\":%q,\"title\":\"T\",\"status\":%q,\"issue_type\":\"task\",\"labels\":[\"project:alpha\"],\"dependencies\":[%s]", id, status, strings.Join(deps, ","))
	if assignee != "" {
		s += fmt.Sprintf(",\"assignee\":%q", assignee)
	}
	return s + "}"
}

func (p *projectWorld) team(tags ...string) {
	p.t.Helper()
	ctx := context.Background()
	p.add("host-a", "alpha")
	p.add("host-a", "beta")
	for _, ws := range []string{"ws", "other"} {
		_, err := p.client.AddWorkspace(ctx, ws, "host-a")
		require.NoError(p.t, err)
	}
	_, err := p.client.AddAgent(ctx, "ws", api.CreateAgentRequest{Name: "impl", Kind: "claude", Tags: tags})
	require.NoError(p.t, err)
	_, err = p.client.AddAgent(ctx, "other", api.CreateAgentRequest{Name: "x", Kind: "claude", Tags: tags})
	require.NoError(p.t, err)
}

func (p *projectWorld) give(ws, goal, project string) {
	p.t.Helper()
	require.NoError(p.t, p.client.AssignGoal(context.Background(), ws, goal, project))
}

func (p *projectWorld) held(ws string) []api.Goal {
	p.t.Helper()
	goals, err := p.client.ListGoals(context.Background(), ws)
	require.NoError(p.t, err)
	return goals
}

func (p *projectWorld) noCalls() {
	p.t.Helper()
	assert.Empty(p.t, p.args())
}

func TestWorkCaller_BothVariablesThenOwner(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		env   map[string]string
		flags []string
		actor string
	}{
		"nothing":        {nil, nil, "owner"},
		"both variables": {map[string]string{"UTENA_WORKSPACE": "ws", "UTENA_AGENT": "impl"}, nil, "ws.impl"},
		"both empty":     {map[string]string{"UTENA_WORKSPACE": "", "UTENA_AGENT": ""}, nil, "owner"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := newProjectWorld(t, "host-a")
			p.withAgent("ws", "impl")
			p.env = withEnv(p.env, tc.env)
			p.shim.Reply("[]", "", 0)

			code, _, stderr := p.run(append([]string{"work", "ls", "--mine"}, tc.flags...)...)

			assert.Equal(t, 0, code, stderr)
			assert.Equal(t, [][]string{p.call(tc.actor, "list", "--json", "--limit", "100", "--assignee", tc.actor, "--readonly")}, p.args())
		})
	}
}

func TestWorkCaller_AVariableAloneNeverFallsBackToTheOwner(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		env   map[string]string
		flags []string
	}{
		"workspace alone":         {map[string]string{"UTENA_WORKSPACE": "ws"}, nil},
		"agent alone":             {map[string]string{"UTENA_AGENT": "impl"}, nil},
		"workspace and empty":     {map[string]string{"UTENA_WORKSPACE": "ws", "UTENA_AGENT": ""}, nil},
		"empty and agent":         {map[string]string{"UTENA_WORKSPACE": "", "UTENA_AGENT": "impl"}, nil},
		"one flag with the pair":  {map[string]string{"UTENA_WORKSPACE": "ws", "UTENA_AGENT": "impl"}, []string{"-w", "ws"}},
		"the other flag likewise": {map[string]string{"UTENA_WORKSPACE": "ws", "UTENA_AGENT": "impl"}, []string{"--as", "impl"}},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := newProjectWorld(t, "host-a")
			p.withAgent("ws", "impl")
			p.env = withEnv(p.env, tc.env)

			code, stdout, stderr := p.run(append([]string{"work", "ls"}, tc.flags...)...)

			assert.Equal(t, 2, code, stderr)
			assert.Empty(t, stdout)
			assert.Contains(t, stderr, "go together")
			p.noCalls()
		})
	}
}

func TestWorkCaller_AVariablePairIsPatternAndUtenaServerChecked(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		env  map[string]string
		code int
		msg  string
	}{
		"bad workspace":      {map[string]string{"UTENA_WORKSPACE": "Bad Ws", "UTENA_AGENT": "impl"}, 2, "UTENA_WORKSPACE"},
		"bad agent":          {map[string]string{"UTENA_WORKSPACE": "ws", "UTENA_AGENT": "Impl"}, 2, "UTENA_AGENT"},
		"agent not recorded": {map[string]string{"UTENA_WORKSPACE": "ws", "UTENA_AGENT": "ghost"}, 3, "agent ghost is not in workspace ws on the utena server"},
		"workspace unknown":  {map[string]string{"UTENA_WORKSPACE": "nows", "UTENA_AGENT": "impl"}, 3, "agent impl is not in workspace nows on the utena server"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := newProjectWorld(t, "host-a")
			p.withAgent("ws", "impl")
			p.env = withEnv(p.env, tc.env)

			code, stdout, stderr := p.run("work", "ls")

			assert.Equal(t, tc.code, code, stderr)
			assert.Empty(t, stdout)
			assert.Contains(t, stderr, tc.msg)
			p.noCalls()
		})
	}
}

func TestWorkAssign_AGoalRecordsItForTheWorkspace(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.team()
	p.shim.ReplyFor("show", list(goalJSON("ut-1", "project:alpha")), "", 0)

	code, stdout, stderr := p.run("work", "assign", "ut-1", "-w", "ws")

	assert.Equal(t, 0, code, stderr)
	assert.Empty(t, stdout)
	assert.Equal(t, [][]string{p.call("owner", "show", "ut-1", "--json", "--readonly")}, p.args())
	assert.Equal(t, []api.Goal{{ID: "ut-1", Project: "alpha"}}, p.held("ws"))
}

func TestWorkAssign_AGoalIsRefusedWithNothingRecorded(t *testing.T) {
	t.Parallel()
	closedGoal := "{\"id\":\"ut-1\",\"title\":\"P\",\"status\":\"closed\",\"issue_type\":\"epic\",\"labels\":[\"project:alpha\"]}"
	tests := map[string]struct {
		show string
		msg  string
	}{
		"a task and no agent name": {list(taskWith("ut-1", "open", "")), "is a task, not a goal"},
		"a goal with a parent":     {list(item("ut-1", "P", "epic", "open", "", "ut-0", "project:alpha")), "is inside ut-0"},
		"a closed goal":            {list(closedGoal), "is closed"},
		"no project label":         {list(goalJSON("ut-1")), "has no project label"},
		"two project labels":       {list(goalJSON("ut-1", "project:alpha", "project:beta")), "has more than one project label"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := newProjectWorld(t, "host-a")
			p.team()
			p.shim.ReplyFor("show", tc.show, "", 0)

			code, stdout, stderr := p.run("work", "assign", "ut-1", "-w", "ws")

			assert.Equal(t, 1, code, stderr)
			assert.Empty(t, stdout)
			assert.Contains(t, stderr, tc.msg)
			assert.Empty(t, p.held("ws"))
			assert.Empty(t, p.writes())
		})
	}
}

func TestWorkAssign_RecordRefusals(t *testing.T) {
	t.Parallel()
	t.Run("held by another workspace", func(t *testing.T) {
		t.Parallel()
		p := newProjectWorld(t, "host-a")
		p.team()
		p.give("other", "ut-1", "alpha")
		p.shim.ReplyFor("show", list(goalJSON("ut-1", "project:alpha")), "", 0)

		code, _, stderr := p.run("work", "assign", "ut-1", "-w", "ws")

		assert.Equal(t, 1, code, stderr)
		assert.Contains(t, stderr, "goal ut-1 is held by workspace other")
		assert.Empty(t, p.held("ws"))
	})
	t.Run("an unknown workspace", func(t *testing.T) {
		t.Parallel()
		p := newProjectWorld(t, "host-a")
		p.team()

		code, _, stderr := p.run("work", "assign", "ut-1", "-w", "nows")

		assert.Equal(t, 3, code, stderr)
		p.noCalls()
	})
	t.Run("a label that names no project of the host", func(t *testing.T) {
		t.Parallel()
		p := newProjectWorld(t, "host-a")
		p.team()
		p.shim.ReplyFor("show", list(goalJSON("ut-1", "project:ghost")), "", 0)

		code, _, stderr := p.run("work", "assign", "ut-1", "-w", "ws")

		assert.Equal(t, 3, code, stderr)
		assert.Empty(t, p.held("ws"))
	})
	t.Run("an unknown goal", func(t *testing.T) {
		t.Parallel()
		p := newProjectWorld(t, "host-a")
		p.team()
		p.shim.ReplyFor("show", "", "Error: resolving \"ut-nope\": no issue found matching \"ut-nope\"", 1)

		code, _, _ := p.run("work", "assign", "ut-nope", "-w", "ws")

		assert.Equal(t, 3, code)
	})
	t.Run("no utena server configured", func(t *testing.T) {
		t.Parallel()
		p := newProjectWorld(t, "host-a")
		p.client = api.NewUnsetClient(api.ErrNoServer)

		code, _, stderr := p.run("work", "assign", "ut-1", "-w", "ws")

		assert.Equal(t, 2, code, stderr)
		p.noCalls()
	})
}

func TestWorkAssign_UsageErrorsMakeNoCall(t *testing.T) {
	t.Parallel()
	tests := map[string][]string{
		"no workspace":               {"work", "assign", "ut-1"},
		"a bad workspace":            {"work", "assign", "ut-1", "-w", "W S"},
		"a bad id":                   {"work", "assign", "bad id", "-w", "ws"},
		"a bad name":                 {"work", "assign", "ut-1", "Bad", "-w", "ws"},
		"no id":                      {"work", "assign", "-w", "ws"},
		"three operands":             {"work", "assign", "ut-1", "impl", "x", "-w", "ws"},
		"both":                       {"work", "assign", "ut-1.2", "--to", "bob", "-w", "ws"},
		"a bad person":               {"work", "assign", "ut-1.2", "--to", "-bob"},
		"an empty person":            {"work", "assign", "ut-1.2", "--to", ""},
		"a person and an agent name": {"work", "assign", "ut-1.2", "impl", "--to", "bob"},
	}
	for name, args := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := newProjectWorld(t, "host-a")
			p.team()

			code, stdout, _ := p.runTable(args...)

			assert.Equal(t, 2, code)
			assert.Empty(t, stdout)
			p.noCalls()
		})
	}
}

func TestWorkAssign_ATaskIsClaimedAsTheAgent(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.team()
	p.give("ws", "ut-1", "alpha")
	p.shim.ReplyFor("show", list(taskWith("ut-1.2", "open", "", dep("ut-1.1", "blocks", "closed"), dep("ut-1", "parent-child", "open"))), "", 0)
	p.shim.ReplyFor("update", "", "", 0)

	code, stdout, stderr := p.run("work", "assign", "ut-1.2", "impl", "-w", "ws")

	assert.Equal(t, 0, code, stderr)
	assert.Empty(t, stdout)
	assert.Equal(t, [][]string{
		p.call("owner", "show", "ut-1.2", "--json", "--readonly"),
		p.call("ws.impl", "update", "ut-1.2", "--claim"),
	}, p.args())
}

func TestWorkAssign_ATaskIsClaimedAsThePersonNamed(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		to, actor string
	}{
		"a name":    {"bob", "person:bob"},
		"me":        {"me", "owner"},
		"the owner": {"owner", "owner"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := newProjectWorld(t, "host-a")
			p.know("bob")
			p.shim.ReplyFor("show", list(taskWith("ut-1.2", "open", "", dep("ut-1", "parent-child", "open"))), "", 0)
			p.shim.ReplyFor("update", "", "", 0)

			code, stdout, stderr := p.run("work", "assign", "ut-1.2", "--to", tc.to)

			assert.Equal(t, 0, code, stderr)
			assert.Empty(t, stdout)
			assert.Equal(t, [][]string{
				p.call("owner", "show", "ut-1.2", "--json", "--readonly"),
				p.call(tc.actor, "update", "ut-1.2", "--claim"),
			}, p.args())
		})
	}
}

func TestWorkAssign_AGoalOrABlockedTaskIsRefusedForAPersonWithNoClaim(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		show string
		msg  string
	}{
		"a goal":        {list(item("ut-1", "A goal", "epic", "open", "", "", "project:alpha")), "ut-1.2 is not ready: it is a goal, not a task"},
		"a blocked one": {list(taskWith("ut-1.2", "open", "", dep("ut-1.1", "blocks", "open"))), "ut-1.2 is not ready: it waits for ut-1.1 (open)"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := newProjectWorld(t, "host-a")
			p.know("bob")
			p.shim.ReplyFor("show", tc.show, "", 0)

			code, stdout, stderr := p.run("work", "assign", "ut-1.2", "--to", "bob")

			assert.Equal(t, 1, code)
			assert.Empty(t, stdout)
			assert.Contains(t, stderr, tc.msg)
			assert.Equal(t, [][]string{p.call("owner", "show", "ut-1.2", "--json", "--readonly")}, p.args())
		})
	}
}

func TestWorkAssign_ATaskIsRefusedWithNoClaim(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		id   string
		show string
		name string
		code int
		msg  string
		bd   int
	}{
		"blocked by an open task":       {"ut-1.2", list(taskWith("ut-1.2", "open", "", dep("ut-1.1", "blocks", "open"))), "impl", 1, "ut-1.2 is not ready: it waits for ut-1.1 (open)", 1},
		"blocked by a task in progress": {"ut-1.2", list(taskWith("ut-1.2", "open", "", dep("ut-1.1", "blocks", "in_progress"))), "impl", 1, "it waits for ut-1.1 (in_progress)", 1},
		"not open":                      {"ut-1.2", list(taskWith("ut-1.2", "in_progress", "ws.other")), "impl", 1, "its status is in_progress", 1},
		"an agent that is not recorded": {"ut-1.2", list(taskWith("ut-1.2", "open", "")), "ghost", 3, "agent ghost is not in workspace ws on the utena server", 0},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := newProjectWorld(t, "host-a")
			p.team()
			p.give("ws", "ut-1", "alpha")
			p.shim.ReplyFor("show", tc.show, "", 0)

			code, stdout, stderr := p.run("work", "assign", tc.id, tc.name, "-w", "ws")

			assert.Equal(t, tc.code, code, stderr)
			assert.Empty(t, stdout)
			assert.Contains(t, stderr, tc.msg)
			assert.Len(t, p.args(), tc.bd)
			assert.Empty(t, p.writes())
		})
	}
}

func TestWorkAssign_ATaskOutsideTheWorkspacesGoalsIsClaimedAsThatAgent(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		id   string
		give bool
	}{
		"a goal of another workspace": {"ut-2.1", true},
		"a similar looking prefix":    {"ut-10.1", true},
		"a workspace with no goals":   {"ut-3.1", false},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := newProjectWorld(t, "host-a")
			p.team()
			if tc.give {
				p.give("ws", "ut-1", "alpha")
			}
			p.shim.ReplyFor("show", list(taskWith(tc.id, "open", "")), "", 0)
			p.shim.ReplyFor("update", "", "", 0)

			code, stdout, stderr := p.run("work", "assign", tc.id, "impl", "-w", "ws")

			assert.Equal(t, 0, code, stderr)
			assert.Empty(t, stdout)
			assert.Equal(t, [][]string{
				p.call("owner", "show", tc.id, "--json", "--readonly"),
				p.call("ws.impl", "update", tc.id, "--claim"),
			}, p.args())
		})
	}
}

func TestWorkAssign_ATaskOutsideTheWorkspacesGoalsStillNeedsAnExistingAgentAndToBeReady(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.team()
	p.shim.ReplyFor("show", list(taskWith("ut-2.1", "open", "", dep("ut-2.0", "blocks", "open"))), "", 0)

	code, _, stderr := p.run("work", "assign", "ut-2.1", "ghost", "-w", "ws")
	assert.Equal(t, 3, code, stderr)
	assert.Contains(t, stderr, "agent ghost is not in workspace ws on the utena server")
	assert.Empty(t, p.args())

	code, _, stderr = p.run("work", "assign", "ut-2.1", "impl", "-w", "ws")
	assert.Equal(t, 1, code, stderr)
	assert.Contains(t, stderr, "ut-2.1 is not ready: it waits for ut-2.0 (open)")
	assert.Empty(t, p.writes())
}

func TestWorkAssign_ATaskAlreadyHeldBySomeoneElseIsRefusedByBd(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.team()
	p.give("ws", "ut-1", "alpha")
	p.shim.ReplyFor("show", list(taskWith("ut-1.2", "open", "")), "", 0)
	p.shim.ReplyFor("update", "", "Error updating ut-1.2: issue already claimed by ws.other", 1)

	code, _, stderr := p.run("work", "assign", "ut-1.2", "impl", "-w", "ws")

	assert.Equal(t, 1, code, stderr)
	assert.Contains(t, stderr, "already claimed by ws.other")
	assert.Equal(t, [][]string{p.call("ws.impl", "update", "ut-1.2", "--claim")}, p.writes())
}

func TestWorkTake_WithAnIdClaimsAReadyTaskInScope(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.team("role:impl")
	p.give("ws", "ut-1", "alpha")
	p.shim.ReplyFor("show", list(taskWith("ut-1.2", "open", "", dep("ut-1.1", "blocks", "closed"), dep("ut-1", "parent-child", "open"))), "", 0)
	p.shim.ReplyFor("update", "", "", 0)

	code, stdout, stderr := p.runAs("ws", "impl", "work", "take", "ut-1.2")

	assert.Equal(t, 0, code, stderr)
	assert.Equal(t, "ut-1.2\tT\n", stdout)
	assert.Equal(t, [][]string{
		p.call("ws.impl", "show", "ut-1.2", "--json", "--readonly"),
		p.call("ws.impl", "update", "ut-1.2", "--claim"),
	}, p.args())
}

func TestWorkTake_WithAnIdTheCallerCanComeFromTheEnvironment(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.team("role:impl")
	p.give("ws", "ut-1", "alpha")
	p.env = withEnv(p.env, map[string]string{"UTENA_WORKSPACE": "ws", "UTENA_AGENT": "impl"})
	p.shim.ReplyFor("show", list(taskWith("ut-1.2", "open", "")), "", 0)

	code, _, stderr := p.run("work", "take", "ut-1.2")

	assert.Equal(t, 0, code, stderr)
	assert.Equal(t, p.call("ws.impl", "update", "ut-1.2", "--claim"), p.args()[1])
}

func TestWorkTake_WithAnIdRefusals(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		id   string
		show string
		msg  string
		bd   int
	}{
		"out of scope":               {"ut-2.1", list(taskWith("ut-2.1", "open", "")), "ut-2.1 is not in a goal given to workspace ws", 1},
		"a similar looking prefix":   {"ut-10.1", list(taskWith("ut-10.1", "open", "")), "is not in a goal given to workspace ws", 1},
		"blocked by an open task":    {"ut-1.2", list(taskWith("ut-1.2", "open", "", dep("ut-1.1", "blocks", "open"))), "ut-1.2 is not ready: it waits for ut-1.1 (open)", 1},
		"blocked by one in progress": {"ut-1.2", list(taskWith("ut-1.2", "open", "", dep("ut-1.1", "blocks", "in_progress"))), "it waits for ut-1.1 (in_progress)", 1},
		"not open":                   {"ut-1.2", list(taskWith("ut-1.2", "closed", "")), "its status is closed", 1},
		"held by another":            {"ut-1.2", list(taskWith("ut-1.2", "in_progress", "other.x")), "its status is in_progress", 1},
		"a goal id":                  {"ut-1", list(goalJSON("ut-1", "project:alpha")), "ut-1 is not ready: it is a goal, not a task", 1},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := newProjectWorld(t, "host-a")
			p.team("role:impl")
			p.give("ws", "ut-1", "alpha")
			p.shim.ReplyFor("show", tc.show, "", 0)

			code, stdout, stderr := p.runAs("ws", "impl", "work", "take", tc.id)

			assert.Equal(t, 1, code, stderr)
			assert.Empty(t, stdout)
			assert.Contains(t, stderr, tc.msg)
			assert.Len(t, p.args(), tc.bd)
			assert.Empty(t, p.writes())
		})
	}
}

func TestWorkTake_TheHolderOfATaskInAnUngivenGoalTakesItAgain(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.team("role:impl")
	p.give("ws", "ut-1", "alpha")
	p.shim.ReplyFor("show", list(taskWith("ut-2.1", "in_progress", "ws.impl")), "", 0)
	p.shim.ReplyFor("update", "", "", 0)

	code, stdout, stderr := p.runAs("ws", "impl", "work", "take", "ut-2.1")

	assert.Equal(t, 0, code, stderr)
	assert.Equal(t, "ut-2.1\tT\n", stdout)
}

func TestWorkTake_ATaskUnderAGoalThatWaitsIsNotReadyUntilTheAwaitedItemCloses(t *testing.T) {
	t.Parallel()
	for status, want := range map[string]int{"open": 1, "closed": 0} {
		p := newProjectWorld(t, "host-a")
		p.team("role:impl")
		p.give("ws", "ut-1", "alpha")
		p.shim.ReplyWhen([]string{"show", "ut-1.2"}, list(item("ut-1.2", "T", "task", "open", "", "ut-1", "project:alpha")), "", 0)
		p.shim.ReplyWhen([]string{"show", "ut-1"}, `[{"id":"ut-1","title":"G","status":"open","issue_type":"epic","dependencies":[{"depends_on_id":"ut-0","type":"blocks","status":"`+status+`"}]}]`, "", 0)
		p.shim.ReplyFor("update", "", "", 0)

		code, _, stderr := p.runAs("ws", "impl", "work", "take", "ut-1.2")

		assert.Equal(t, want, code, status+": "+stderr)
		if want == 1 {
			assert.Contains(t, stderr, "its goal ut-1 waits for ut-0 (open)")
			assert.Empty(t, p.writes())
		} else {
			assert.Len(t, p.writes(), 1)
		}
	}
}

func TestWorkTake_ATaskTheCallerAlreadyHoldsSucceeds(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.team("role:impl")
	p.give("ws", "ut-1", "alpha")
	p.shim.ReplyFor("show", list(taskWith("ut-1.2", "in_progress", "ws.impl")), "", 0)
	p.shim.ReplyFor("update", "", "", 0)

	code, stdout, stderr := p.runAs("ws", "impl", "work", "take", "ut-1.2")

	assert.Equal(t, 0, code, stderr)
	assert.Equal(t, "ut-1.2\tT\n", stdout)
	assert.Equal(t, [][]string{p.call("ws.impl", "update", "ut-1.2", "--claim")}, p.writes())
}

func TestWorkTake_TheOwnerTakesAnyReadyIdWithoutScope(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.team()
	p.shim.ReplyFor("show", list(taskWith("ut-9.3", "open", "", dep("ut-9.2", "blocks", "closed"))), "", 0)
	p.shim.ReplyFor("update", "", "", 0)

	code, stdout, stderr := p.run("work", "take", "ut-9.3")

	assert.Equal(t, 0, code, stderr)
	assert.Equal(t, "ut-9.3\tT\n", stdout)
	assert.Equal(t, [][]string{
		p.call("owner", "show", "ut-9.3", "--json", "--readonly"),
		p.call("owner", "update", "ut-9.3", "--claim"),
	}, p.args())
}

func TestWorkTake_ATaglessAgentCanStillTakeAnId(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.team()
	p.give("ws", "ut-1", "alpha")
	p.shim.ReplyFor("show", list(taskWith("ut-1.2", "open", "")), "", 0)

	code, _, stderr := p.runAs("ws", "impl", "work", "take", "ut-1.2")

	assert.Equal(t, 0, code, stderr)
	assert.Equal(t, p.call("ws.impl", "update", "ut-1.2", "--claim"), p.args()[1])
}

func TestWorkTake_WithoutAnIdClaimsPerGoalInOrderWithTheAgentsTags(t *testing.T) {
	t.Parallel()
	claimed := list(taskWith("ut-2.1", "in_progress", "ws.impl"))
	tests := map[string]struct {
		first   string
		second  string
		calls   []string
		wantOut string
		stderr  string
	}{
		"the first goal has one":  {claimed, "[]", []string{"ut-1"}, "ut-2.1\tT\n", ""},
		"only the second has one": {"[]", claimed, []string{"ut-1", "ut-2"}, "ut-2.1\tT\n", ""},
		"neither has one":         {"[]", "[]", []string{"ut-1", "ut-2"}, "", "utena: work take: nothing ready\n"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := newProjectWorld(t, "host-a")
			p.team("slow", "role:impl")
			p.give("ws", "ut-2", "alpha")
			p.give("ws", "ut-1", "beta")
			p.shim.ReplyWhen([]string{"ready", "--parent", "ut-1"}, tc.first, "", 0)
			p.shim.ReplyWhen([]string{"ready", "--parent", "ut-2"}, tc.second, "", 0)

			code, stdout, stderr := p.runAs("ws", "impl", "work", "take")

			assert.Equal(t, 0, code, stderr)
			assert.Equal(t, tc.wantOut, stdout)
			assert.Equal(t, tc.stderr, stderr)
			var want [][]string
			for _, goal := range tc.calls {
				want = append(want, p.call("ws.impl", "ready", "--parent", goal, "-t", "task", "-l", "role:impl", "-l", "slow", "--claim", "--json", "--limit", "1"))
			}
			assert.Equal(t, want, p.args())
		})
	}
}

func TestWorkTake_WithoutAnIdRefusals(t *testing.T) {
	t.Parallel()
	t.Run("no goals", func(t *testing.T) {
		t.Parallel()
		p := newProjectWorld(t, "host-a")
		p.team("role:impl")

		code, stdout, stderr := p.runAs("ws", "impl", "work", "take")

		assert.Equal(t, 0, code, stderr)
		assert.Empty(t, stdout)
		assert.Equal(t, "utena: work take: nothing ready\n", stderr)
		p.noCalls()
	})
	t.Run("an agent with no tags", func(t *testing.T) {
		t.Parallel()
		p := newProjectWorld(t, "host-a")
		p.team()
		p.give("ws", "ut-1", "alpha")

		code, stdout, stderr := p.runAs("ws", "impl", "work", "take")

		assert.Equal(t, 2, code, stderr)
		assert.Empty(t, stdout)
		assert.Contains(t, stderr, "this agent has no tags; give it --tag at agent new, or pass an ID")
		p.noCalls()
	})
	t.Run("the owner", func(t *testing.T) {
		t.Parallel()
		p := newProjectWorld(t, "host-a")
		p.team("role:impl")
		p.give("ws", "ut-1", "alpha")

		code, stdout, stderr := p.run("work", "take")

		assert.Equal(t, 2, code, stderr)
		assert.Empty(t, stdout)
		p.noCalls()
	})
	t.Run("two ids", func(t *testing.T) {
		t.Parallel()
		p := newProjectWorld(t, "host-a")

		code, _, _ := p.run("work", "take", "a", "b")

		assert.Equal(t, 2, code)
		p.noCalls()
	})
}

func TestWorkRelease_ATaskIsUnclaimedAsTheCaller(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.team("role:impl")
	p.shim.ReplyFor("show", list(taskWith("ut-1.2", "in_progress", "ws.impl")), "", 0)
	p.shim.ReplyFor("unclaim", "", "", 0)

	code, stdout, stderr := p.runAs("ws", "impl", "work", "release", "ut-1.2")

	assert.Equal(t, 0, code, stderr)
	assert.Empty(t, stdout)
	assert.Equal(t, [][]string{
		p.call("ws.impl", "show", "ut-1.2", "--json", "--readonly"),
		p.call("ws.impl", "unclaim", "ut-1.2"),
	}, p.args())
}

func TestWorkRelease_BdRefusalsOfATaskPassThrough(t *testing.T) {
	t.Parallel()
	held := "issue claimed by a different actor: ut-1.2 is held by ws.impl; coordinate with the holder"
	tests := map[string]string{
		"a non-holder": held,
		"an unheld":    "issue ut-1.2 is not assigned",
	}
	for name, msg := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := newProjectWorld(t, "host-a")
			p.shim.ReplyFor("show", list(taskWith("ut-1.2", "in_progress", "owner")), "", 0)
			p.shim.ReplyFor("unclaim", "", msg, 1)

			code, stdout, stderr := p.run("work", "release", "ut-1.2")

			assert.Equal(t, 1, code, stderr)
			assert.Empty(t, stdout)
			assert.Contains(t, stderr, msg)
		})
	}
}

func TestWorkRelease_AGoalWithNoTaskInProgressIsGivenBack(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.team()
	p.give("ws", "ut-pj", "alpha")
	p.shim.ReplyFor("show", list(goalJSON("ut-pj", "project:alpha")), "", 0)
	p.shim.ReplyFor("list", list(taskWith("ut-pjx.1", "in_progress", "other.x"), taskWith("ut-2.1", "in_progress", "other.x")), "", 0)

	code, stdout, stderr := p.run("work", "release", "ut-pj")

	assert.Equal(t, 0, code, stderr)
	assert.Empty(t, stdout)
	assert.Equal(t, [][]string{
		p.call("owner", "show", "ut-pj", "--json", "--readonly"),
		p.call("owner", "list", "-l", "project:alpha", "--status", "in_progress", "--json", "--limit", "0", "--brief", "--readonly"),
	}, p.args())
	assert.Empty(t, p.held("ws"))
}

func TestWorkRelease_ATaskInProgressUnderTheGoalRefusesAndKeepsTheRow(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.team()
	p.give("ws", "ut-pj", "alpha")
	p.shim.ReplyFor("show", list(goalJSON("ut-pj", "project:alpha")), "", 0)
	p.shim.ReplyFor("list", list(taskWith("ut-pj.2.1", "in_progress", "ws.impl")), "", 0)

	code, stdout, stderr := p.run("work", "release", "ut-pj")

	assert.Equal(t, 1, code, stderr)
	assert.Empty(t, stdout)
	assert.Equal(t, "utena: work release: task ut-pj.2.1 is held by ws.impl; release it first\n", stderr)
	assert.Equal(t, []api.Goal{{ID: "ut-pj", Project: "alpha"}}, p.held("ws"))
}

func TestWorkRelease_AClosedGoalCanBeReleasedAndAGoalNobodyHoldsIsRefused(t *testing.T) {
	t.Parallel()
	closedGoal := "{\"id\":\"ut-1\",\"title\":\"P\",\"status\":\"closed\",\"issue_type\":\"epic\",\"labels\":[\"project:alpha\"]}"
	t.Run("closed", func(t *testing.T) {
		t.Parallel()
		p := newProjectWorld(t, "host-a")
		p.team()
		p.give("ws", "ut-1", "alpha")
		p.shim.ReplyFor("show", list(closedGoal), "", 0)
		p.shim.ReplyFor("list", "[]", "", 0)

		code, _, stderr := p.run("work", "release", "ut-1")

		assert.Equal(t, 0, code, stderr)
		assert.Empty(t, p.held("ws"))
	})
	t.Run("nobody holds it", func(t *testing.T) {
		t.Parallel()
		p := newProjectWorld(t, "host-a")
		p.team()
		p.shim.ReplyFor("show", list(closedGoal), "", 0)

		code, stdout, stderr := p.run("work", "release", "ut-1")

		assert.Equal(t, 1, code, stderr)
		assert.Empty(t, stdout)
		assert.Contains(t, stderr, "ut-1 is not given to a workspace")
		assert.Len(t, p.args(), 1)
	})
	t.Run("another type", func(t *testing.T) {
		t.Parallel()
		p := newProjectWorld(t, "host-a")
		p.shim.ReplyFor("show", list(item("ut-5", "B", "bug", "open", "", "")), "", 0)

		code, _, stderr := p.run("work", "release", "ut-5")

		assert.Equal(t, 1, code, stderr)
		assert.Contains(t, stderr, "only tasks and goals can be released")
		assert.Empty(t, p.writes())
	})
	t.Run("a bad id", func(t *testing.T) {
		t.Parallel()
		p := newProjectWorld(t, "host-a")

		code, _, _ := p.run("work", "release", "bad id")

		assert.Equal(t, 2, code)
		p.noCalls()
	})
}

func scopeWorld(t *testing.T) *projectWorld {
	t.Helper()
	p := newProjectWorld(t, "host-a")
	p.team()
	p.give("ws", "ut-1", "alpha")
	p.give("ws", "ut-2", "alpha")
	p.give("ws", "ut-9", "beta")
	p.give("other", "ut-3", "alpha")
	return p
}

func TestWorkLs_AnAgentCallerReadsTheOpenSetOnceAndKeepsOnlyItemsInScope(t *testing.T) {
	t.Parallel()
	p := scopeWorld(t)
	p.shim.ReplyFor("list", list(item("ut-9.1", "B", "task", "open", "", "ut-9", "project:beta"),
		item("ut-1", "Goal one", "epic", "open", "", "", "project:alpha"),
		item("ut-1.1", "A", "task", "open", "", "ut-1", "project:alpha"),
		item("ut-3.1", "Another workspace", "task", "open", "", "ut-3", "project:alpha"),
		item("ut-10.1", "Similar", "task", "open", "", "ut-10", "project:alpha"),
		item("ut-2.4.1", "Deep", "task", "open", "", "ut-2.4", "project:alpha"),
	), "", 0)

	code, stdout, stderr := p.runAs("ws", "impl", "work", "ls")

	assert.Equal(t, 0, code, stderr)
	assert.Equal(t, "utena: work ls: showing the goals given to workspace ws and the tasks held by or awaiting approval of ws.impl\n", stderr)
	assert.Equal(t, "STATE  TITLE     HOLDER  WAITS ON  PROJECT  ID\nready  Goal one  -       -         alpha    ut-1\nready    A       -       -         alpha    ut-1.1\nready  Deep      -       -         alpha    ut-2.4.1\nready  B         -       -         beta     ut-9.1\n", stdout)
	assert.Equal(t, [][]string{p.call("ws.impl", "list", "--json", "--limit", "2000", "--include-gates", "--status", "open,in_progress,blocked,deferred,pinned,hooked", "--readonly")}, p.args())
}

func TestWorkLs_AnAgentCallerHonoursTheProjectAndTagFlags(t *testing.T) {
	t.Parallel()
	p := scopeWorld(t)
	p.shim.Reply("[]", "", 0)

	code, _, stderr := p.runAs("ws", "impl", "work", "ls", "-p", "beta", "--tag", "role:x", "--tag", "slow")

	assert.Equal(t, 0, code, stderr)
	assert.Equal(t, [][]string{p.call("ws.impl", "list", "--json", "--limit", "2000", "--include-gates", "--status", "open,in_progress,blocked,deferred,pinned,hooked", "--readonly")}, p.args())
}

func TestWorkLs_AnAgentCallersReadyIsOneCallPerGoalInIdOrder(t *testing.T) {
	t.Parallel()
	p := scopeWorld(t)
	p.shim.ReplyWhen([]string{"ready", "--parent", "ut-1"}, list(item("ut-1.1", "A", "task", "open", "", "ut-1", "project:alpha")), "", 0)
	p.shim.ReplyWhen([]string{"ready", "--parent", "ut-2"}, "[]", "", 0)
	p.shim.ReplyWhen([]string{"ready", "--parent", "ut-9"}, list(item("ut-9.2", "B", "task", "open", "", "ut-9", "project:beta")), "", 0)

	code, stdout, stderr := p.runAs("ws", "impl", "work", "ls", "--state", "ready", "--tag", "role:x")

	assert.Equal(t, 0, code, stderr)
	assert.Equal(t, "ID      TYPE  STATUS  HOLDER  PROJECT  TITLE\nut-1.1  task  open    -       alpha    A\nut-9.2  task  open    -       beta     B\n", stdout)
	assert.ElementsMatch(t, [][]string{
		p.call("ws.impl", "ready", "--parent", "ut-1", "-t", "task", "--json", "--limit", "100", "-l", "role:x", "--readonly"),
		p.call("ws.impl", "ready", "--parent", "ut-2", "-t", "task", "--json", "--limit", "100", "-l", "role:x", "--readonly"),
		p.call("ws.impl", "ready", "--parent", "ut-9", "-t", "task", "--json", "--limit", "100", "-l", "role:x", "--readonly"),
		p.call("ws.impl", "ready", "--assignee", "ws.impl", "-t", "task", "--json", "--limit", "100", "-l", "role:x", "--readonly"),
	}, p.args())
}

func TestWorkLs_AnAgentCallersReadyWithAProjectOnlyAsksItsGoals(t *testing.T) {
	t.Parallel()
	p := scopeWorld(t)
	p.shim.Reply("[]", "", 0)

	code, _, stderr := p.runAs("ws", "impl", "work", "ls", "--state", "ready", "-p", "alpha")

	assert.Equal(t, 0, code, stderr)
	assert.ElementsMatch(t, [][]string{
		p.call("ws.impl", "ready", "--parent", "ut-1", "-t", "task", "--json", "--limit", "100", "--readonly"),
		p.call("ws.impl", "ready", "--parent", "ut-2", "-t", "task", "--json", "--limit", "100", "--readonly"),
		p.call("ws.impl", "ready", "--assignee", "ws.impl", "-t", "task", "--json", "--limit", "100", "-l", "project:alpha", "--readonly"),
	}, p.args())
}

func TestWorkLs_AnAgentCallersBlockedIsOneCallPerProjectKeepingScopedItems(t *testing.T) {
	t.Parallel()
	p := scopeWorld(t)
	p.shim.ReplyWhen([]string{"blocked", "-l", "project:alpha"}, list(
		item("ut-1.3", "Mine", "task", "open", "", "ut-1", "project:alpha"),
		item("ut-3.1", "Theirs", "task", "open", "", "ut-3", "project:alpha"),
		item("ut-2", "A goal", "epic", "open", "", "", "project:alpha"),
		item("ut-10.1", "Similar", "task", "open", "", "ut-10", "project:alpha"),
	), "", 0)
	p.shim.ReplyWhen([]string{"blocked", "-l", "project:beta"}, "[]", "", 0)
	p.shim.ReplyWhen([]string{"blocked", "--json"}, "[]", "", 0)

	code, stdout, stderr := p.runAs("ws", "impl", "work", "ls", "--state", "blocked", "--tag", "role:x")

	assert.Equal(t, 0, code, stderr)
	assert.Equal(t, "ID      TYPE  STATUS  HOLDER  PROJECT  TITLE\nut-1.3  task  open    -       alpha    Mine\nut-2    goal  open    -       alpha    A goal\n", stdout)
	assert.ElementsMatch(t, [][]string{
		p.call("ws.impl", "blocked", "-l", "project:alpha", "-l", "role:x", "--json", "--readonly"),
		p.call("ws.impl", "blocked", "-l", "project:beta", "-l", "role:x", "--json", "--readonly"),
		p.call("ws.impl", "blocked", "--json", "-l", "role:x", "--readonly"),
	}, p.args())
}

func TestWorkLs_AnAgentCallerIsCappedAtAHundredAndSaysSo(t *testing.T) {
	t.Parallel()
	p := scopeWorld(t)
	var items []string
	for i := 0; i < 130; i++ {
		items = append(items, item(fmt.Sprintf("ut-1.%d", i), "T", "task", "open", "", "ut-1", "project:alpha"))
	}
	p.shim.ReplyFor("list", list(items...), "", 0)

	code, stdout, stderr := p.runAs("ws", "impl", "work", "ls")

	assert.Equal(t, 0, code)
	assert.Equal(t, 101, strings.Count(stdout, "\n"))
	assert.Equal(t, "utena: work ls: showing the goals given to workspace ws and the tasks held by or awaiting approval of ws.impl\nutena: work ls: showing the first 100 items\n", stderr)
}

func TestWorkLs_AnAgentCallerWithNoGoalsAndNoReachOnlyAsksWhatItHolds(t *testing.T) {
	t.Parallel()
	for _, flags := range [][]string{nil, {"--state", "ready"}, {"--state", "blocked"}, {"-p", "alpha"}} {
		p := newProjectWorld(t, "host-a")
		p.team()

		code, stdout, stderr := p.runAs("ws", "impl", append([]string{"work", "ls"}, flags...)...)

		assert.Equal(t, 0, code, stderr)
		assert.Empty(t, stdout)
		assert.Equal(t, "utena: work ls: showing the goals given to workspace ws and the tasks held by or awaiting approval of ws.impl\nutena: work ls: no goals are given to workspace ws\n", stderr)
		assert.ElementsMatch(t, [][]string{
			p.call("ws.impl", "list", "--json", "--limit", "1", "--assignee", "ws.impl", "--readonly"),
			p.call("ws.impl", "list", "--json", "--limit", "1", "-l", "utena:approver:ws.impl", "--readonly"),
		}, p.args())
	}
}

func TestWorkLs_MineAndAnItemAreAsBeforeForAnAgentCaller(t *testing.T) {
	t.Parallel()
	p := scopeWorld(t)
	p.shim.ReplyFor("list", "[]", "", 0)
	p.shim.ReplyFor("show", list(taskWith("ut-3.1", "open", "")), "", 0)
	p.shim.ReplyFor("children", "[]", "", 0)

	code, _, stderr := p.runAs("ws", "impl", "work", "ls", "--mine")
	assert.Equal(t, 0, code, stderr)
	code, _, stderr = p.runAs("ws", "impl", "work", "show", "ut-3.1")
	assert.Equal(t, 0, code, stderr)

	assert.ElementsMatch(t, [][]string{
		p.call("ws.impl", "list", "--json", "--limit", "100", "--assignee", "ws.impl", "--readonly"),
		p.call("ws.impl", "show", "ut-3.1", "--json", "--readonly"),
		p.call("ws.impl", "children", "ut-3.1", "--json", "--readonly"),
	}, p.args())
}

func TestWorkLs_TheOwnerStaysUnscopedEvenWhenGoalsAreGiven(t *testing.T) {
	t.Parallel()
	p := scopeWorld(t)
	p.shim.Reply("[]", "", 0)

	code, _, stderr := p.run("work", "ls")

	assert.Equal(t, 0, code, stderr)
	assert.Equal(t, [][]string{p.call("owner", "list", "--json", "--limit", "2000", "--include-gates", "--status", "open,in_progress,blocked,deferred,pinned,hooked", "--readonly")}, p.args())
}

func TestWorkLs_AUtenaServerFailureForAnAgentCallerExitsFourWithNoBdCall(t *testing.T) {
	t.Parallel()
	p := scopeWorld(t)
	p.client = newTestClient("http://127.0.0.1:1", time.Second)

	code, stdout, stderr := p.runAs("ws", "impl", "work", "ls")

	assert.Equal(t, 4, code, stderr)
	assert.Empty(t, stdout)
	p.noCalls()
}

func TestWorkMove_OfAnAssignedGoalChangesTheAssignmentBeforeTheFirstLabelCall(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.team()
	p.add("host-a", "new")
	p.give("ws", "ut-1", "alpha")
	moveTree{p}.setup([]string{"project:alpha"}, []string{"project:alpha"}, []string{"project:alpha"})
	p.shim.ReplyWhen([]string{"label", "add", "ut-1", "project:new"}, "", "label refused", 1)

	code, _, stderr := p.run("work", "move", "ut-1", "-p", "new")

	assert.Equal(t, 1, code, stderr)
	assert.Contains(t, stderr, "stopped at ut-1: label refused; 0 of 4 items moved")
	assert.Equal(t, []api.Goal{{ID: "ut-1", Project: "new"}}, p.held("ws"), "the change came before the first label call")
	assert.Len(t, p.writes(), 1)
}

func TestWorkMove_AnAssignedGoalKeepsTheNewProjectWhenALaterLabelCallFails(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.team()
	p.add("host-a", "new")
	p.give("ws", "ut-1", "alpha")
	moveTree{p}.setup([]string{"project:alpha"}, []string{"project:alpha"}, []string{"project:alpha"})
	p.shim.ReplyWhen([]string{"label", "add", "ut-1.1"}, "", "label refused", 1)

	code, _, stderr := p.run("work", "move", "ut-1", "-p", "new")

	assert.Equal(t, 1, code, stderr)
	assert.Contains(t, stderr, "stopped at ut-1.1")
	assert.Equal(t, []api.Goal{{ID: "ut-1", Project: "new"}}, p.held("ws"))
}

func TestWorkMove_ASuccessfulMoveOfAnAssignedGoalLeavesItPointingAtTheNewProject(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.team()
	p.add("host-a", "new")
	p.give("ws", "ut-1", "alpha")
	moveTree{p}.setup([]string{"project:alpha"}, []string{"project:alpha"}, []string{"project:alpha"})

	code, _, stderr := p.run("work", "move", "ut-1", "-p", "new")

	assert.Equal(t, 0, code, stderr)
	assert.Equal(t, []api.Goal{{ID: "ut-1", Project: "new"}}, p.held("ws"))
}

func TestWorkMove_ATaskIsRefusedBeforeTheAssignmentChanges(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.team()
	p.add("host-a", "new")
	p.give("ws", "ut-1", "alpha")
	p.shim.ReplyFor("show", list(item("ut-1.1", "T", "task", "open", "", "ut-1", "project:alpha")), "", 0)

	code, _, stderr := p.run("work", "move", "ut-1.1", "-p", "new")

	assert.Equal(t, 1, code, stderr)
	assert.Equal(t, []api.Goal{{ID: "ut-1", Project: "alpha"}}, p.held("ws"))
}

func assignedTree(p *projectWorld) {
	p.team("role:impl")
	p.give("ws", "ut-1", "alpha")
	p.shim.ReplyFor("show", list(taskWith("ut-1.2", "open", "")), "", 0)
	p.shim.ReplyFor("ready", "[]", "", 0)
	p.shim.ReplyFor("update", "", "", 0)
	p.shim.ReplyFor("unclaim", "", "", 0)
}

func TestWork_NewCommandsExitFourWhenBdCannotBeRun(t *testing.T) {
	t.Parallel()
	commands := map[string][]string{
		"assign a goal":  {"work", "assign", "ut-1", "ws.impl"},
		"assign a task":  {"work", "assign", "ut-1.2", "ws.impl"},
		"take an id":     {"work", "take", "ut-1.2", "-w", "ws", "--as", "impl"},
		"take":           {"work", "take", "-w", "ws", "--as", "impl"},
		"release":        {"work", "release", "ut-1.2"},
		"ls as an agent": {"work", "ls", "-w", "ws", "--as", "impl"},
	}
	for _, tc := range unavailableCases() {
		if tc.projectOnly {
			continue
		}
		for name, args := range commands {
			t.Run(tc.name+"/"+name, func(t *testing.T) {
				t.Parallel()
				p := tc.world(t)
				assignedTree(p)
				tc.setup(p)

				code, stdout, stderr := p.runTable(args...)

				assert.Equal(t, 4, code, stderr)
				assert.Empty(t, stdout)
				assert.True(t, strings.HasPrefix(stderr, "utena: work "), stderr)
				assert.Equal(t, []api.Goal{{ID: "ut-1", Project: "alpha"}}, p.held("ws"))
			})
		}
	}
}

func TestWork_AUtenaServerFailureFailsClosedWithNoBdWrite(t *testing.T) {
	t.Parallel()
	commands := map[string][]string{
		"assign a goal":  {"work", "assign", "ut-1", "ws.impl"},
		"assign a task":  {"work", "assign", "ut-1.2", "ws.impl"},
		"take an id":     {"work", "take", "ut-1.2", "-w", "ws", "--as", "impl"},
		"take":           {"work", "take", "-w", "ws", "--as", "impl"},
		"release a task": {"work", "release", "ut-1.2", "-w", "ws", "--as", "impl"},
		"ls":             {"work", "ls", "-w", "ws", "--as", "impl"},
		"move":           {"work", "move", "ut-1", "-p", "alpha"},
	}
	for name, args := range commands {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := newProjectWorld(t, "host-a")
			assignedTree(p)
			p.client = newTestClient("http://127.0.0.1:1", time.Second)

			code, stdout, stderr := p.runTable(args...)

			assert.Equal(t, 4, code, stderr)
			assert.Empty(t, stdout)
			p.noCalls()
		})
	}

	t.Run("release a goal", func(t *testing.T) {
		t.Parallel()
		p := newProjectWorld(t, "host-a")
		assignedTree(p)
		p.shim.ReplyFor("show", list(goalJSON("ut-1", "project:alpha")), "", 0)
		p.client = newTestClient("http://127.0.0.1:1", time.Second)

		code, _, stderr := p.run("work", "release", "ut-1")

		assert.Equal(t, 4, code, stderr)
		assert.Empty(t, p.writes())
	})
}

func TestWork_NewReadCallsAreReadOnlyAndClaimsAreNot(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	assignedTree(p)
	p.give("ws", "ut-pj", "alpha")
	p.shim.ReplyFor("show", list(taskWith("ut-1.2", "open", "")), "", 0)
	p.shim.ReplyFor("list", "[]", "", 0)
	p.shim.ReplyWhen([]string{"show", "ut-pj"}, list(goalJSON("ut-pj", "project:alpha")), "", 0)

	for _, args := range [][]string{
		{"work", "assign", "ut-1.2", "impl", "-w", "ws"},
		{"work", "take", "ut-1.2", "-w", "ws", "--as", "impl"},
		{"work", "take", "-w", "ws", "--as", "impl"},
		{"work", "release", "ut-1.2", "-w", "ws", "--as", "impl"},
		{"work", "release", "ut-pj"},
		{"work", "ls", "-w", "ws", "--as", "impl"},
		{"work", "ls", "--state", "ready", "-w", "ws", "--as", "impl"},
		{"work", "ls", "--state", "blocked", "-w", "ws", "--as", "impl"},
	} {
		p.shim.ReplyFor("blocked", "[]", "", 0)
		code, _, stderr := p.runTable(args...)
		require.Equal(t, 0, code, "%v: %s", args, stderr)
	}

	for _, a := range p.args() {
		claims := a[4] == "update" || a[4] == "unclaim" || a[4] == "ready" && containsArg(a, "--claim")
		if claims {
			assert.NotContains(t, a, "--readonly", a)
		} else {
			assert.Equal(t, "--readonly", a[len(a)-1], a)
		}
		assert.NotContains(t, a, "--force")
		assert.NotContains(t, a, "--status=in_progress")
	}
}

func containsArg(args []string, want string) bool {
	for _, a := range args {
		if a == want {
			return true
		}
	}
	return false
}

func TestAgentRun_TagsReachTheUtenaServerSortedAndABadTagMakesNoRexCall(t *testing.T) {
	t.Parallel()
	rw := newUtenaWorld(t, "", "demo")
	runner := newWorld().runner()

	code, _, stderr := runWithUtena(t, rw, runner, &workspace.FakeFiles{}, longLimit, "agent", "new", "-w", "demo", "--tag", "slow", "--tag", "role:impl", "agent1")

	equal(t, 0, code, stderr)
	agents, err := rw.client.ListAgents(context.Background(), "demo")
	require.NoError(t, err)
	require.Len(t, agents, 1)
	equal(t, []string{"role:impl", "slow"}, agents[0].Tags)

	for _, bad := range []string{"project:x", "has space", "", "-x"} {
		rw := newUtenaWorld(t, "", "demo")
		runner := newWorld().runner()

		code, stdout, _ := runWithUtena(t, rw, runner, &workspace.FakeFiles{}, longLimit, "agent", "new", "-w", "demo", "--tag", bad, "agent1")

		equal(t, 2, code, bad)
		equal(t, "", stdout)
		equal(t, 0, len(runner.Calls()), bad)
		list, err := rw.client.ListAgents(context.Background(), "demo")
		require.NoError(t, err)
		equal(t, 0, len(list), bad)
	}
}

func TestWorkspaceRm_WithNoGoalBehavesAsBefore(t *testing.T) {
	t.Parallel()
	utena, client := utenaClient(t)
	ctx := context.Background()
	_, err := client.AddHost(ctx, "box", "unix:///x")
	require.NoError(t, err)
	_, err = client.AddWorkspace(ctx, "demo", "box")
	require.NoError(t, err)
	usedBy(t, utena, client, "demo", "api")

	code, stdout, stderr := rmOn(t, client, rmFake{}.runner(), "demo")

	equal(t, 0, code, stderr)
	equal(t, "demo\n", stdout)
	equal(t, []string(nil), utena.Rows(t))
}

func TestWorkspaceRm_AGoalsLookupThatFailsFailsClosed(t *testing.T) {
	t.Parallel()
	mux := http.NewServeMux()
	mux.HandleFunc("/workspaces/demo", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("{\"workspace\":{\"name\":\"demo\",\"host\":\"box\",\"endpoint\":\"unix:///x\"}}"))
	})
	mux.HandleFunc("/workspaces/demo/goals", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	runner := rmFake{}.runner()

	code, _, stderr := rmOn(t, newTestClient(srv.URL, testsupport.PatientTimeout), runner, "demo")

	equal(t, 4, code, stderr)
	equal(t, 0, len(runner.Calls()))
}

func TestWorkLs_AnAgentWithNoGoalsListsTheTasksItHoldsUnderTheirGoal(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.team()
	p.give("other", "ut-3", "alpha")
	p.shim.ReplyFor("list", list(
		item("ut-3", "Goal three", "epic", "open", "", "", "project:alpha"),
		item("ut-3.1", "Mine", "task", "in_progress", "ws.impl", "ut-3", "project:alpha"),
		item("ut-3.2", "Someone else's", "task", "in_progress", "other.x", "ut-3", "project:alpha"),
		item("ut-3.3", "Approved by me", "task", "open", "", "ut-3", "project:alpha", "utena:approver:ws.impl"),
	), "", 0)

	code, stdout, stderr := p.runAs("ws", "impl", "work", "ls")

	assert.Equal(t, 0, code, stderr)
	assert.Equal(t, "utena: work ls: showing the goals given to workspace ws and the tasks held by or awaiting approval of ws.impl\n", stderr)
	assert.Contains(t, stdout, "ut-3.1")
	assert.Contains(t, stdout, "ut-3.3")
	assert.Contains(t, stdout, "Goal three")
	assert.NotContains(t, stdout, "ut-3.2")
}

func TestWorkLs_AnAgentWithNoGoalsListsWhatAwaitsItsApproval(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.team()
	p.shim.ReplyFor("list", list(item("ut-3.1", "Marked", "task", "open", "other.x", "ut-3", "project:alpha", "utena:approver:ws.impl", "utena:done")), "", 0)

	code, stdout, stderr := p.runAs("ws", "impl", "work", "ls", "--approver", "me", "--state", "done")

	assert.Equal(t, 0, code, stderr)
	assert.Contains(t, stdout, "ut-3.1")
	assert.NotContains(t, stderr, "no goals are given")
}
