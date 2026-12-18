package needs_test

import (
	"fmt"
	"slices"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/tui/common"
	"github.com/eleonorayaya/utena/internal/tui/pages/needs"
	"github.com/eleonorayaya/utena/internal/tui/store/work"
	"github.com/eleonorayaya/utena/internal/tui/theme"
	"github.com/eleonorayaya/utena/internal/tui/tuitest"
)

func items() []api.WorkItem {
	return []api.WorkItem{
		{ID: "g1", Type: "goal", Status: "open", Title: "First goal"},
		{ID: "t1", Type: "task", Status: "in_progress", Title: "Build it", Parent: "g1", Done: true, Approver: "owner"},
		{ID: "t2", Type: "task", Status: "in_progress", Title: "Test it", Parent: "g1", Done: true, Approver: "owner"},
		{ID: "t3", Type: "task", Status: "in_progress", Title: "Not done", Parent: "g1", Approver: "owner"},
		{ID: "t4", Type: "task", Status: "in_progress", Title: "Someone else's", Parent: "g1", Done: true, Approver: "other"},
	}
}

func storeWith(l []api.WorkItem) *work.Store {
	s, _ := work.New(nil).Update(work.Identified{Principal: "owner"})
	s, _ = s.Update(work.Listed{List: api.WorkListResponse{Items: l}})
	return &s
}

// text runs the page on s, sends the messages and returns what it drew and what it asked the frame to send.
func text(t *testing.T, s *work.Store, msgs ...tea.Msg) (string, []tea.Msg) {
	t.Helper()
	var sent []tea.Msg
	p := needs.New(s, tuitest.PlainTheme())
	var page common.Page = p
	h := &tuitest.Host{
		Theme: tuitest.PlainTheme(),
		OnMsg: func(msg tea.Msg) tea.Cmd {
			var cmd tea.Cmd
			page, cmd = page.Update(msg)
			if cmd != nil {
				sent = append(sent, cmd())
			}
			return nil
		},
		Draw: func(*theme.Theme) string { return page.View() },
	}
	got, ok := tuitest.Run(t, h, 80, 12, append([]tea.Msg{tea.WindowSizeMsg{Width: 80, Height: 8}}, msgs...)...).(*tuitest.Host)
	require.True(t, ok)
	return ansi.Strip(got.Frame()), sent
}

func TestListsTasksAwaitingMyApprovalEachWithItsGoal(t *testing.T) {
	got, _ := text(t, storeWith(items()))
	assert.Equal(t, "▸ Build it\n  First goal\n  Test it\n  First goal", got)
}

func TestAGoalWithAllTasksDoneIsListedAfterTheTasks(t *testing.T) {
	l := append(items(), api.WorkItem{ID: "g2", Type: "goal", Status: "open", Title: "Finished goal", TasksClosed: true})
	got, sent := text(t, storeWith(l), tuitest.Key('j'), tuitest.Key('j'), tea.KeyPressMsg{Code: tea.KeyEnter})
	assert.Contains(t, got, "▸ Finished goal")
	assert.Equal(t, []tea.Msg{common.OpenMsg{Route: "goal", ID: "g2"}}, sent)
}

func TestTheSelectedRowStaysInViewWhateverTheRowsHeights(t *testing.T) {
	var l []api.WorkItem
	for i := range 6 {
		l = append(l, api.WorkItem{ID: fmt.Sprintf("t%d", i), Type: "task", Status: "in_progress", Title: fmt.Sprintf("Task %d", i), Parent: "g0", Done: true, Approver: "owner"})
	}
	l = append(l, api.WorkItem{ID: "g0", Type: "goal", Status: "open", Title: "Goal 0"})
	for i := 1; i <= 8; i++ {
		l = append(l, api.WorkItem{ID: fmt.Sprintf("g%d", i), Type: "goal", Status: "open", Title: fmt.Sprintf("Goal %d", i), TasksClosed: true})
	}
	moves := make([]tea.Msg, 13)
	for i := range moves {
		moves[i] = tuitest.Key('j')
	}
	got, _ := text(t, storeWith(l), moves...)
	assert.Contains(t, got, "▸ Goal 8")
	assert.Contains(t, got, "  Goal 1\n", "a goal row takes one line, so more rows fit")
}

func TestANewArrivalIsMarkedAndTheSelectionStaysOnItsItemUntilTheNewOneIsSelected(t *testing.T) {
	s := storeWith(items()[:3])
	var page common.Page = needs.New(s, tuitest.PlainTheme())
	send := func(m tea.Msg) { page, _ = page.Update(m) }
	list := func(l []api.WorkItem) {
		*s, _ = s.Update(work.Listed{List: api.WorkListResponse{Items: l}})
		send(work.Listed{List: api.WorkListResponse{Items: l}})
	}
	send(tea.WindowSizeMsg{Width: 80, Height: 8})
	list(items()[:3])
	assert.NotContains(t, ansi.Strip(page.View()), "new", "nothing is new on the first list")
	send(tuitest.Key('j'))
	assert.Equal(t, "  Build it\n  First goal\n▸ Test it\n  First goal", ansi.Strip(page.View()), "nothing is new on the first list")

	arrival := api.WorkItem{ID: "t0", Type: "task", Status: "in_progress", Title: "Arrived", Parent: "g1", Done: true, Approver: "owner"}
	list(append([]api.WorkItem{arrival}, items()[:3]...))
	assert.Equal(t, "  Arrived  new\n  First goal\n  Build it\n  First goal\n▸ Test it\n  First goal", ansi.Strip(page.View()))

	list(append([]api.WorkItem{arrival}, items()[:3]...))
	assert.Contains(t, ansi.Strip(page.View()), "Arrived  new", "a refresh without change keeps the mark")

	send(tuitest.Key('k'))
	send(tuitest.Key('k'))
	assert.Equal(t, "▸ Arrived\n  First goal\n  Build it\n  First goal\n  Test it\n  First goal", ansi.Strip(page.View()), "selecting it clears the mark")
}

func TestTheHeaderCountIsTheNumberOfRows(t *testing.T) {
	assert.Equal(t, 2, work.NeedYou(*storeWith(items())))
}

func TestEnterOpensTheSelectedTask(t *testing.T) {
	_, sent := text(t, storeWith(items()), tuitest.Key('j'), tea.KeyPressMsg{Code: tea.KeyEnter})
	assert.Equal(t, []tea.Msg{common.OpenMsg{Route: "task", ID: "t2"}}, sent)
}

func TestNOpensTheNextTaskAndWrapsAround(t *testing.T) {
	_, sent := text(t, storeWith(items()), tuitest.Key('n'), tuitest.Key('n'))
	assert.Equal(t, []tea.Msg{common.OpenMsg{Route: "task", ID: "t2"}, common.OpenMsg{Route: "task", ID: "t1"}}, sent)
}

func TestLoadingAndNothingToDoAreShownPlainly(t *testing.T) {
	empty := work.New(nil)
	got, _ := text(t, &empty)
	assert.Equal(t, "Loading…", got)
	got, _ = text(t, storeWith(items()[:1]))
	assert.Equal(t, "Nothing needs you.", got)
}

func TestAMarkedRowThatLeavesTheListTakesItsMarkAndAReturnIsNewAgain(t *testing.T) {
	s := storeWith(items()[:2])
	var page common.Page = needs.New(s, tuitest.PlainTheme())
	list := func(l []api.WorkItem) {
		*s, _ = s.Update(work.Listed{List: api.WorkListResponse{Items: l}})
		page, _ = page.Update(work.Listed{List: api.WorkListResponse{Items: l}})
	}
	page, _ = page.Update(tea.WindowSizeMsg{Width: 80, Height: 8})
	list(items()[:2])
	list(items()[:3])
	assert.Contains(t, ansi.Strip(page.View()), "Test it  new")
	list(items()[:2])
	assert.NotContains(t, ansi.Strip(page.View()), "new")
	list(items()[:3])
	assert.Contains(t, ansi.Strip(page.View()), "Test it  new")
}

func TestWhenTheSelectedRowLeavesAndRowZeroIsANewArrivalItKeepsItsMark(t *testing.T) {
	s := storeWith(items()[:3])
	var page common.Page = needs.New(s, tuitest.PlainTheme())
	list := func(l []api.WorkItem) {
		*s, _ = s.Update(work.Listed{List: api.WorkListResponse{Items: l}})
		page, _ = page.Update(work.Listed{List: api.WorkListResponse{Items: l}})
	}
	page, _ = page.Update(tea.WindowSizeMsg{Width: 80, Height: 8})
	list(items()[:3])
	page, _ = page.Update(tuitest.Key('j'))
	arrival := api.WorkItem{ID: "t0", Type: "task", Status: "in_progress", Title: "Arrived", Parent: "g1", Done: true, Approver: "owner"}
	list([]api.WorkItem{arrival, items()[0], items()[1]})
	assert.Equal(t, "▸ Arrived  new\n  First goal\n  Build it\n  First goal", ansi.Strip(page.View()))
	page, _ = page.Update(tuitest.Key('j'))
	page, _ = page.Update(tuitest.Key('k'))
	assert.Contains(t, ansi.Strip(page.View()), "▸ Arrived\n", "moving onto the row clears it")
}

func arrivalAmong(t *testing.T, at int, keys ...rune) string {
	t.Helper()
	s := storeWith(items()[:3])
	var page common.Page = needs.New(s, tuitest.PlainTheme())
	list := func(l []api.WorkItem) {
		*s, _ = s.Update(work.Listed{List: api.WorkListResponse{Items: l}})
		page, _ = page.Update(work.Listed{List: api.WorkListResponse{Items: l}})
	}
	page, _ = page.Update(tea.WindowSizeMsg{Width: 80, Height: 8})
	list(items()[:3])
	arrival := api.WorkItem{ID: "t0", Type: "task", Status: "in_progress", Title: "Arrived", Parent: "g1", Done: true, Approver: "owner"}
	l := slices.Insert(slices.Clone(items()[1:3]), at, arrival)
	list(l)
	require.Contains(t, ansi.Strip(page.View()), "Arrived  new")
	for _, k := range keys {
		page, _ = page.Update(tuitest.Key(k))
	}
	return ansi.Strip(page.View())
}

func TestMovingDownOntoANewRowClearsItsMark(t *testing.T) {
	assert.NotContains(t, arrivalAmong(t, 2, 'j', 'j'), "new")
}

func TestNextOntoANewRowClearsItsMark(t *testing.T) {
	assert.NotContains(t, arrivalAmong(t, 1, 'n'), "new")
}

func TestARowArrivingAboveLeavesTheSelectionOnTheOldTopRowWithoutAKeyPress(t *testing.T) {
	got := arrivalAmong(t, 0)
	assert.Contains(t, got, "▸ Build it")
	assert.Contains(t, got, "  Arrived  new")
}
