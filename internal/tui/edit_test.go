package tui

import (
	"errors"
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
	"github.com/eleonorayaya/utena/internal/tui/pages/taskpage"
	"github.com/eleonorayaya/utena/internal/tui/store"
	"github.com/eleonorayaya/utena/internal/tui/store/work"
	"github.com/eleonorayaya/utena/internal/tui/theme"
	"github.com/eleonorayaya/utena/internal/tui/tuitest"
)

// editFrame opens the page of a goal or a task, presses e and waits for the dialog.
func editFrame(t *testing.T, page func(*store.Stores, *theme.Theme) common.Page, fake *tuitest.FakeWork) *teatest.TestModel {
	t.Helper()
	tm := teatest.NewTestModel(t, New(Options{Root: page, Work: fake, NoColor: true}), teatest.WithInitialTermSize(100, 40))
	teatest.WaitFor(t, tm.Output(), tuitest.Contains("First"))
	tm.Send(tuitest.Key('e'))
	teatest.WaitFor(t, tm.Output(), tuitest.Contains("Edit "))
	return tm
}

func editFake() *tuitest.FakeWork {
	return tuitest.NewFakeWork(api.WorkListResponse{Items: []api.WorkItem{
		{ID: "g1", Type: "goal", Status: "open", Title: "A goal"},
		{ID: "t1", Type: "task", Status: "open", Title: "First", Parent: "g1", Description: "why"},
	}})
}

func goalPage(s *store.Stores, th *theme.Theme) common.Page {
	return goalpage.New("g1", s.Work, s.Artifacts, s.Agents, "", th)
}

func TestEOnTheGoalPageEditsTheGoalAndTheNewTitleShowsAfterTheRead(t *testing.T) {
	fake := editFake()
	tm := editFrame(t, goalPage, fake)
	typeText(tm, " 2")
	tm.Send(tea.KeyPressMsg{Code: tea.KeyEnter})
	require.Eventually(t, func() bool {
		c := fake.Calls()
		return slices.Contains(c, "edit g1 title=A goal 2") && c[len(c)-1] == "list"
	}, 2*time.Second, 10*time.Millisecond)
	m := finishGoal(t, tm)
	assert.Empty(t, m.overlays)
	assert.Contains(t, ansi.Strip(m.render()), "A goal 2")
}

func TestEOnTheTaskPageEditsTheTask(t *testing.T) {
	fake := editFake()
	tm := teatest.NewTestModel(t, New(Options{Root: func(s *store.Stores, th *theme.Theme) common.Page {
		return taskpage.New("t1", s.Work, s.Artifacts, s.Comments, s.Diff, th)
	}, Work: fake, NoColor: true}), teatest.WithInitialTermSize(100, 40))
	teatest.WaitFor(t, tm.Output(), tuitest.Contains("First"))
	tm.Send(tuitest.Key('e'))
	teatest.WaitFor(t, tm.Output(), tuitest.Contains("Edit t1"))
	typeText(tm, "!")
	tm.Send(tea.KeyPressMsg{Code: tea.KeyEnter})
	require.Eventually(t, func() bool { return slices.Contains(fake.Calls(), "edit t1 title=First!") }, 2*time.Second, 10*time.Millisecond)
	finishGoal(t, tm)
}

func TestEscClosesTheEditDialogWithoutEditing(t *testing.T) {
	fake := editFake()
	m := sized(New(Options{Root: goalPage, Work: fake, NoColor: true}), 100, 40)
	_, _ = m.Update(work.Listed{List: api.WorkListResponse{Items: []api.WorkItem{{ID: "g1", Type: "goal", Title: "A goal"}}}})
	deliver(m, send(m, "e"))
	require.Len(t, m.overlays, 1)
	deliver(m, send(m, "esc"))
	require.Len(t, m.overlays, 1, "the first esc leaves insert mode")
	deliver(m, send(m, "esc"))
	assert.Empty(t, m.overlays)
	assert.Empty(t, fake.Calls())
}

func TestARefusedEditShowsAToast(t *testing.T) {
	fake := editFake()
	fake.EditErr = errors.New("refused")
	tm := editFrame(t, goalPage, fake)
	typeText(tm, "!")
	tm.Send(tea.KeyPressMsg{Code: tea.KeyEnter})
	teatest.WaitFor(t, tm.Output(), tuitest.Contains("Could not edit A goal: refused"))
	finishGoal(t, tm)
}
