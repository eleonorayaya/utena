package main

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/api"
)

func TestTUICreate_TaskUnderTheGoalOnTheGoalPage(t *testing.T) {
	t.Parallel()

	f := &tuiFake{list: tuiFixture(), createID: "ut-p1.2"}
	m := newTestModel(f, tuiOptions{}, 100, 30)
	press(m, "g")
	settle(m, press(m, "enter"))
	require.Equal(t, screenGoal, m.screen)
	press(m, "t")
	assert.Contains(t, plain(m), "new task under ut-p1")
	typeText(m, "Write it")
	press(m, "enter")
	view := plain(m)
	viewHas(t, view, "utena work new 'Write it' --parent ut-p1", "y make it")
	assert.Empty(t, f.creates, "nothing is sent before y")
	press(m, "esc")
	assert.Contains(t, plain(m), "Write it", "esc goes back to the prompt with the text")
	press(m, "enter")
	f.list.Items = append(f.list.Items, api.WorkItem{ID: "ut-p1.2", Title: "Write it", Type: "task", Status: "open", Parent: "ut-p1", Projects: []string{"demo"}})
	settle(m, press(m, "y"))
	settle(m, m.fetchList())
	assert.Equal(t, []api.NewWorkRequest{{Title: "Write it", Parent: "ut-p1"}}, f.creates)
	assert.Equal(t, "ut-p1.2", m.tasks.id, "the cursor is on the new task")
	assert.False(t, m.creating())
}

func TestTUICreate_TaskFromAGoalRowOnGoalsPutsTheCursorOnItsGoal(t *testing.T) {
	t.Parallel()

	f := &tuiFake{list: tuiFixture(), createID: "ut-p2.9"}
	m := newTestModel(f, tuiOptions{}, 100, 30)
	press(m, "g")
	press(m, "j")
	require.Equal(t, "ut-p2", m.goals.id)
	press(m, "t")
	typeText(m, "More")
	press(m, "enter")
	f.list.Items = append(f.list.Items, api.WorkItem{ID: "ut-p2.9", Title: "More", Type: "task", Status: "open", Parent: "ut-p2", Projects: []string{"demo"}})
	_, reread := m.Update(press(m, "y")())
	settle(m, reread)
	assert.Equal(t, "ut-p2", f.creates[0].Parent)
	assert.Equal(t, "ut-p2", m.goals.id, "Goals lists goals only: the cursor stays on the goal")
}

func TestTUICreate_GoalInTheProjectOfTheRow(t *testing.T) {
	t.Parallel()

	f := &tuiFake{list: tuiFixture(), createID: "ut-n1"}
	m := newTestModel(f, tuiOptions{}, 100, 30)
	press(m, "g")
	press(m, "G")
	assert.Contains(t, plain(m), "new goal in demo")
	typeText(m, "Big idea")
	press(m, "enter")
	viewHas(t, plain(m), "utena work new 'Big idea' -p demo")
	settle(m, press(m, "y"))
	assert.Equal(t, []api.NewWorkRequest{{Title: "Big idea", Project: "demo"}}, f.creates)
}

func TestTUICreate_AsksForTheProjectWhenItCannotBeTold(t *testing.T) {
	t.Parallel()

	f := &tuiFake{list: tuiFixture(), createID: "ut-n1"}
	f.list.Items[0].Projects = []string{"other"}
	m := newTestModel(f, tuiOptions{}, 100, 30)
	press(m, "g")
	press(m, "/")
	typeText(m, "zzzz")
	press(m, "enter")
	press(m, "G")
	require.Contains(t, plain(m), "project?")
	typeText(m, "Bad Name")
	press(m, "enter")
	assert.Contains(t, plain(m), "project?", "a bad name stays on the question")
	for range len("Bad Name") {
		press(m, "backspace")
	}
	typeText(m, "other")
	press(m, "enter")
	typeText(m, "X")
	press(m, "enter")
	press(m, "y")()
	assert.Equal(t, []api.NewWorkRequest{{Title: "X", Project: "other"}}, f.creates)
}

func TestTUICreate_TOnEmptyGoalsMakesAGoalAndAnEmptyTitleIsRefused(t *testing.T) {
	t.Parallel()

	f := &tuiFake{list: api.WorkListResponse{}}
	m := newTestModel(f, tuiOptions{}, 100, 30)
	press(m, "g")
	press(m, "t")
	require.True(t, m.create.goal)
	press(m, "enter")
	assert.Contains(t, plain(m), "project?")
	press(m, "esc")
	assert.False(t, m.creating())
}

func TestTUICreate_AnErrorKeepsThePrompt(t *testing.T) {
	t.Parallel()

	f := &tuiFake{list: tuiFixture(), createErr: errors.New("boom")}
	m := newTestModel(f, tuiOptions{}, 100, 30)
	press(m, "g")
	press(m, "t")
	typeText(m, "Keep me")
	press(m, "enter")
	settle(m, press(m, "y"))
	view := plain(m)
	viewHas(t, view, "Not made: boom", "Keep me")
	assert.Equal(t, createTitle, m.create.mode)
}

func TestTUICreate_HomeNeedsAGoalRowAndHintsShowTheKeys(t *testing.T) {
	t.Parallel()

	f := &tuiFake{list: tuiFixture()}
	m := newTestModel(f, tuiOptions{}, 120, 30)
	viewHas(t, plain(m), "t new task", "G new goal")
	press(m, "t")
	require.True(t, m.creating(), "a Home row names its goal")
	assert.NotEmpty(t, m.create.parent)
	press(m, "esc")
	press(m, "g")
	viewHas(t, plain(m), "t new task", "G new goal", "E edit title", "X cancel", "r refresh")
}
