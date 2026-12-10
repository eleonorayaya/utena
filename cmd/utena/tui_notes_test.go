package main

import (
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/api"
)

func TestTUIModel_TheGoalPageShowsTheGoalsNotesAboveItsTasks(t *testing.T) {
	t.Parallel()

	list := tuiFixture()
	list.Items[0].Notes = "Owner asked for shared storage.\nKeep the old path until it lands.\x1b[31m"
	m := newTestModel(&tuiFake{list: list}, tuiOptions{}, 80, 24)
	press(m, "g")
	press(m, "enter")
	require.Equal(t, screenGoal, m.screen)
	require.Equal(t, "ut-p1", m.goals.id)
	view := plain(m)
	checkShape(t, view, 80, 24)
	assert.Contains(t, view, "NOTES")
	assert.Contains(t, view, "  Owner asked for shared storage.")
	assert.Contains(t, view, "  Keep the old path until it lands.")
	assert.NotContains(t, view, "\x1b")
	assert.Less(t, strings.Index(view, "NOTES"), strings.Index(view, "TASKS"))
	assert.Contains(t, view, "Move work storage to one shared server?")
}

func TestTUIModel_ALongGoalNotesPageScrollsAndTabReachesTheTasks(t *testing.T) {
	t.Parallel()

	list := tuiFixture()
	list.Items[0].Notes = strings.Repeat("line of the notes\n", 40)
	m := newTestModel(&tuiFake{list: list}, tuiOptions{}, 60, 14)
	press(m, "g")
	press(m, "enter")
	view := plain(m)
	checkShape(t, view, 60, 14)
	assert.Contains(t, view, "TASKS", "the cursor is on the first task and it is in view")
	assert.Contains(t, view, "Move work storage to one shared server?")
	assert.Contains(t, view, "line of the notes")
	press(m, "tab")
	view = plain(m)
	checkShape(t, view, 60, 14)
	assert.Contains(t, view, "› ", "the cursor is on a note")
	press(m, "tab")
	assert.Contains(t, plain(m), "Move work storage to one shared server?")
}

func noteItemModel(t *testing.T, f *tuiFake) *tuiModel {
	t.Helper()
	f.list = tuiFixture()
	f.showFn = func(id string) (api.WorkShowResponse, error) {
		return api.WorkShowResponse{Item: api.WorkItem{ID: id, Notes: "first\nsecond\nthird"}}, nil
	}
	m := newTestModel(f, tuiOptions{}, 100, 30)
	press(m, "g")
	press(m, "enter")
	settle(m, press(m, "enter"))
	require.Equal(t, screenItem, m.screen)
	return m
}

func TestTUIModel_AnItemNumbersItsNotesAndEditsOneByItsNumber(t *testing.T) {
	t.Parallel()

	f := &tuiFake{}
	m := noteItemModel(t, f)
	view := plain(m)
	assert.Contains(t, view, "1. first")
	assert.Contains(t, view, "3. third")

	press(m, "e")
	assert.Contains(t, plain(m), "which one? 1-3")
	press(m, "2")
	typeText(m, " fixed")
	assert.Contains(t, plain(m), "second fixed")
	_, reread := m.Update(press(m, "enter")())
	settle(m, reread)

	assert.Equal(t, []string{"ut-p1.1 2 edit second fixed"}, f.noteOps)
	assert.Equal(t, 2, len(f.shows), "the item is read again after the change")
	assert.NotContains(t, plain(m), "which one?")
}

func TestTUIModel_AnItemRemovesANoteOnlyAfterTheConfirm(t *testing.T) {
	t.Parallel()

	f := &tuiFake{}
	m := noteItemModel(t, f)

	press(m, "x")
	press(m, "1")
	assert.Contains(t, plain(m), "remove note 1?")
	press(m, "esc")
	assert.Empty(t, f.noteOps)

	press(m, "x")
	press(m, "3")
	settle(m, press(m, "y"))
	assert.Equal(t, []string{"ut-p1.1 3 remove"}, f.noteOps)
}

func TestTUIModel_ANoteChangeThatFailsStaysOpenWithTheError(t *testing.T) {
	t.Parallel()

	f := &tuiFake{noteErr: errors.New("the server is down")}
	m := noteItemModel(t, f)

	press(m, "e")
	press(m, "1")
	press(m, "!")
	settle(m, press(m, "enter"))

	view := plain(m)
	assert.Contains(t, view, "Not saved: the server is down")
	assert.Contains(t, view, "first!")
	press(m, "esc")
	assert.NotContains(t, plain(m), "Not saved")
}

func TestTUIModel_AnItemWithNoNotesSaysSoOnEdit(t *testing.T) {
	t.Parallel()

	f := &tuiFake{}
	m := noteItemModel(t, f)
	m.item.notes = ""

	press(m, "e")

	assert.Contains(t, plain(m), "this item has no notes")
	assert.Empty(t, f.noteOps)
}

func TestTUIModel_ATasksItemShowsItsNotesFromTheShow(t *testing.T) {
	t.Parallel()

	f := &tuiFake{list: tuiFixture(), showFn: func(id string) (api.WorkShowResponse, error) {
		return api.WorkShowResponse{Item: api.WorkItem{ID: id, Notes: "Open PR: https://example.com/pr/7\nsecond line"}}, nil
	}}
	m := newTestModel(f, tuiOptions{}, 100, 30)
	press(m, "g")
	press(m, "enter")
	settle(m, press(m, "enter"))
	require.Equal(t, screenItem, m.screen)
	assert.Equal(t, []string{"ut-p1.1"}, f.shows)
	view := plain(m)
	assert.Contains(t, view, "ASK")
	assert.Contains(t, view, "Open PR: https://example.com/pr/7")
	assert.Contains(t, view, "second line")
}
