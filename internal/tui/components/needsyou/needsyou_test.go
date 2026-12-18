package needsyou_test

import (
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/tui/components/needsyou"
	"github.com/eleonorayaya/utena/internal/tui/store/work"
	"github.com/eleonorayaya/utena/internal/tui/tuitest"
)

func store() *work.Store {
	s, _ := work.New(nil).Update(work.Identified{Principal: "me"})
	s, _ = s.Update(work.Listed{List: api.WorkListResponse{Items: []api.WorkItem{
		{ID: "g1", Type: "goal", Status: "open"},
		{ID: "t1", Type: "task", Status: "in_progress", Parent: "g1", Done: true, Approver: "me"},
		{ID: "t2", Type: "task", Status: "in_progress", Parent: "g1", Done: true, Approver: "me"},
		{ID: "t3", Type: "task", Status: "open", Parent: "g1"},
		{ID: "g2", Type: "goal", Status: "open"},
		{ID: "t4", Type: "task", Status: "in_progress", Parent: "g2", Done: true, Approver: "someone"},
		{ID: "g3", Type: "goal", Status: "open", TasksClosed: true},
	}}})
	return &s
}

func TestAnItemNeedsMeWhenItAwaitsMeOrHasATaskThatDoes(t *testing.T) {
	s := store()
	for id, want := range map[string]bool{"t1": true, "g1": true, "t3": false, "g2": false, "t4": false, "g3": true} {
		assert.Equal(t, want, needsyou.Is(s, id), id)
	}
}

func TestTasksCountsTheTasksOfOneGoalThatAwaitMe(t *testing.T) {
	assert.Equal(t, 2, needsyou.Tasks(store(), "g1"))
	assert.Zero(t, needsyou.Tasks(store(), "g2"))
}

func TestTheWordsGoWithTheMark(t *testing.T) {
	th := tuitest.PlainTheme()
	assert.Equal(t, "◆", ansi.Strip(needsyou.Mark(th)))
	assert.Equal(t, "◆ needs you", ansi.Strip(needsyou.Label(th)))
	assert.Equal(t, "◆ 3 need you", ansi.Strip(needsyou.Count(th, 3)))
}
