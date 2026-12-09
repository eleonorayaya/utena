package main

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/api"
)

func TestTUILook_SelectionIsBoldAndAccentWithNoBackgroundOrBar(t *testing.T) {
	t.Parallel()

	m := newTestModel(&tuiFake{list: tuiFixture()}, tuiOptions{}, 100, 30)
	press(m, "g")
	lines := strings.Split(m.render(), "\n")
	require.Greater(t, len(lines), 3)
	sel := lines[2]
	assert.Contains(t, sel, "›")
	assert.Contains(t, sel, "\x1b[1", "the selected row is bold")
	for _, l := range lines[1 : len(lines)-1] {
		assert.NotContains(t, l, "48;", "no row has a background: %q", l)
	}
}

func TestTUILook_AskIsTheStateWordAtTheEndOfTheRowAndNothingElse(t *testing.T) {
	t.Parallel()

	m := newTestModel(&tuiFake{list: lookFixture()}, tuiOptions{}, 120, 35)
	home := plain(m)
	assert.True(t, strings.HasSuffix(strings.TrimRight(lookRow(t, home, "Task ut-l1.6"), " "), "to approve"), "to approve ends the row")
	assert.True(t, strings.HasSuffix(strings.TrimRight(lookRow(t, home, "Task ut-l1.8"), " "), "to do"), "to do ends the row")
	assert.NotContains(t, home, "waiting 3 h ·", "no second signal on the title row")
	header := strings.Split(home, "\n")[0]
	assert.Contains(t, header, "to approve")
	press(m, "g")
	goals := plain(m)
	assert.NotContains(t, goals, "for you", "a goal row carries no count of its own")
	assert.NotContains(t, goals, "blocked", "no goal-level blocked marker")
}

func TestTUILook_HeaderCountsShowOnlyAboveZero(t *testing.T) {
	t.Parallel()

	m := newTestModel(&tuiFake{list: pauseList()}, tuiOptions{}, 100, 30)
	header := strings.Split(plain(m), "\n")[0]
	assert.NotContains(t, header, "to approve")
	assert.NotContains(t, header, "to do")
	assert.NotContains(t, header, "paused", "paused work is never in the header count")
}

func TestTUILook_PausedIsItsOwnSectionOnHomeGoalsAndGoal(t *testing.T) {
	t.Parallel()

	m := newTestModel(&tuiFake{list: pauseList()}, tuiOptions{}, 100, 30)
	home := plain(m)
	assert.Greater(t, strings.Index(home, "Paused task"), strings.Index(home, "PAUSED"))
	assert.NotContains(t, home, "WORKING NOW")
	press(m, "g")
	goals := plain(m)
	assert.Contains(t, goals, "Goal A")
	assert.Greater(t, strings.Index(goals, "Paused task"), strings.Index(goals, "PAUSED"), "the task is not in the tree")
	press(m, "enter")
	require.Equal(t, screenGoal, m.screen)
	goal := plain(m)
	assert.NotContains(t, goal, "blocked", "no goal-level blocked marker")
	assert.Greater(t, strings.Index(goal, "Paused task"), strings.Index(goal, "PAUSED"))
	assert.Less(t, strings.Index(goal, "Plain task"), strings.Index(goal, "PAUSED"))
	assert.Contains(t, goal, "TASKS  1", "the paused task is not counted")
	golden(t, "tui_look_goal_paused_100x30", goal)
}

func TestTUILook_APausedGoalIsInPausedAtTheBottomOfGoalsNotInTheTree(t *testing.T) {
	t.Parallel()

	m := newTestModel(&tuiFake{list: pauseList()}, tuiOptions{}, 100, 30)
	press(m, "g")
	view := plain(m)
	assert.Contains(t, view, "GOALS  1", "the tree holds only the active goal")
	assert.Equal(t, 1, strings.Count(view, "Goal B"))
	assert.Greater(t, strings.Index(view, "Goal B"), strings.Index(view, "PAUSED"))
	assert.NotContains(t, lookRow(t, view, "Goal B"), "open", "no count on a paused goal")
	assert.NotContains(t, lookRow(t, view, "Goal B"), "▸")
	golden(t, "tui_look_goals_paused_goal_100x30", view)
	press(m, "down")
	equal(t, "ut-b", m.goals.id)
	press(m, "enter")
	require.Equal(t, screenGoal, m.screen, "a paused goal still opens")
}

func TestTUILook_AGoalWhoseOnlyOpenTaskIsPausedShowsItAsPaused(t *testing.T) {
	t.Parallel()

	list := pauseList()
	list.Items = append(list.Items[:2], list.Items[3:]...) // drop Plain task
	m := newTestModel(&tuiFake{list: list}, tuiOptions{}, 100, 30)
	press(m, "g")
	row := lookRow(t, plain(m), "Goal A")
	assert.Contains(t, row, "1 paused")
	assert.NotContains(t, row, "open")
	assert.Contains(t, row, "· Goal A", "the · cell, not a disclosure arrow")
}

func TestTUILook_AnEmptySectionIsNeverPrinted(t *testing.T) {
	t.Parallel()

	m := newTestModel(&tuiFake{list: pauseList()}, tuiOptions{}, 100, 30)
	press(m, "g")
	press(m, "enter")
	view := plain(m)
	for _, empty := range []string{"NOTES", "DOCS", "None linked"} {
		assert.NotContains(t, view, empty)
	}
}

func TestTUILook_FilesShowByNameNotPathAndNoVersionOrSize(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "see design.md, then (login-plan.md) and https://example.com/a/b/c", tuiNames("see /Users/x/docs/design.md, then (~/work/login-plan.md) and https://example.com/a/b/c"))
	assert.Equal(t, "design.md", tuiShowName("/Users/x/docs/design.md"))
	assert.Equal(t, "https://github.com/o/r/pull/1", tuiShowName("https://github.com/o/r/pull/1"))
	assert.Equal(t, "just text", tuiShowName("just text"))
	list := tuiFixture()
	for i := range list.Items {
		if list.Items[i].ID == "ut-p3.1" {
			list.Items[i].Notes = "Read /Users/x/docs/design.md first"
		}
	}
	m := newTestModel(&tuiFake{list: list}, tuiOptions{}, 120, 35)
	settle(m, press(m, "enter"))
	view := plain(m)
	assert.NotContains(t, view, "/Users/x")
	assert.NotContains(t, view, ".md@")
}

func TestTUILook_APersonKnownOnlyByUUIDHasNoNameToShow(t *testing.T) {
	t.Parallel()

	equal(t, "", whoName("person:46e29490-a1c8-4f59-96ab-13c4e5f6a7b8"))
	equal(t, "ann", whoName("person:ann"))
	equal(t, "agent", whoName("ws.agent"))
	m := newTestModel(&tuiFake{list: pauseList()}, tuiOptions{}, 100, 30)
	m.me = "ann"
	equal(t, "you", m.you("ann"))
	equal(t, "agent", m.you("agent"))
}

func TestTUILook_SpaceFoldsATaskWithSubtasksOnTheGoalPage(t *testing.T) {
	t.Parallel()

	list := pauseList()
	list.Items = append(list.Items, api.WorkItem{ID: "ut-a.2.1", Title: "Sub of plain", Type: "task", Status: "open", Parent: "ut-a.2", Projects: []string{"demo"}})
	m := newTestModel(&tuiFake{list: list}, tuiOptions{}, 120, 30)
	press(m, "g")
	press(m, "enter")
	assert.Contains(t, plain(m), "Sub of plain")
	press(m, "space")
	assert.Contains(t, plain(m), "Plain task")
	assert.NotContains(t, plain(m), "Sub of plain", "space on the selected node collapses it")
	press(m, "space")
	assert.Contains(t, plain(m), "Sub of plain")
	assert.Contains(t, plain(m), "space expand", "the footer names space on the Goal page")
	press(m, "?")
	assert.Contains(t, plain(m), "space")
}
