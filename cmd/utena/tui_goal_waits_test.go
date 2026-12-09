package main

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/api"
)

func TestTUIModel_AGoalThatWaitsShowsWhatItWaitsFor(t *testing.T) {
	t.Parallel()

	for _, size := range [][2]int{{60, 14}, {80, 24}, {120, 35}} {
		w, h := size[0], size[1]
		f := &tuiFake{list: tuiFixture(), showFn: func(id string) (api.WorkShowResponse, error) {
			return api.WorkShowResponse{Item: api.WorkItem{ID: id}, WaitingOn: []api.WorkItem{
				{ID: "ut-a", Title: "Approval model"}, {ID: "ut-b", Title: "Grants"}, {ID: "ut-c", Title: "Three"}, {ID: "ut-d", Title: "Four"},
			}}, nil
		}}
		m := newTestModel(f, tuiOptions{}, w, h)
		press(m, "g")
		settle(m, press(m, "enter"))
		require.Equal(t, screenGoal, m.screen)
		view := plain(m)
		checkShape(t, view, w, h)
		assert.Contains(t, view, "waits for ut-a Approval model")
		assert.Contains(t, view, "waits for ut-c Three")
		assert.NotContains(t, view, "ut-d")
		assert.Contains(t, view, "+1")
		golden(t, fmt.Sprintf("tui_goal_waits_%dx%d", w, h), view)
	}
}

func TestTUIModel_AGoalWithNoWaitLooksAsBefore(t *testing.T) {
	t.Parallel()

	m := newTestModel(&tuiFake{list: tuiFixture()}, tuiOptions{}, 80, 24)
	press(m, "g")
	press(m, "enter")

	assert.NotContains(t, plain(m), "waits for")
}
