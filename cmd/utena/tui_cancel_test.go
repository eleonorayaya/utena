package main

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/api"
)

func TestTUICancel_AsksWhyConfirmsAndSends(t *testing.T) {
	t.Parallel()

	f := &tuiFake{list: tuiFixture()}
	m := newTestModel(f, tuiOptions{}, 100, 30)
	press(m, "g")
	press(m, "X")
	assert.Contains(t, plain(m), "why cancel ut-p1?")
	typeText(m, "it's moot")
	press(m, "enter")
	viewHas(t, plain(m), "utena work cancel ut-p1 --reason 'it'\\''s moot'", "closes it without approval", "y cancel it")
	assert.Empty(t, f.cancels, "nothing is sent before y")
	press(m, "esc")
	assert.Contains(t, plain(m), "it's moot")
	press(m, "enter")
	_, reread := m.Update(press(m, "y")())
	settle(m, reread)
	assert.Equal(t, []string{"ut-p1 it's moot"}, f.cancels)
	assert.False(t, m.creating())
	assert.Positive(t, f.lists)
}

func TestTUICancel_NoReasonIsAllowedAndEscCancels(t *testing.T) {
	t.Parallel()

	f := &tuiFake{list: tuiFixture()}
	m := newTestModel(f, tuiOptions{}, 100, 30)
	press(m, "g")
	press(m, "X")
	press(m, "enter")
	viewHas(t, plain(m), "utena work cancel ut-p1")
	assert.NotContains(t, plain(m), "--reason")
	press(m, "esc")
	press(m, "esc")
	assert.False(t, m.creating())
	assert.Empty(t, f.cancels)
}

func TestTUICancel_ARefusalIsShownAndKeepsThePrompt(t *testing.T) {
	t.Parallel()

	f := &tuiFake{list: tuiFixture(), cancelErr: &api.Error{Status: 409, Message: "has open subtasks"}}
	m := newTestModel(f, tuiOptions{}, 100, 30)
	press(m, "g")
	press(m, "X")
	typeText(m, "why")
	press(m, "enter")
	_, _ = m.Update(press(m, "y")())
	viewHas(t, plain(m), "Not cancelled:", "has open subtasks", "why")
	assert.Equal(t, createTitle, m.create.mode)

	f2 := &tuiFake{list: tuiFixture(), cancelErr: errors.New("boom")}
	m2 := newTestModel(f2, tuiOptions{}, 100, 30)
	press(m2, "g")
	press(m2, "X")
	press(m2, "enter")
	_, _ = m2.Update(press(m2, "y")())
	assert.Contains(t, plain(m2), "Not cancelled: boom", "an error that is not the server's shows too")
}

func TestTUICancel_OnAnItemGoesBackToTheList(t *testing.T) {
	t.Parallel()

	f := &tuiFake{list: tuiFixture()}
	m := newTestModel(f, tuiOptions{}, 100, 30)
	press(m, "g")
	settle(m, press(m, "enter"))
	press(m, "j")
	settle(m, press(m, "enter"))
	require.Equal(t, screenItem, m.screen)
	press(m, "X")
	assert.Equal(t, "ut-p1.1", m.create.id)
	press(m, "enter")
	_, reread := m.Update(press(m, "y")())
	settle(m, reread)
	assert.Equal(t, screenGoal, m.screen)
	assert.Equal(t, []string{"ut-p1.1 "}, f.cancels)
}

func TestTUICancel_GoalPageTakesTheSelectedTask(t *testing.T) {
	t.Parallel()

	f := &tuiFake{list: tuiFixture()}
	m := newTestModel(f, tuiOptions{}, 100, 30)
	press(m, "g")
	settle(m, press(m, "enter"))
	press(m, "X")
	assert.Equal(t, "ut-p1.1", m.create.id)
}
