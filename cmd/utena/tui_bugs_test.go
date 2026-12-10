package main

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/api"
)

const bugPRLink = "https://github.com/example/utena/pull/281"

// bugList is a goal with a task, two subtasks (one waits on an outside wait that has a link, one is
// worked on) and a second task that follows the first.
func bugList() api.WorkListResponse {
	task := func(id, title, parent string, mods ...func(*api.WorkItem)) api.WorkItem {
		it := api.WorkItem{ID: id, Title: title, Type: "task", Status: "open", Parent: parent, Projects: []string{"demo"}, CreatedAt: ago(time2h)}
		for _, mod := range mods {
			mod(&it)
		}
		return it
	}
	return api.WorkListResponse{
		Items: []api.WorkItem{
			{ID: "ut-b", Title: "Bug goal", Type: "goal", Status: "open", Projects: []string{"demo"}, CreatedAt: ago(time2h)},
			task("ut-b.1", "Design the pages", "ut-b"),
			task("ut-b.1.5", "Throwaway task", "ut-b.1", func(it *api.WorkItem) { it.After = []string{"ut-w"}; it.Links = []string{bugPRLink} }),
			task("ut-b.1.6", "Draw the sketch", "ut-b.1", func(it *api.WorkItem) { it.Status, it.Assignee = "in_progress", "ws.designer" }),
			task("ut-b.2", "Build the pages", "ut-b", func(it *api.WorkItem) { it.After = []string{"ut-b.1"} }),
		},
		WaitingOn: []api.WorkItem{
			{ID: "ut-w", Title: "CI run on PR 281", Type: "gate", Status: "open", AwaitType: "human", AwaitID: bugPRLink, CreatedAt: ago(time2h)},
		},
	}
}

func bugFake() *tuiFake {
	f := &tuiFake{list: bugList()}
	f.showFn = func(id string) (api.WorkShowResponse, error) {
		resp := api.WorkShowResponse{}
		for _, it := range f.list.Items {
			if it.ID == id {
				resp.Item = it
			}
		}
		for _, g := range f.list.WaitingOn {
			if g.ID == id {
				resp.Item = g
			}
		}
		return resp, nil
	}
	return f
}

// col is the display column of the first rune of title in the row of view that holds it.
func col(t *testing.T, view, title string) int {
	t.Helper()
	row := lookRow(t, view, title)
	return len([]rune(row[:strings.Index(row, title)]))
}

// Bug 1: an outside wait is a quiet ⧖ row, never a To do row and never counted as an ask.
func TestTUIBugs_AnOutsideWaitIsAQuietRowAndNotAnAsk(t *testing.T) {
	t.Parallel()

	m := newTestModel(bugFake(), tuiOptions{}, 120, 35)
	view := plain(m)
	golden(t, "tui_bugs_home_outside_wait", view)
	viewHas(t, view, "WAITING OUTSIDE  1", "⧖ CI run on PR 281", "▤ "+bugPRLink)
	assert.NotContains(t, view, "TO DO")
	assert.NotContains(t, view, "to do")
	assert.Empty(t, m.data.waits)
	assert.Zero(t, m.countKind(kindAsk))

	press(m, "down")
	require.Equal(t, "ut-w", m.now.id)
	settle(m, press(m, "enter"))
	require.Equal(t, screenItem, m.screen)
	item := plain(m)
	golden(t, "tui_bugs_item_outside_wait", item)
	viewHas(t, item, "CI run on PR 281", "▤ "+bugPRLink, "⧖ CI run on PR 281")
	assert.NotContains(t, item, "You do this")
	assert.NotContains(t, plain(newTestModel(bugFake(), tuiOptions{}, 120, 35)), "1 to do")
}

// Bug 2: every stored link shows; "None linked" is never printed; a subtask can be opened to see its link.
func TestTUIBugs_ASubtaskIsReachableAndShowsItsLink(t *testing.T) {
	t.Parallel()

	m := newTestModel(bugFake(), tuiOptions{}, 120, 35)
	press(m, "g")
	press(m, "space")
	view := plain(m)
	viewHas(t, view, "▸ Design the pages")
	assert.NotContains(t, view, "Throwaway task", "a collapsed task hides its subtasks")
	press(m, "down")
	press(m, "space")
	view = plain(m)
	golden(t, "tui_bugs_goals_subtasks", view)
	viewHas(t, view, "▾ Design the pages", "Throwaway task", "Draw the sketch")

	press(m, "down")
	require.Equal(t, "ut-b.1.5", m.goals.id)
	settle(m, press(m, "enter"))
	require.Equal(t, screenItem, m.screen)
	require.Equal(t, "ut-b.1.5", m.item.wait.id)
	item := plain(m)
	golden(t, "tui_bugs_item_subtask_link", item)
	viewHas(t, item, "Throwaway task", "▤ "+bugPRLink, "Bug goal")
	assert.NotContains(t, item, "None linked")
}

func TestTUIBugs_AStoredLinkThatIsNotAURLStillShows(t *testing.T) {
	t.Parallel()

	f := bugFake()
	for i := range f.list.Items {
		if f.list.Items[i].ID == "ut-b.2" {
			f.list.Items[i].Links = []string{"PR 281 in the other repo"}
		}
	}
	m := newTestModel(f, tuiOptions{}, 120, 35)
	press(m, "g")
	press(m, "space")
	press(m, "down")
	press(m, "down")
	require.Equal(t, "ut-b.2", m.goals.id)
	settle(m, press(m, "enter"))
	item := plain(m)
	viewHas(t, item, "▤ PR 281 in the other repo")
	assert.NotContains(t, item, "None linked")
}

func TestTUIBugs_TheGoalPageAndTheParentsItemListTheSubtasks(t *testing.T) {
	t.Parallel()

	m := newTestModel(bugFake(), tuiOptions{}, 120, 35)
	press(m, "g")
	press(m, "enter")
	page := plain(m)
	golden(t, "tui_bugs_goal_page_subtasks", page)
	viewHas(t, page, "Design the pages", "Throwaway task", "Draw the sketch", "Build the pages")
	assert.Less(t, col(t, page, "Design the pages"), col(t, page, "Throwaway task"))
	press(m, "down")
	require.Equal(t, "ut-b.1.5", m.tasks.id)
	settle(m, press(m, "enter"))
	require.Equal(t, "ut-b.1.5", m.item.wait.id, "a subtask opens from the Goal page")
	press(m, "esc")
	press(m, "up")
	settle(m, press(m, "enter"))
	require.Equal(t, "ut-b.1", m.item.wait.id)
	golden(t, "tui_bugs_item_parent_subtasks", plain(m))
	viewHas(t, plain(m), "SUBTASKS", "Throwaway task", "Draw the sketch")
}

// Bug 3: no "waits on the item above"; ⊘ and the blocker's name, or ⧖ and the wait text with its link.
func TestTUIBugs_ABlockerIsNamedNeverExplainedByASentence(t *testing.T) {
	t.Parallel()

	m := newTestModel(bugFake(), tuiOptions{}, 120, 35)
	press(m, "g")
	press(m, "space")
	for _, view := range []string{plain(m)} {
		assert.NotContains(t, view, tuiWaitsLegend)
	}
	press(m, "enter")
	assert.NotContains(t, plain(m), tuiWaitsLegend)
	press(m, "down")
	press(m, "down")
	press(m, "down")
	require.Equal(t, "ut-b.2", m.tasks.id)
	settle(m, press(m, "enter"))
	item := plain(m)
	golden(t, "tui_bugs_item_blocked_by_item", item)
	viewHas(t, item, "⊘ Design the pages")
	assert.NotContains(t, item, tuiWaitsLegend)
	assert.NotContains(t, item, "⧖")

	press(m, "esc")
	press(m, "up")
	press(m, "up")
	require.Equal(t, "ut-b.1.5", m.tasks.id)
	settle(m, press(m, "enter"))
	item = plain(m)
	golden(t, "tui_bugs_item_blocked_by_outside_wait", item)
	viewHas(t, item, "⧖ CI run on PR 281 · "+bugPRLink)
	assert.NotContains(t, item, "⊘")
	assert.NotContains(t, item, tuiWaitsLegend)
}

// Bug 4: one indent grid. Goal, task and subtask titles sit 2 cells apart, whatever the row is.
func TestTUIBugs_TheGoalListUsesOneIndentGrid(t *testing.T) {
	t.Parallel()

	f := bugFake()
	f.list.Items = append(f.list.Items,
		api.WorkItem{ID: "ut-c", Title: "Plain goal", Type: "goal", Status: "open", CreatedAt: ago(time2h)},
		api.WorkItem{ID: "ut-d", Title: "Marked goal", Type: "goal", Status: "open", Tags: []string{"owner"}, CreatedAt: ago(time2h)},
	)
	m := newTestModel(f, tuiOptions{}, 120, 35)
	press(m, "g")
	press(m, "space")
	press(m, "down")
	press(m, "space")
	view := plain(m)
	golden(t, "tui_bugs_goals_one_grid", view)
	goal := col(t, view, "Bug goal")
	assert.Equal(t, goal, col(t, view, "Plain goal"), "goals share a column whatever they hold")
	assert.Equal(t, goal, col(t, view, "Marked goal"))
	task := col(t, view, "Design the pages")
	assert.Equal(t, goal+2, task)
	for _, title := range []string{"Build the pages"} {
		assert.Equal(t, task, col(t, view, title), "ready, working and waiting tasks share a column")
	}
	assert.Equal(t, task+2, col(t, view, "Throwaway task"))
	assert.Equal(t, task+2, col(t, view, "Draw the sketch"))
	assert.NotContains(t, view, "● blocked")
}
