package tui

import (
	"slices"
	"strings"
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
	return tm, fake
}

func typeText(tm *teatest.TestModel, s string) {
	for _, r := range s {
		tm.Send(tuitest.Key(r))
	}
}

func TestTOnTheGoalPageCreatesATaskInTheGoalAndSelectsIt(t *testing.T) {
	tm, fake := goalFrame(t)
	tm.Send(tuitest.Key('t'))
	typeText(tm, "New one")
	tm.Send(tea.KeyPressMsg{Code: tea.KeyTab})
	typeText(tm, "Why")
	tm.Send(tea.KeyPressMsg{Code: tea.KeyTab})
	typeText(tm, "Done when")
	tm.Send(tea.KeyPressMsg{Code: tea.KeyTab})
	typeText(tm, "t1")
	tm.Send(tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl})
	teatest.WaitFor(t, tm.Output(), tuitest.Contains("Create this item?"))
	tm.Send(tuitest.Key('y'))
	require.Eventually(t, func() bool {
		c := fake.Calls()
		return slices.Contains(c, "new New one") && c[len(c)-1] == "list"
	}, 2*time.Second, 10*time.Millisecond)
	tm.Send(tea.QuitMsg{})
	m, ok := tm.FinalModel(t, teatest.WithFinalTimeout(5*time.Second)).(*Model)
	require.True(t, ok)
	assert.Contains(t, ansi.Strip(m.render()), "▸ New one")
	assert.Equal(t, "new New one", fake.Calls()[len(fake.Calls())-2])
}

func TestAnEmptyTitleIsRefusedInPlace(t *testing.T) {
	tm, fake := goalFrame(t)
	tm.Send(tuitest.Key('t'))
	tm.Send(tea.KeyPressMsg{Code: tea.KeyEnter})
	time.Sleep(200 * time.Millisecond)
	tm.Send(tea.QuitMsg{})
	m, ok := tm.FinalModel(t, teatest.WithFinalTimeout(5*time.Second)).(*Model)
	require.True(t, ok)
	assert.Empty(t, m.overlays)
	assert.NotContains(t, strings.Join(fake.Calls(), ","), "new")
	assert.Contains(t, ansi.Strip(m.render()), "the title is empty")
}
