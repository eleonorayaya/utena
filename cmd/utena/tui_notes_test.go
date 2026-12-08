package main

import (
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
	assert.Contains(t, view, "Build the storage layer")
}

func TestTUIModel_ALongGoalNoteIsCutAndTheTasksStillShow(t *testing.T) {
	t.Parallel()

	list := tuiFixture()
	list.Items[0].Notes = strings.Repeat("line of the notes\n", 40)
	m := newTestModel(&tuiFake{list: list}, tuiOptions{}, 60, 14)
	press(m, "g")
	press(m, "enter")
	view := plain(m)
	checkShape(t, view, 60, 14)
	assert.Contains(t, view, "…")
	assert.Contains(t, view, "TASKS")
	assert.Contains(t, view, "Build the storage layer")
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
	assert.Contains(t, view, "NOTES")
	assert.Contains(t, view, "Open PR: https://example.com/pr/7")
	assert.Contains(t, view, "second line")
	assert.NotContains(t, view, "WHAT IS ASKED")
}
