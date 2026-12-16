package taskpage_test

import (
	"slices"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/tui/common"
	"github.com/eleonorayaya/utena/internal/tui/pages/taskpage"
	"github.com/eleonorayaya/utena/internal/tui/store/work"
	"github.com/eleonorayaya/utena/internal/tui/theme"
	"github.com/eleonorayaya/utena/internal/tui/tuitest"
)

func items() []api.WorkItem {
	return []api.WorkItem{
		{ID: "g1", Type: "goal", Status: "open", Title: "First goal", Description: "Make it work."},
		{ID: "t1", Type: "task", Status: "closed", Title: "Build it", Parent: "g1"},
		{ID: "t2", Type: "task", Status: "open", Title: "Test it", Parent: "g1", After: []string{"t1"}, Description: "Run the tests.", Acceptance: "They pass."},
		{ID: "t3", Type: "task", Status: "open", Title: "Ship it", Parent: "g1", After: []string{"t2"}},
		{ID: "t4", Type: "task", Status: "in_review", Title: "Review it", Parent: "g1", Notes: "1. Done: PR 13", Done: true, Approver: "owner"},
	}
}

func host(th *theme.Theme, id string, sent *[]tea.Msg) *tuitest.Host {
	s, _ := work.New(nil).Update(work.Identified{Principal: "owner"})
	s, _ = s.Update(work.Listed{List: api.WorkListResponse{Items: items()}})
	var page common.Page = taskpage.New(id)
	c := common.Context{Theme: th, Work: s}
	return &tuitest.Host{
		Theme: th,
		OnMsg: func(msg tea.Msg) tea.Cmd {
			var cmd tea.Cmd
			page, cmd = page.Update(msg, c)
			if cmd != nil && sent != nil {
				*sent = append(*sent, cmd())
			}
			return nil
		},
		Draw: func(t *theme.Theme) string { return page.View(common.Context{Theme: t, Work: s}) },
	}
}

func text(t *testing.T, id string, msgs ...tea.Msg) (string, []tea.Msg) {
	t.Helper()
	var sent []tea.Msg
	got, ok := tuitest.Run(t, host(tuitest.PlainTheme(), id, &sent), 80, 30, append([]tea.Msg{tea.WindowSizeMsg{Width: 80, Height: 28}}, msgs...)...).(*tuitest.Host)
	require.True(t, ok)
	return ansi.Strip(got.Frame()), sent
}

func TestTaskPageGolden(t *testing.T) {
	tuitest.Golden(t, "task", host(tuitest.Theme(), "t2", nil), tea.WindowSizeMsg{Width: 80, Height: 28})
}

func TestTheTaskShowsItsGoalDetailsNotesAndWhatBlocksIt(t *testing.T) {
	got, _ := text(t, "t2")
	assert.Contains(t, got, "Goal: First goal")
	assert.Contains(t, got, "Blocked by\nt1 Build it (closed)")
	assert.Contains(t, got, "Run the tests.")
	assert.Contains(t, got, "They pass.")
	got, _ = text(t, "t4")
	assert.Contains(t, got, "Notes\n1. Done: PR 13")
}

func TestEscAndBGoBack(t *testing.T) {
	for _, k := range []tea.Msg{tea.KeyPressMsg{Code: tea.KeyEscape}, tuitest.Key('b')} {
		_, sent := text(t, "t2", k)
		assert.Equal(t, []tea.Msg{common.PopMsg{}}, sent)
	}
}

func TestSSendsBackATaskWaitingForReviewWithTheTypedReason(t *testing.T) {
	got, sent := text(t, "t4", tuitest.Key('s'), tuitest.Key('q'), tuitest.Key(' '), tuitest.Key('x'), tuitest.Key('y'), tea.KeyPressMsg{Code: tea.KeyBackspace}, tea.KeyPressMsg{Code: tea.KeyEnter})
	assert.Equal(t, []tea.Msg{work.SendBackMsg{ID: "t4", Reason: "q x"}}, sent)
	assert.NotContains(t, got, "Send back:")
}

func TestTheReasonFieldShowsInPlaceAndEscClosesIt(t *testing.T) {
	got, _ := text(t, "t4", tuitest.Key('s'), tuitest.Key('n'), tuitest.Key('o'))
	assert.Contains(t, got, "Send back: no▌")
	got, sent := text(t, "t4", tuitest.Key('s'), tuitest.Key('n'), tea.KeyPressMsg{Code: tea.KeyEscape})
	assert.NotContains(t, got, "Send back:")
	assert.Empty(t, sent)
}

func TestAnEmptyReasonIsNotSent(t *testing.T) {
	got, sent := text(t, "t4", tuitest.Key('s'), tuitest.Key(' '), tea.KeyPressMsg{Code: tea.KeyEnter})
	assert.Empty(t, sent)
	assert.Contains(t, got, "Send back:")
}

func TestSDoesNothingOnATaskNotWaitingForReview(t *testing.T) {
	got, sent := text(t, "t2", tuitest.Key('s'))
	assert.NotContains(t, got, "Send back:")
	assert.Empty(t, sent)
}

func TestATaskTheStoreDoesNotHaveIsSaidPlainly(t *testing.T) {
	got, _ := text(t, "gone")
	assert.Equal(t, "No task gone.", got)
}

func TestAApprovesATaskWaitingForReviewAndNoOtherTask(t *testing.T) {
	_, sent := text(t, "t4", tuitest.Key('a'))
	assert.Equal(t, []tea.Msg{work.ApproveMsg{ID: "t4"}}, sent)
	_, sent = text(t, "t2", tuitest.Key('a'))
	assert.Empty(t, sent)
}

func TestTheKeyBarOffersApproveOnlyOnATaskAwaitingMe(t *testing.T) {
	for id, want := range map[string]bool{"t4": true, "t2": false} {
		page := taskpage.New(id)
		s, _ := work.New(nil).Update(work.Identified{Principal: "owner"})
		s, _ = s.Update(work.Listed{List: api.WorkListResponse{Items: items()}})
		var names []string
		for _, b := range page.Keys(common.Context{Theme: tuitest.PlainTheme(), Work: s}).ShortHelp() {
			names = append(names, b.Help().Desc)
		}
		assert.Equal(t, want, slices.Contains(names, "approve"), id)
	}
}
