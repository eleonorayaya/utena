package goalspage_test

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/tui/common"
	"github.com/eleonorayaya/utena/internal/tui/pages/goalspage"
	"github.com/eleonorayaya/utena/internal/tui/store/work"
	"github.com/eleonorayaya/utena/internal/tui/tuitest"
)

func items() []api.WorkItem {
	return []api.WorkItem{
		{ID: "g1", Type: "goal", Status: "open", Title: "Review goal"},
		{ID: "t1", Type: "task", Status: "in_progress", Title: "Build it", Parent: "g1", Done: true, Approver: "owner"},
		{ID: "t2", Type: "task", Status: "closed", Title: "Done one", Parent: "g1"},
		{ID: "g2", Type: "goal", Status: "in_progress", Title: "Running goal"},
		{ID: "t3", Type: "task", Status: "in_progress", Title: "Second", Parent: "g2"},
		{ID: "g3", Type: "goal", Status: "paused", Title: "Paused goal"},
		{ID: "g4", Type: "goal", Status: "closed", Title: "Old goal"},
		{ID: "t4", Type: "task", Status: "closed", Title: "Old task", Parent: "g4"},
	}
}

func drive(t *testing.T, msgs ...tea.Msg) (string, []tea.Msg) {
	t.Helper()
	s, _ := work.New(nil).Update(work.Identified{Principal: "owner"})
	s, _ = s.Update(work.Listed{List: api.WorkListResponse{Items: items()}})
	page := goalspage.New(&s, tuitest.PlainTheme())
	_, _ = page.Update(tea.WindowSizeMsg{Width: 50, Height: 20})
	var sent []tea.Msg
	for _, m := range msgs {
		_, cmd := page.Update(m)
		if cmd != nil {
			sent = append(sent, cmd())
		}
	}
	return ansi.Strip(page.View()), sent
}

func TestItListsEveryOpenGoalWithItsStateTaskCountAndNeedsMark(t *testing.T) {
	got, _ := drive(t)
	want := strings.Join([]string{
		"▍ ○ Review goal                           ◆ 1 of 2",
		"  ◐ Running goal                            0 of 1",
		"  ‖ Paused goal                             0 of 0",
	}, "\n")
	assert.Equal(t, want, tuitest.Trimmed(got))
}

func TestCShowsAndHidesTheClosedGoals(t *testing.T) {
	got, _ := drive(t, tuitest.Key('c'))
	assert.Contains(t, got, "✓ Old goal")
	assert.Contains(t, got, "1 of 1")
	got, _ = drive(t, tuitest.Key('c'), tuitest.Key('c'))
	assert.NotContains(t, got, "Old goal")
}

func TestJAndKMoveAndEnterOpensTheGoal(t *testing.T) {
	got, sent := drive(t, tuitest.Key('j'), tuitest.Key('j'), tuitest.Key('k'), tea.KeyPressMsg{Code: tea.KeyEnter})
	assert.Contains(t, got, "▍ ◐ Running goal")
	assert.Equal(t, []tea.Msg{common.OpenMsg{Route: "goal", ID: "g2"}}, sent)
}

func TestEscGoesBack(t *testing.T) {
	_, sent := drive(t, tea.KeyPressMsg{Code: tea.KeyEscape})
	assert.Equal(t, []tea.Msg{common.PopMsg{}}, sent)
}

func TestKeysOfAnEmptyListDoNothing(t *testing.T) {
	s, _ := work.New(nil).Update(work.Listed{})
	page := goalspage.New(&s, tuitest.PlainTheme())
	_, cmd := page.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	assert.Nil(t, cmd)
	require.Contains(t, ansi.Strip(page.View()), "No goals.")
}
