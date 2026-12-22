package goalspage_test

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/tui/common"
	"github.com/eleonorayaya/utena/internal/tui/components/keybar"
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
		{ID: "g5", Type: "goal", Status: "open", Title: "Goal with a running task"},
		{ID: "t5", Type: "task", Status: "in_progress", Title: "Third", Parent: "g5"},
		{ID: "g6", Type: "goal", Status: "open", Title: "Quiet goal"},
		{ID: "g7", Type: "goal", Status: "open", Title: "Finished goal", TasksClosed: true},
	}
}

func drive(t *testing.T, msgs ...tea.Msg) (string, []tea.Msg) {
	t.Helper()
	s, _ := work.New(nil).Update(work.Identified{Principal: "owner"})
	s, _ = s.Update(work.Listed{List: api.WorkListResponse{Items: items()}})
	page := goalspage.New(&s, "h1", tuitest.PlainTheme())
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

func TestItListsEveryOpenGoalWithItsStateAndTaskCount(t *testing.T) {
	got, _ := drive(t)
	want := strings.Join([]string{
		"Goals",
		"",
		"",
		"▍ ◆ Review goal                             1 of 2",
		"",
		"  ◐ Running goal                            0 of 1",
		"",
		"  ‖ Paused goal                             0 of 0",
		"",
		"  ◐ Goal with a running task                0 of 1",
		"",
		"  ○ Quiet goal                              0 of 0",
		"",
		"  ◆ Finished goal                           0 of 0",
	}, "\n")
	assert.Equal(t, want, tuitest.Trimmed(got))
}

func TestTheKeyBarHasNoNavigationKeysButKeepsTheOthers(t *testing.T) {
	s, _ := work.New(nil).Update(work.Listed{List: api.WorkListResponse{Items: items()}})
	km := goalspage.New(&s, "h1", tuitest.PlainTheme()).Keys()
	var b keybar.Model
	b, _ = b.Update(tea.WindowSizeMsg{Width: 200, Height: 1})
	got := ansi.Strip(b.View(tuitest.PlainTheme(), "", km))
	assert.NotContains(t, got, "down")
	assert.NotContains(t, got, "up")
	assert.Contains(t, got, "open")
	assert.Contains(t, got, "back")
	var inFull []string
	for _, g := range km.FullHelp() {
		for _, x := range g {
			inFull = append(inFull, x.Help().Key)
		}
	}
	assert.Contains(t, inFull, "j")
}

func TestCShowsTheClosedGoalsInTheirOwnSectionAndHidesThem(t *testing.T) {
	got, _ := drive(t, tuitest.Key('c'))
	want := strings.Join([]string{
		"  ◆ Finished goal                           0 of 0",
		"",
		"",
		"Closed",
		"",
		"  ✓ Old goal                                1 of 1",
	}, "\n")
	assert.True(t, strings.HasSuffix(tuitest.Trimmed(got), want), got)
	got, _ = drive(t, tuitest.Key('c'), tuitest.Key('c'))
	assert.NotContains(t, got, "Old goal")
}

func TestJAndKMoveAndEnterOpensTheGoal(t *testing.T) {
	got, sent := drive(t, tuitest.Key('j'), tuitest.Key('j'), tuitest.Key('k'), tea.KeyPressMsg{Code: tea.KeyEnter})
	assert.Contains(t, got, "▍ ◐ Running goal")
	assert.Equal(t, []tea.Msg{common.OpenMsg{Route: "goal", ID: "g2"}}, sent)
}

func TestTheListScrollsToKeepTheSelectedGoalInView(t *testing.T) {
	var l []api.WorkItem
	for i := range 8 {
		l = append(l, api.WorkItem{ID: fmt.Sprintf("g%d", i), Type: "goal", Status: "open", Title: fmt.Sprintf("Goal %d", i)})
	}
	s, _ := work.New(nil).Update(work.Identified{Principal: "owner"})
	s, _ = s.Update(work.Listed{List: api.WorkListResponse{Items: l}})
	page := goalspage.New(&s, "h1", tuitest.PlainTheme())
	_, _ = page.Update(tea.WindowSizeMsg{Width: 50, Height: 5})
	view := func() string { return ansi.Strip(page.View()) }
	assert.Contains(t, view(), "Goal 0")
	for range 5 {
		_, _ = page.Update(tuitest.Key('j'))
	}
	got := view()
	rows := strings.Split(got, "\n")
	assert.Contains(t, rows[0], "Goal 3", "the window starts so the selected goal is the last one that fits")
	assert.Contains(t, rows[4], "▍ ○ Goal 5")
	assert.NotContains(t, got, "Goal 2")
}

func TestWOpensTheAgentFormForTheSelectedGoalOnTheDefaultHost(t *testing.T) {
	_, sent := drive(t, tuitest.Key('j'), tuitest.Key('w'))
	require.Len(t, sent, 1)
	show, ok := sent[0].(common.ShowMsg)
	require.True(t, ok)
	o, _ := show.Overlay.Update(tea.WindowSizeMsg{Width: 60, Height: 30})
	got := ansi.Strip(o.View(tuitest.PlainTheme()))
	assert.Contains(t, got, "New agent")
	assert.Contains(t, got, "g2")
	assert.Contains(t, got, "h1")
}

func TestXClosesTheSelectedGoalWithoutAConfirm(t *testing.T) {
	_, sent := drive(t, tuitest.Key('j'), tuitest.Key('j'), tuitest.Key('j'), tuitest.Key('j'), tuitest.Key('j'), tuitest.Key('x'))
	assert.Equal(t, []tea.Msg{work.DoneMsg{ID: "g7"}}, sent)
}

func TestXAndWDoNothingFromACloseUntilTheListIsReadAgain(t *testing.T) {
	fake := tuitest.NewFakeWork(api.WorkListResponse{Items: []api.WorkItem{
		{ID: "g1", Type: "goal", Status: "open", Title: "One", TasksClosed: true},
		{ID: "g2", Type: "goal", Status: "open", Title: "Two", TasksClosed: true},
	}})
	s, _ := work.New(fake).Update(work.Listed{List: fake.ListNow()})
	page := goalspage.New(&s, "h1", tuitest.PlainTheme())
	_, _ = page.Update(tea.WindowSizeMsg{Width: 50, Height: 20})
	press := func(k rune) tea.Cmd {
		_, cmd := page.Update(tuitest.Key(k))
		return cmd
	}
	ignored := func(when string) {
		t.Helper()
		assert.Nil(t, press('x'), "x "+when)
		assert.Nil(t, press('w'), "w "+when)
	}
	require.NotNil(t, press('x'))

	var cmd tea.Cmd
	s, cmd = s.Done("g1")
	ignored("while the close is in flight")
	_, _ = page.Update(tuitest.Key('j'))
	ignored("on another goal while the close is in flight")
	_, _ = page.Update(tuitest.Key('k'))

	answer := cmd()
	s, cmd = s.Update(answer)
	_, _ = page.Update(answer)
	assert.Contains(t, ansi.Strip(page.View()), "▍ ◆ Two")
	ignored("after the answer, before the list is read again")

	s, _ = s.Update(cmd())
	next := press('x')
	require.NotNil(t, next)
	assert.Equal(t, work.DoneMsg{ID: "g2"}, next())
	assert.NotNil(t, press('w'))
}

func TestARefusedCloseFreesTheKeys(t *testing.T) {
	fake := tuitest.NewFakeWork(api.WorkListResponse{Items: []api.WorkItem{{ID: "g1", Type: "goal", Status: "open", TasksClosed: true}}})
	fake.DoneErr = assert.AnError
	s, _ := work.New(fake).Update(work.Listed{List: fake.ListNow()})
	page := goalspage.New(&s, "h1", tuitest.PlainTheme())
	s, cmd := s.Done("g1")
	answer := cmd()
	s, _ = s.Update(answer)
	_, _ = page.Update(answer)
	_, again := page.Update(tuitest.Key('x'))
	assert.NotNil(t, again)
}

func TestTheCursorGoesToTheNeighbourOfAGoalThatClosedAndStaysOnOneThatDidNot(t *testing.T) {
	got, _ := drive(t, tuitest.Key('j'), work.Completed{ID: "g2"})
	assert.Contains(t, got, "▍ ‖ Paused goal")
	got, _ = drive(t, tuitest.Key('k'), tuitest.Key('j'), work.Completed{ID: "g2", Err: assert.AnError})
	assert.Contains(t, got, "▍ ◐ Running goal")
	last := []tea.Msg{tuitest.Key('j'), tuitest.Key('j'), tuitest.Key('j'), tuitest.Key('j'), tuitest.Key('j')}
	got, _ = drive(t, append(last, work.Completed{ID: "g7"})...)
	assert.Contains(t, got, "▍ ○ Quiet goal")
}

func TestWAndXAreOfferedOnlyWhereTheyWork(t *testing.T) {
	for name, c := range map[string]struct {
		goal         api.WorkItem
		start, close bool
	}{
		"open tasks":   {api.WorkItem{ID: "g1", Type: "goal", Status: "open"}, true, false},
		"tasks closed": {api.WorkItem{ID: "g1", Type: "goal", Status: "open", TasksClosed: true}, true, true},
		"assigned":     {api.WorkItem{ID: "g1", Type: "goal", Status: "open", TasksClosed: true, Assignee: "ws.lead"}, false, true},
		"closed":       {api.WorkItem{ID: "g1", Type: "goal", Status: "closed"}, false, false},
	} {
		t.Run(name, func(t *testing.T) {
			s, _ := work.New(nil).Update(work.Listed{List: api.WorkListResponse{Items: []api.WorkItem{c.goal}}})
			page := goalspage.New(&s, "h1", tuitest.PlainTheme())
			_, _ = page.Update(tuitest.Key('c'))
			var b keybar.Model
			b, _ = b.Update(tea.WindowSizeMsg{Width: 200, Height: 1})
			bar := ansi.Strip(b.View(tuitest.PlainTheme(), "", page.Keys()))
			_, w := page.Update(tuitest.Key('w'))
			_, x := page.Update(tuitest.Key('x'))
			assert.Equal(t, c.start, strings.Contains(bar, "w start work"), bar)
			assert.Equal(t, c.start, w != nil)
			assert.Equal(t, c.close, strings.Contains(bar, "x close"), bar)
			assert.Equal(t, c.close, x != nil)
		})
	}
}

func TestEscGoesBack(t *testing.T) {
	_, sent := drive(t, tea.KeyPressMsg{Code: tea.KeyEscape})
	assert.Equal(t, []tea.Msg{common.PopMsg{}}, sent)
}

func TestKeysOfAnEmptyListDoNothing(t *testing.T) {
	s, _ := work.New(nil).Update(work.Listed{})
	page := goalspage.New(&s, "h1", tuitest.PlainTheme())
	_, cmd := page.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	assert.Nil(t, cmd)
	require.Contains(t, ansi.Strip(page.View()), "No goals.")
}
