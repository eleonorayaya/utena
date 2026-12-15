package work_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/tui/store/work"
)

func at(h int) *time.Time {
	t := time.Date(2026, 12, 15, h, 0, 0, 0, time.UTC)
	return &t
}

func progressList() api.WorkListResponse {
	return api.WorkListResponse{
		Items: []api.WorkItem{
			{ID: "g1", Type: "goal", Status: "open", Title: "One"},
			{ID: "g2", Type: "goal", Status: "open", Title: "Two"},
			{ID: "g3", Type: "goal", Status: "open", Title: "Idle"},
			{ID: "g4", Type: "goal", Status: "closed", Title: "Closed"},
			{ID: "a", Type: "task", Parent: "g1", Status: "closed", ClosedAt: at(9)},
			{ID: "b", Type: "task", Parent: "g1", Status: "in_progress", UpdatedAt: at(10)},
			{ID: "c", Type: "task", Parent: "g1", Status: "in_progress", UpdatedAt: at(11)},
			{ID: "d", Type: "task", Parent: "g2", Status: "in_progress", UpdatedAt: at(12), After: []string{"p"}},
			{ID: "e", Type: "task", Parent: "g3", Status: "open"},
			{ID: "f", Type: "task", Parent: "g4", Status: "in_progress", UpdatedAt: at(13)},
		},
		WaitingOn: []api.WorkItem{{ID: "p", AwaitType: api.AwaitPause, CreatedAt: at(11)}},
	}
}

func TestInProgressIsOpenGoalsWithATaskInProgressMostRecentFirst(t *testing.T) {
	got := work.InProgress(listed("owner", progressList()))
	if assert.Len(t, got, 2) {
		assert.Equal(t, "g2", got[0].Goal.ID)
		assert.True(t, got[0].Blocked)
		assert.Equal(t, "g1", got[1].Goal.ID)
		assert.Equal(t, "c", got[1].Task.ID, "the task that changed last")
		assert.Equal(t, 1, got[1].Done)
		assert.Equal(t, 3, got[1].Total)
		assert.False(t, got[1].Blocked)
	}
}

func TestSinceCountsTasksClosedAfterAndOpenTasksPaused(t *testing.T) {
	s := listed("owner", progressList())
	done, blocked := work.SinceCounts(s, *at(8))
	assert.Equal(t, 1, done)
	assert.Equal(t, 1, blocked)
	done, _ = work.SinceCounts(s, *at(9))
	assert.Equal(t, 0, done)
	_, blocked = work.SinceCounts(s, *at(12))
	assert.Equal(t, 0, blocked, "paused before the last visit")
}
