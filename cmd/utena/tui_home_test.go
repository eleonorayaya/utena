package main

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/api"
)

// Home rows are two lines: an ask's second line is "project › goal" and its doc file names.
func TestTUIHome_AnAskHasAContextLineWithProjectGoalAndDocNames(t *testing.T) {
	t.Parallel()

	list := homeFixture()
	editTask(&list, "ut-l1.6", func(it *api.WorkItem) { it.Links = []string{"/Users/x/docs/plan.md", "/tmp/notes.md"} })
	list.ToApprove = nil
	for _, it := range list.Items {
		if it.Done {
			list.ToApprove = append(list.ToApprove, it)
		}
	}
	m := newTestModel(&tuiFake{list: list}, tuiOptions{}, 120, 35)
	title, ctx := lookRows(t, plain(m), "Task ut-l1.6")
	assert.Contains(t, title, "to approve")
	assert.True(t, strings.HasSuffix(strings.TrimSpace(title), "to approve"), "the word ends the row: %q", title)
	assert.Contains(t, ctx, "demo › Look goal")
	assert.Contains(t, ctx, "▤ plan.md notes.md")
	assert.NotContains(t, plain(m), "/Users/x")
	_, todo := lookRows(t, plain(m), "Task ut-l1.8")
	assert.Contains(t, todo, "demo › Look goal")
}

// blocked is the warm word at the end of a Working now row when the agent waits on a prompt.
func TestTUIHome_BlockedShowsOnAWorkingRowFromTheAgentStates(t *testing.T) {
	t.Parallel()

	f := &tuiFake{list: homeFixture(), agents: map[string]map[string]string{"ws": {"agent": "blocked"}}}
	m := newTestModel(f, tuiOptions{}, 120, 35)
	assert.NotContains(t, plain(m), "blocked", "nothing is read yet")
	settle(m, m.agentsCmd())
	golden(t, "tui_home_blocked_asks_paused", plain(m))
	title, _ := lookRows(t, plain(m), "Task ut-l1.2")
	assert.True(t, strings.HasSuffix(strings.TrimSpace(title), "blocked"), "the word ends the row: %q", title)
	other, _ := lookRows(t, plain(m), "Task ut-l1.3")
	assert.NotContains(t, other, "blocked")
	// the state is read again: an agent that is no longer blocked loses the word
	f.agents["ws"]["agent"] = "idle"
	settle(m, m.agentsCmd())
	assert.NotContains(t, plain(m), "blocked")
}

// One call per workspace, however many agents work there; person holders and unnamed workspaces add none.
func TestTUIHome_AgentStatesAreReadOncePerWorkspace(t *testing.T) {
	t.Parallel()

	f := &tuiFake{list: homeFixture()}
	m := newTestModel(f, tuiOptions{}, 120, 35)
	settle(m, m.agentsCmd())
	equal(t, []string{"ws"}, f.agentCalls)
}

func TestTUIHome_FilterMatchesTitleAgentWorkspaceAndGoal(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		filter string
		want   bool
	}{{"ut-l1.2", true}, {"agent", true}, {"ws", true}, {"look goal", true}, {"nomatch", false}} {
		m := newTestModel(&tuiFake{list: homeFixture()}, tuiOptions{}, 120, 35)
		press(m, "/")
		for _, r := range tc.filter {
			press(m, string(r))
		}
		press(m, "enter")
		_, _, working, _, _ := m.visHome()
		assert.Equal(t, tc.want, slicesIndexWait(working, "ut-l1.2") >= 0, tc.filter)
	}
}

func TestTUIHome_CtrlDAndCtrlUMoveByHalfAPage(t *testing.T) {
	t.Parallel()

	m := newTestModel(&tuiFake{list: homeFixture()}, tuiOptions{}, 120, 14)
	ids := waitIDs(m.visWaits())
	require.Greater(t, len(ids), 3)
	require.Equal(t, ids[0], m.now.id)
	press(m, "ctrl+d")
	assert.Equal(t, ids[m.homeHalfPage()], m.now.id)
	press(m, "ctrl+u")
	assert.Equal(t, ids[0], m.now.id)
	for range 10 {
		press(m, "ctrl+d")
	}
	assert.Equal(t, ids[len(ids)-1], m.now.id, "nothing is capped: the last row is reachable")
	assert.Contains(t, plain(m), "Task ut-l1.5")
}

func TestTUIHome_AWorkingRowOfASubtaskNamesItsParentWhenNoGoal(t *testing.T) {
	t.Parallel()

	list := homeFixture()
	editTask(&list, "ut-l1.2", func(it *api.WorkItem) { it.Parent = "ut-l1.1" })
	m := newTestModel(&tuiFake{list: list}, tuiOptions{}, 120, 35)
	_, ctx := lookRows(t, plain(m), "Task ut-l1.2")
	assert.Contains(t, ctx, "agent · ws")
}
