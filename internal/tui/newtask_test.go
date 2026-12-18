package tui

import (
	"slices"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/exp/teatest/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/tui/common"
	"github.com/eleonorayaya/utena/internal/tui/pages/goalpage"
	"github.com/eleonorayaya/utena/internal/tui/store/work"
	"github.com/eleonorayaya/utena/internal/tui/theme"
	"github.com/eleonorayaya/utena/internal/tui/tuitest"
)

func goalFrame(t *testing.T) (*teatest.TestModel, *tuitest.FakeWork) {
	t.Helper()
	fake := tuitest.NewFakeWork(api.WorkListResponse{Items: []api.WorkItem{
		{ID: "g1", Type: "goal", Status: "open", Title: "A goal"},
		{ID: "t1", Type: "task", Status: "open", Title: "First", Parent: "g1"},
	}})
	root := func(w *work.Store, th *theme.Theme) common.Page { return goalpage.New("g1", w, th) }
	tm := teatest.NewTestModel(t, New(Options{Root: root, Work: fake, NoColor: true}), teatest.WithInitialTermSize(100, 40))
	teatest.WaitFor(t, tm.Output(), tuitest.Contains("First"))
	tm.Send(tuitest.Key('t'))
	teatest.WaitFor(t, tm.Output(), tuitest.Contains("New task"))
	return tm, fake
}

func typeText(tm *teatest.TestModel, s string) {
	for _, r := range s {
		tm.Send(tuitest.Key(r))
	}
}

func finishGoal(t *testing.T, tm *teatest.TestModel) *Model {
	t.Helper()
	tm.Send(tea.QuitMsg{})
	m, ok := tm.FinalModel(t, teatest.WithFinalTimeout(5*time.Second)).(*Model)
	require.True(t, ok)
	return m
}

func TestTOnTheGoalPageCreatesATaskInTheGoalAndSelectsIt(t *testing.T) {
	tm, fake := goalFrame(t)
	typeText(tm, "New one")
	tm.Send(tea.KeyPressMsg{Code: tea.KeyEnter})
	require.Eventually(t, func() bool {
		c := fake.Calls()
		return slices.Contains(c, "new New one") && c[len(c)-1] == "list"
	}, 2*time.Second, 10*time.Millisecond)
	m := finishGoal(t, tm)
	assert.Empty(t, m.overlays)
	assert.Contains(t, ansi.Strip(m.render()), "▸ New one")
}

func TestAnEmptyTitleIsRefusedInTheDialog(t *testing.T) {
	tm, fake := goalFrame(t)
	tm.Send(tea.KeyPressMsg{Code: tea.KeyEnter})
	time.Sleep(200 * time.Millisecond)
	m := finishGoal(t, tm)
	assert.Len(t, m.overlays, 1)
	assert.Contains(t, ansi.Strip(m.render()), "the title is empty")
	assert.NotContains(t, fake.Calls(), "new ")
}
