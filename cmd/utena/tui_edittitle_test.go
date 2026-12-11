package main

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTUIEditTitle_FromAGoalRowOnGoals(t *testing.T) {
	t.Parallel()

	f := &tuiFake{list: tuiFixture()}
	m := newTestModel(f, tuiOptions{}, 100, 30)
	press(m, "g")
	press(m, "E")
	assert.Contains(t, plain(m), "title of ut-p1: Shared server storage")
	for range len("storage") {
		press(m, "backspace")
	}
	typeText(m, "disks")
	press(m, "enter")
	viewHas(t, plain(m), "utena work edit ut-p1 --title 'Shared server disks'", "y send it")
	assert.Empty(t, f.retitles)
	_, reread := m.Update(press(m, "y")())
	settle(m, reread)
	assert.Equal(t, []string{"ut-p1 Shared server disks"}, f.retitles)
	assert.False(t, m.creating())
	assert.Positive(t, f.lists, "the list is read again")
}

func TestTUIEditTitle_EmptyAndUnchangedAreRefusedAndEscCancels(t *testing.T) {
	t.Parallel()

	f := &tuiFake{list: tuiFixture()}
	m := newTestModel(f, tuiOptions{}, 100, 30)
	press(m, "g")
	press(m, "E")
	press(m, "enter")
	assert.Contains(t, plain(m), "No change")
	for range len("Shared server storage") {
		press(m, "backspace")
	}
	press(m, "enter")
	assert.Contains(t, plain(m), "Write a line first")
	press(m, "esc")
	assert.False(t, m.creating())
	assert.Empty(t, f.retitles)
}

func TestTUIEditTitle_GoalPageAndItem(t *testing.T) {
	t.Parallel()

	f := &tuiFake{list: tuiFixture()}
	m := newTestModel(f, tuiOptions{}, 100, 30)
	press(m, "g")
	settle(m, press(m, "enter"))
	require.Equal(t, screenGoal, m.screen)
	press(m, "E")
	assert.Equal(t, "ut-p1", m.create.id)
	press(m, "esc")
	press(m, "j")
	settle(m, press(m, "enter"))
	require.Equal(t, screenItem, m.screen)
	press(m, "E")
	assert.Equal(t, "ut-p1.1", m.create.id)
	typeText(m, "!")
	press(m, "enter")
	press(m, "y")()
	assert.Equal(t, []string{"ut-p1.1 Move work storage to one shared server?!"}, f.retitles)
}

func TestTUIEditTitle_AnErrorKeepsThePrompt(t *testing.T) {
	t.Parallel()

	f := &tuiFake{list: tuiFixture(), retitleErr: errors.New("boom")}
	m := newTestModel(f, tuiOptions{}, 100, 30)
	press(m, "g")
	press(m, "E")
	typeText(m, "!")
	press(m, "enter")
	_, _ = m.Update(press(m, "y")())
	viewHas(t, plain(m), "Not changed: boom", "Shared server storage!")
	assert.Equal(t, createTitle, m.create.mode)
}
