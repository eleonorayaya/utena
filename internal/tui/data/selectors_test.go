package data_test

import (
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/tui/data"
)

var now = time.Date(2026, 12, 14, 9, 12, 0, 0, time.UTC)

func at(d time.Duration) *time.Time { t := now.Add(-d); return &t }

// stateOf is the state after the store has applied the list as a snapshot.
func stateOf(t *testing.T, l api.WorkListResponse) data.State {
	t.Helper()
	s, _, handled := data.NewStore(data.Options{}).Update(data.MeKnown{Principal: "owner"})
	require.True(t, handled)
	s, _, handled = s.Update(data.Snapshot{ReqID: 1, List: l, At: now})
	require.True(t, handled)
	return s.State()
}

func work() api.WorkListResponse {
	return api.WorkListResponse{
		Items: []api.WorkItem{
			{ID: "g1", Type: "goal", Status: "open", Title: "Redesign the TUI"},
			{ID: "t1", Type: "task", Status: "closed", Parent: "g1"},
			{ID: "t2", Type: "task", Status: "in_progress", Parent: "g1", Assignee: "ws.ux", UpdatedAt: at(12 * time.Minute)},
			{ID: "t3", Type: "task", Status: "open", Parent: "t2"},
			{ID: "g2", Type: "goal", Status: "open", Title: "Refinements"},
			{ID: "u1", Type: "task", Status: "in_progress", Parent: "g2", UpdatedAt: at(2 * time.Hour), After: []string{"p1"}},
			{ID: "u2", Type: "task", Status: "in_progress", Parent: "g2", UpdatedAt: at(5 * time.Minute)},
			{ID: "g3", Type: "goal", Status: "open", Title: "Paused goal", After: []string{"p2"}},
			{ID: "x1", Type: "task", Status: "in_progress", Parent: "g3", UpdatedAt: at(time.Minute)},
			{ID: "g4", Type: "goal", Status: "open", Title: "All done", TasksClosed: true},
			{ID: "g5", Type: "goal", Status: "closed", Title: "Old"},
			{ID: "y1", Type: "task", Status: "in_progress", Parent: "g5"},
			{ID: "a1", Type: "task", Status: "in_progress", Done: true, Approver: "owner"},
			{ID: "a2", Type: "task", Status: "closed", Done: true, Approver: "owner"},
			{ID: "a3", Type: "task", Status: "in_progress", Done: true, Approver: "ws.agent"},
			{ID: "a4", Type: "task", Status: "in_progress", Approver: "owner"},
			{ID: "a5", Type: "goal", Status: "open", Done: true, Approver: "owner"},
		},
		WaitingOn: []api.WorkItem{
			{ID: "p1", Type: "gate", AwaitType: api.AwaitPause},
			{ID: "p2", Type: "gate", AwaitType: api.AwaitPause},
		},
	}
}

func TestNeedYouCountsTasksAwaitingMyApprovalAndGoalsWithAllTasksDone(t *testing.T) {
	assert.Equal(t, 0, data.NeedYou(data.State{}))
	assert.Equal(t, 2, data.NeedYou(stateOf(t, work())), "a1, and the goal g4")
}

func TestAwaitingMyApprovalIsDoneNotClosedAndMine(t *testing.T) {
	var ids []string
	for _, it := range data.AwaitingMyApproval(stateOf(t, work())) {
		ids = append(ids, it.ID)
	}
	assert.Equal(t, []string{"a1"}, ids, "not a2 (closed), a3 (another approver), a4 (not marked done) or a5 (a goal)")
}

func TestNothingAwaitsMeWhileIDoNotKnowWhoIAm(t *testing.T) {
	s, _, _ := data.NewStore(data.Options{}).Update(data.Snapshot{ReqID: 1, List: work()})
	assert.Equal(t, "", s.State().Me())
	assert.Empty(t, data.AwaitingMyApproval(s.State()))
}

func TestGoalOfClimbsThroughParentTasks(t *testing.T) {
	s := stateOf(t, work())
	g, ok := data.GoalOf(s, "t3")
	require.True(t, ok)
	assert.Equal(t, "g1", g.ID)
	g, ok = data.GoalOf(s, "g2")
	require.True(t, ok)
	assert.Equal(t, "g2", g.ID)
	_, ok = data.GoalOf(s, "nope")
	assert.False(t, ok)
}

func TestPausedIsAPauseOnTheItemItself(t *testing.T) {
	s := stateOf(t, work())
	assert.True(t, data.Paused(s, "u1"))
	assert.True(t, data.Paused(s, "g3"))
	assert.False(t, data.Paused(s, "u2"))
	assert.False(t, data.Paused(s, "nope"))
}

func TestInProgressGoalsAreOpenUnpausedGoalsWithATaskInProgress(t *testing.T) {
	rows := data.InProgressGoals(stateOf(t, work()))
	require.Len(t, rows, 2, "not the paused goal, the closed goal or the goal with nothing running")
	assert.Equal(t, "g2", rows[0].Goal.ID, "latest activity first")
	assert.Equal(t, "u1", rows[0].Task.ID, "a paused task leads the goal's line")
	assert.True(t, rows[0].Paused)
	assert.Equal(t, 2, rows[0].Total)
	assert.Equal(t, "g1", rows[1].Goal.ID)
	assert.Equal(t, "t2", rows[1].Task.ID)
	assert.Equal(t, 1, rows[1].Done)
	assert.Equal(t, 2, rows[1].Total, "t3 is a subtask of t2: not one of the goal's own tasks")
}

func TestStateAccessorsOnTheEmptyState(t *testing.T) {
	var s data.State
	assert.False(t, s.Loaded())
	assert.False(t, s.Offline())
	assert.Equal(t, data.Unloaded, s.Detail("x").Status)
	_, ok := s.InFlight("x")
	assert.False(t, ok)
	_, ok = s.Item("x")
	assert.False(t, ok)
	assert.Empty(t, s.Notices())
}

var _ tea.Msg = data.Snapshot{}
