package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/api"
)

func pauseList() api.WorkListResponse {
	return api.WorkListResponse{
		Items: []api.WorkItem{
			{ID: "ut-a", Title: "Goal A", Type: "goal", Status: "open", Projects: []string{"demo"}},
			{ID: "ut-a.1", Title: "Paused task", Type: "task", Status: "open", Parent: "ut-a", Projects: []string{"demo"}, Assignee: "ws.agent", After: []string{"ut-pz"}},
			{ID: "ut-a.2", Title: "Plain task", Type: "task", Status: "open", Parent: "ut-a", Projects: []string{"demo"}},
			{ID: "ut-b", Title: "Goal B", Type: "goal", Status: "open", Projects: []string{"demo"}, After: []string{"ut-pg"}},
			{ID: "ut-b.1", Title: "Task of B", Type: "task", Status: "open", Parent: "ut-b", Projects: []string{"demo"}},
		},
		WaitingOn: []api.WorkItem{
			{ID: "ut-pz", Title: "Waiting for the vendor", Type: "gate", Status: "open", AwaitType: api.AwaitPause},
			{ID: "ut-pg", Title: "Freeze for the release", Type: "gate", Status: "open", AwaitType: api.AwaitPause},
		},
	}
}

func TestTUIPause_APauseIsNeverAWaitRowAndIsNotCounted(t *testing.T) {
	t.Parallel()

	data := deriveTuiData(pauseList())

	assert.Empty(t, data.waits)
	assert.Empty(t, data.working, "a paused task is not in Working now")
	assert.Len(t, data.paused, 1)
	assert.Equal(t, kindPaused, data.paused[0].kind)
	assert.Equal(t, "ut-a.1", data.paused[0].id)
	assert.Equal(t, "Waiting for the vendor", data.paused[0].reason)
	m := newTestModel(&tuiFake{list: pauseList()}, tuiOptions{}, 100, 30)
	view := plain(m)
	viewHas(t, view, "PAUSED  1", "Paused task")
	assert.NotContains(t, view, "WORKING NOW")
	assert.NotContains(t, view, "TO DO")
	assert.NotContains(t, view, "TO APPROVE")
	assert.NotContains(t, view, "to do")
	assert.NotContains(t, view, "Waiting for the vendor", "the reason is on the Item page, not a row")
}

func TestTUIPause_TheGoalsTreeShowsPausedAndAPausedGoalIsBlocked(t *testing.T) {
	t.Parallel()

	data := deriveTuiData(pauseList())
	states := map[string]string{}
	for _, g := range data.goals {
		states[g.item.ID] = g.state
	}
	assert.Equal(t, goalBlocked, states["ut-a"], "a goal with a paused task")
	assert.Equal(t, goalBlocked, states["ut-b"], "a paused goal")
	for _, g := range data.goals {
		if g.item.ID != "ut-a" {
			continue
		}
		for _, task := range g.tasks {
			assert.Empty(t, task.word, "the paused task is not in the tree")
		}
		assert.Len(t, g.pausedTasks, 1)
		assert.Equal(t, "ut-a.1", g.pausedTasks[0].item.ID)
		assert.Equal(t, 1, g.open, "open counts the tree, not the paused task")
	}
}

func TestTUIPause_TheItemPageShowsTheReasonAndNoAnswerKeys(t *testing.T) {
	t.Parallel()

	m := newTestModel(&tuiFake{list: pauseList()}, tuiOptions{}, 100, 30)
	settle(m, m.openItem(slicesIndexWait(m.visWaits(), "ut-a.1"), screenNow))
	view := plain(m)

	viewHas(t, view, "PAUSED", "Waiting for the vendor", "demo › Goal A › Paused task")
	assert.NotContains(t, view, "approve")
	assert.NotContains(t, view, "reject")
}

func TestTUIPause_ABlockedTagNoLongerChangesAnything(t *testing.T) {
	t.Parallel()

	list := pauseList()
	list.Items[2].Tags = []string{"blocked"}
	data := deriveTuiData(list)

	assert.Len(t, data.paused, 1)
	assert.Equal(t, "ut-a.1", data.paused[0].id)
}

func TestTUIPause_ResumingTakesTheTaskBackOutOfWorkingNow(t *testing.T) {
	t.Parallel()

	f := &tuiFake{list: pauseList()}
	m := newTestModel(f, tuiOptions{}, 100, 30)
	list := pauseList()
	list.Items[1].After, list.Items[1].Assignee = nil, ""
	list.WaitingOn = nil
	m.load(list)

	assert.Empty(t, m.data.working)
	assert.Empty(t, m.data.paused)
}

func TestTUIPause_AnItemOpenedFromAPausedRowOnGoalsNeverWalks(t *testing.T) {
	t.Parallel()

	f := &tuiFake{list: pauseList()}
	m := newTestModel(f, tuiOptions{}, 120, 35)
	press(m, "g")
	for range 5 {
		if m.goals.id == "ut-a.1" {
			break
		}
		press(m, "down")
	}
	require.Equal(t, "ut-a.1", m.goals.id, "the paused task is a row of Goals")
	settle(m, press(m, "enter"))
	require.Equal(t, screenItem, m.screen)
	require.Equal(t, "ut-a.1", m.item.wait.id)

	for _, k := range []string{"down", "j", "up", "k"} {
		settle(m, press(m, k))
		assert.Equal(t, "ut-a.1", m.item.wait.id, "%s never switches to another item", k)
	}
	assert.Equal(t, []string{"ut-a.1"}, f.shows, "no other item is read")

	press(m, "esc")
	assert.Equal(t, screenGoals, m.screen)
	assert.Equal(t, "ut-a.1", m.goals.id, "esc lands on the row the Item was opened from")
}
