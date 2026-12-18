package worklist_test

import (
	"errors"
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
	"github.com/eleonorayaya/utena/internal/tui"
	"github.com/eleonorayaya/utena/internal/tui/common"
	"github.com/eleonorayaya/utena/internal/tui/pages/worklist"
	"github.com/eleonorayaya/utena/internal/tui/store"
	"github.com/eleonorayaya/utena/internal/tui/store/projects"
	"github.com/eleonorayaya/utena/internal/tui/store/work"
	"github.com/eleonorayaya/utena/internal/tui/theme"
	"github.com/eleonorayaya/utena/internal/tui/tuitest"
)

func items() []api.WorkItem {
	return []api.WorkItem{
		{ID: "g1", Type: "goal", Status: "open", Title: "First goal"},
		{ID: "g2", Type: "goal", Status: "closed", Title: "Old goal"},
		{ID: "t1", Type: "task", Status: "in_progress", Title: "Build it", Parent: "g1"},
		{ID: "t2", Type: "task", Status: "open", Title: "Test it", Parent: "g1"},
		{ID: "t3", Type: "task", Status: "closed", Title: "Done it", Parent: "g1"},
		{ID: "g3", Type: "goal", Status: "open", Title: "Second goal"},
	}
}

func storeWith(l api.WorkListResponse, err error) *work.Store {
	s, _ := work.New(nil).Update(work.Listed{List: l, Err: err})
	return &s
}

// host runs the page as a program on a work store; sent is every message the page asked the frame to send.
func host(th *theme.Theme, s *work.Store, sent *[]tea.Msg) (*tuitest.Host, *worklist.Page) {
	ps := projects.New(nil)
	p := worklist.New(s, &ps, th)
	var page common.Page = p
	return &tuitest.Host{
		Theme: th,
		OnMsg: func(msg tea.Msg) tea.Cmd {
			var cmd tea.Cmd
			page, cmd = page.Update(msg)
			if cmd != nil && sent != nil {
				*sent = append(*sent, cmd())
			}
			return nil
		},
		Draw: func(*theme.Theme) string { return page.View() },
	}, p
}

func text(t *testing.T, s *work.Store, msgs ...tea.Msg) (string, []tea.Msg) {
	t.Helper()
	var sent []tea.Msg
	h, _ := host(tuitest.PlainTheme(), s, &sent)
	got, ok := tuitest.Run(t, h, 80, 12, append([]tea.Msg{tea.WindowSizeMsg{Width: 80, Height: 8}}, msgs...)...).(*tuitest.Host)
	require.True(t, ok)
	return ansi.Strip(got.Frame()), sent
}

func TestTheListIsOpenGoalsWithTheTasksUnderTheirGoalAndTheSelectionMarked(t *testing.T) {
	got, _ := text(t, storeWith(api.WorkListResponse{Items: items()}, nil), tuitest.Key('.'), tuitest.Key('j'))
	assert.Equal(t, "  First goal  open\n▸   Build it  in_progress\n    Test it  open\n  Second goal  open", tuitest.Trimmed(got))
}

func TestTheTitlesAndTheStateOfARowAreDrawnInTheirRoles(t *testing.T) {
	th := tuitest.RoleTheme()
	h, _ := host(th, storeWith(api.WorkListResponse{Items: items()}, nil), nil)
	got, ok := tuitest.Run(t, h, 80, 12, tea.WindowSizeMsg{Width: 80, Height: 8}, tuitest.Key('.')).(*tuitest.Host)
	require.True(t, ok)
	tuitest.RequireBold(t, th, got.Frame(), theme.RoleTextStrong, "First goal")
	tuitest.RequireFg(t, th, got.Frame(), theme.RoleTextSecondary, "Build it")
	tuitest.RequireFg(t, th, got.Frame(), theme.RoleTextMuted, "in_progress")
}

func TestRowsThatNeedMeAreMarked(t *testing.T) {
	s, _ := work.New(nil).Update(work.Identified{Principal: "owner"})
	it := items()
	it[3].Done, it[3].Approver = true, "owner" // t2
	s, _ = s.Update(work.Listed{List: api.WorkListResponse{Items: it}})
	got, _ := text(t, &s, tuitest.Key('.'))
	for _, l := range strings.Split(got, "\n") {
		assert.Equal(t, strings.Contains(l, "First goal") || strings.Contains(l, "Test it"), strings.Contains(l, "◆"), l)
	}
	assert.Equal(t, 2, strings.Count(got, "◆"), "the goal with the task under it, and the task")
}

func TestTheMarkSurvivesALongTitleAtANarrowWidth(t *testing.T) {
	s, _ := work.New(nil).Update(work.Identified{Principal: "owner"})
	it := []api.WorkItem{
		{ID: "g1", Type: "goal", Status: "open", Title: "Goal"},
		{ID: "t1", Type: "task", Status: "in_progress", Title: strings.Repeat("long ", 20), Parent: "g1", Done: true, Approver: "owner"},
	}
	s, _ = s.Update(work.Listed{List: api.WorkListResponse{Items: it}})
	h, _ := host(tuitest.PlainTheme(), &s, nil)
	got, ok := tuitest.Run(t, h, 46, 8, tea.WindowSizeMsg{Width: 46, Height: 8}, tuitest.Key('.')).(*tuitest.Host)
	require.True(t, ok)
	row := strings.Split(ansi.Strip(got.Frame()), "\n")[1]
	assert.LessOrEqual(t, ansi.StringWidth(row), 46)
	assert.True(t, strings.HasSuffix(row, "◆"), row)
}

func TestTasksAreHiddenUntilDotIsPressedAndClosedOnesStayHidden(t *testing.T) {
	s := storeWith(api.WorkListResponse{Items: items()}, nil)
	got, _ := text(t, s)
	assert.Contains(t, got, "First goal")
	assert.NotContains(t, got, "Build it")
	got, _ = text(t, s, tuitest.Key('.'))
	assert.Contains(t, got, "Build it")
	assert.NotContains(t, got, "Done it")
	got, _ = text(t, s, tuitest.Key('.'), tuitest.Key('.'))
	assert.NotContains(t, got, "Build it")
}

func TestTasksUnderAGoalAreInTheOrderOfTheGoalPage(t *testing.T) {
	l := api.WorkListResponse{Items: []api.WorkItem{
		{ID: "g1", Type: "goal", Status: "open", Title: "Goal"},
		{ID: "d", Type: "task", Status: "open", Title: "last", Parent: "g1", After: []string{"b"}},
		{ID: "o", Type: "task", Status: "open", Title: "plain", Parent: "g1"},
		{ID: "b", Type: "task", Status: "open", Title: "second", Parent: "g1", After: []string{"a"}},
		{ID: "p", Type: "task", Status: "in_progress", Title: "running", Parent: "g1"},
		{ID: "a", Type: "task", Status: "closed", Title: "done", Parent: "g1"},
	}}
	got, _ := text(t, storeWith(l, nil), tuitest.Key('.'))
	var titles []string
	for _, line := range strings.Split(got, "\n") {
		titles = append(titles, strings.Fields(strings.TrimPrefix(strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "▸")), ""))[0])
	}
	assert.Equal(t, []string{"Goal", "running", "plain", "second", "last"}, titles)
}

func TestJAndKMoveTheSelectionAndStopAtTheEnds(t *testing.T) {
	s := storeWith(api.WorkListResponse{Items: items()}, nil)
	got, _ := text(t, s, tuitest.Key('.'), tuitest.Key('j'), tuitest.Key('j'))
	assert.Contains(t, got, "▸   Test it")
	got, _ = text(t, s, tuitest.Key('k'))
	assert.Contains(t, got, "▸ First goal")
	got, _ = text(t, s, tuitest.Key('.'), tuitest.Key('j'), tuitest.Key('j'), tuitest.Key('j'), tuitest.Key('j'), tuitest.Key('j'))
	assert.Contains(t, got, "▸ Second goal")
}

func TestEnterAsksTheFrameToOpenTheSelectedItemByRouteAndID(t *testing.T) {
	s := storeWith(api.WorkListResponse{Items: items()}, nil)
	_, sent := text(t, s, tuitest.Key('.'), tuitest.Key('j'), tea.KeyPressMsg{Code: tea.KeyEnter})
	assert.Equal(t, []tea.Msg{common.OpenMsg{Route: "task", ID: "t1"}}, sent)
}

func TestLongListScrollsToKeepTheSelectionInView(t *testing.T) {
	var l api.WorkListResponse
	for _, id := range []string{"a", "b", "c", "d", "e", "f", "g", "h", "i", "j"} {
		l.Items = append(l.Items, api.WorkItem{ID: id, Type: "goal", Status: "open", Title: "goal " + id})
	}
	keys := make([]tea.Msg, 9)
	for i := range keys {
		keys[i] = tuitest.Key('j')
	}
	got, _ := text(t, storeWith(l, nil), keys...)
	assert.Contains(t, got, "▸ goal j")
}

func TestALongTitleIsCutToTheWidthAndDoesNotWrap(t *testing.T) {
	l := api.WorkListResponse{Items: []api.WorkItem{{ID: "g1", Type: "goal", Status: "open", Title: strings.Repeat("long ", 40)}}}
	got, _ := text(t, storeWith(l, nil))
	require.Len(t, strings.Split(got, "\n"), 1)
	assert.LessOrEqual(t, ansi.StringWidth(got), 80)
	assert.Contains(t, got, "…")
}

func TestLoadingAndEmptyAreShownPlainlyAndAFailureIsLeftToTheFrame(t *testing.T) {
	empty := work.New(nil)
	got, _ := text(t, &empty)
	assert.Equal(t, "Loading…", got)
	got, _ = text(t, storeWith(api.WorkListResponse{Items: items()[1:2]}, nil), tuitest.Key('j'), tea.KeyPressMsg{Code: tea.KeyEnter})
	assert.Equal(t, "No open goals.", got)
	got, _ = text(t, storeWith(api.WorkListResponse{}, errors.New("down")))
	assert.Equal(t, "", got)
}

func TestNOffersTheServersProjectsAndTitleEnterCreatesTheGoal(t *testing.T) {
	fake := tuitest.NewFakeWork(api.WorkListResponse{Items: []api.WorkItem{
		{ID: "g1", Type: "goal", Status: "open", Title: "First goal", Projects: []string{"ut"}},
	}})
	root := func(s *store.Stores, th *theme.Theme) common.Page { return worklist.New(s.Work, s.Projects, th) }
	tm := teatest.NewTestModel(t, tui.New(tui.Options{Root: root, Work: fake, Projects: tuitest.NewFakeProjects("ut", "other"), NoColor: true}), teatest.WithInitialTermSize(100, 30))
	teatest.WaitFor(t, tm.Output(), tuitest.Contains("First goal"))
	tm.Send(tuitest.Key('N'))
	// The dialog offers the projects the work list asked the server for, starting on the selected item's.
	teatest.WaitFor(t, tm.Output(), tuitest.Contains("Project"))
	for _, r := range "Ship it" {
		tm.Send(tuitest.Key(r))
	}
	// The project choice is shown with its arrows once focused, starting on the selected item's project.
	for range 3 {
		tm.Send(tea.KeyPressMsg{Code: tea.KeyTab})
	}
	teatest.WaitFor(t, tm.Output(), tuitest.Contains("◂ ut ▸"))
	tm.Send(tea.KeyPressMsg{Code: tea.KeyEnter})
	require.Eventually(t, func() bool { return slices.Contains(fake.Calls(), "new Ship it ") }, 2*time.Second, 10*time.Millisecond)
	tm.Send(tea.QuitMsg{})
	tm.WaitFinished(t, teatest.WithFinalTimeout(5*time.Second))
}

func TestTheKeyBarOffersNeedsYouAndNewGoalAsDifferentKeys(t *testing.T) {
	h, p := host(tuitest.PlainTheme(), storeWith(api.WorkListResponse{Items: items()}, nil), nil)
	_ = h
	var got []string
	for _, b := range p.Keys().ShortHelp() {
		got = append(got, b.Help().Key)
	}
	assert.Contains(t, got, "n")
	assert.Contains(t, got, "N")
}

func TestNOpensTheNewGoalDialogAndCreatedSelectsTheNewGoal(t *testing.T) {
	fake := tuitest.NewFakeWork(api.WorkListResponse{Items: []api.WorkItem{
		{ID: "g1", Type: "goal", Status: "open", Title: "First goal"},
		{ID: "g2", Type: "goal", Status: "open", Title: "Second goal"},
	}})
	root := func(s *store.Stores, th *theme.Theme) common.Page { return worklist.New(s.Work, s.Projects, th) }
	m := tui.New(tui.Options{Root: root, Work: fake, Projects: tuitest.NewFakeProjects("ut", "other"), NoColor: true})
	tm := teatest.NewTestModel(t, m, teatest.WithInitialTermSize(100, 30))
	teatest.WaitFor(t, tm.Output(), tuitest.Contains("First goal"))
	tm.Send(tuitest.Key('N'))
	teatest.WaitFor(t, tm.Output(), tuitest.Contains("New goal"))
	tm.Send(tea.KeyPressMsg{Code: tea.KeyEscape})
	tm.Send(work.Created{ID: "g2"})
	// Esc closes the dialog through a command, so the page shows again only once that has run: wait for it.
	teatest.WaitFor(t, tm.Output(), tuitest.Contains("▸ Second goal"))
	tm.Send(tea.QuitMsg{})
	tm.WaitFinished(t, teatest.WithFinalTimeout(5*time.Second))
	assert.Contains(t, ansi.Strip(m.View().Content), "▸ Second goal")
}

func TestAGoalArrivingAboveDoesNotMoveTheSelection(t *testing.T) {
	s := storeWith(api.WorkListResponse{Items: items()}, nil)
	p := worklist.New(s, &projects.Store{}, tuitest.PlainTheme())
	p.Update(tea.WindowSizeMsg{Width: 80, Height: 8})
	p.Update(work.Listed{List: api.WorkListResponse{Items: items()}})
	p.Update(tuitest.Key('j'))
	arrived := append([]api.WorkItem{{ID: "g0", Type: "goal", Status: "open", Title: "Arrived"}}, items()...)
	*s, _ = s.Update(work.Listed{List: api.WorkListResponse{Items: arrived}})
	p.Update(work.Listed{List: api.WorkListResponse{Items: arrived}})
	assert.Contains(t, ansi.Strip(p.View()), "▸ Second goal")
}
