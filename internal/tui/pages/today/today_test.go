package today_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/tui/common"
	"github.com/eleonorayaya/utena/internal/tui/pages/today"
	"github.com/eleonorayaya/utena/internal/tui/store/agents"
	"github.com/eleonorayaya/utena/internal/tui/store/projects"
	"github.com/eleonorayaya/utena/internal/tui/store/work"
	"github.com/eleonorayaya/utena/internal/tui/theme"
	"github.com/eleonorayaya/utena/internal/tui/tuitest"
)

func ago(d time.Duration) *time.Time { t := time.Now().Add(-d); return &t }

func items() []api.WorkItem {
	return []api.WorkItem{
		{ID: "g1", Type: "goal", Status: "open", Title: "Review goal"},
		{ID: "t1", Type: "task", Status: "in_progress", Title: "Build it", Parent: "g1", Done: true, Approver: "owner", Notes: "Done by a.b: PR 1", UpdatedAt: ago(2 * time.Hour)},
		{ID: "g2", Type: "goal", Status: "in_progress", Title: "Running goal", Assignee: "ws-lead.lead"},
		{ID: "t2", Type: "task", Status: "closed", Title: "First", Parent: "g2"},
		{ID: "t3", Type: "task", Status: "in_progress", Title: "Second", Parent: "g2", Assignee: "ws-x.impl", UpdatedAt: ago(12 * time.Minute)},
		{ID: "g3", Type: "goal", Status: "open", Title: "Quiet goal"},
		{ID: "t4", Type: "task", Status: "open", Title: "Todo", Parent: "g3"},
		{ID: "t5", Type: "task", Status: "closed", Title: "Finished", Parent: "g3"},
		{ID: "g4", Type: "goal", Status: "paused", Title: "Paused goal"},
		{ID: "g5", Type: "goal", Status: "closed", Title: "Old goal"},
	}
}

func storeWith(l []api.WorkItem) *work.Store {
	s, _ := work.New(nil).Update(work.Identified{Principal: "owner"})
	s, _ = s.Update(work.Listed{List: api.WorkListResponse{Items: l}})
	return &s
}

// run drives the page with the messages and returns what it drew, stripped, and what it asked the frame to send.
func run(t *testing.T, th *theme.Theme, s *work.Store, a *agents.Store, w, h int, msgs ...tea.Msg) (string, []tea.Msg) {
	t.Helper()
	var sent []tea.Msg
	ps := projects.New(nil)
	var page common.Page = today.New(s, a, &ps, th)
	host := &tuitest.Host{
		Theme: th,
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
	got, ok := tuitest.Run(t, host, w, h+4, append([]tea.Msg{tea.WindowSizeMsg{Width: w, Height: h}}, msgs...)...).(*tuitest.Host)
	require.True(t, ok)
	return got.Frame(), sent
}

func text(t *testing.T, s *work.Store, msgs ...tea.Msg) (string, []tea.Msg) {
	t.Helper()
	got, sent := run(t, tuitest.PlainTheme(), s, &agents.Store{}, 60, 30, msgs...)
	return ansi.Strip(got), sent
}

func TestTheThreeSectionsListWhatNeedsMeTheGoalsInProgressAndTheRest(t *testing.T) {
	got, _ := text(t, storeWith(items()))
	want := strings.Join([]string{
		"Needs you",
		"",
		"▍ ◆ Build it   Review goal                                2h",
		"    Done by a.b: PR 1",
		"",
		"In progress",
		"",
		"  ◐ Running goal                                      1 of 2",
		"    ws-x.impl on Second · 12m",
		"",
		"Open goals",
		"",
		"  ○ Review goal",
		"  ○ Quiet goal",
		"    ○ Todo",
		"  ‖ Paused goal · paused",
	}, "\n")
	assert.Equal(t, want, tuitest.Trimmed(got))
}

func TestAGoalWithAllTasksDoneNeedsMeAndEnterOpensIt(t *testing.T) {
	l := []api.WorkItem{
		{ID: "g1", Type: "goal", Status: "open", Title: "Finished goal", TasksClosed: true},
		{ID: "t1", Type: "task", Status: "closed", Parent: "g1"},
		{ID: "t2", Type: "task", Status: "closed", Parent: "g1"},
	}
	got, sent := text(t, storeWith(l), tea.KeyPressMsg{Code: tea.KeyEnter})
	assert.Contains(t, got, "◆ Finished goal")
	assert.Contains(t, got, "All 2 tasks done · add tasks or mark the goal done")
	assert.Equal(t, []tea.Msg{common.OpenMsg{Route: "goal", ID: "g1"}}, sent)
}

func TestJAndKMoveThroughEveryItemAndEnterOpensTheSelectedOne(t *testing.T) {
	got, sent := text(t, storeWith(items()), tuitest.Key('j'), tuitest.Key('j'), tuitest.Key('j'), tuitest.Key('j'), tuitest.Key('k'), tea.KeyPressMsg{Code: tea.KeyEnter})
	assert.Contains(t, got, "▍ ○ Quiet goal")
	assert.Equal(t, []tea.Msg{common.OpenMsg{Route: "goal", ID: "g3"}}, sent)
	_, sent = text(t, storeWith(items()), tuitest.Key('j'), tuitest.Key('j'), tuitest.Key('j'), tuitest.Key('j'), tea.KeyPressMsg{Code: tea.KeyEnter})
	assert.Equal(t, []tea.Msg{common.OpenMsg{Route: "task", ID: "t4"}}, sent, "a task of an open goal opens as a task")
}

func TestNSelectsTheNextItemThatNeedsMeOpensItAndWraps(t *testing.T) {
	l := append(items(), api.WorkItem{ID: "t6", Type: "task", Status: "in_progress", Title: "Also done", Parent: "g1", Done: true, Approver: "owner"})
	got, sent := text(t, storeWith(l), tuitest.Key('n'))
	assert.Contains(t, got, "▍ ◆ Also done")
	assert.Equal(t, []tea.Msg{common.OpenMsg{Route: "task", ID: "t6"}}, sent)
	got, sent = text(t, storeWith(l), tuitest.Key('n'), tuitest.Key('n'))
	assert.Contains(t, got, "▍ ◆ Build it")
	assert.Equal(t, common.OpenMsg{Route: "task", ID: "t1"}, sent[1])
	got, _ = text(t, storeWith(l), tuitest.Key('j'), tuitest.Key('j'), tuitest.Key('n'))
	assert.Contains(t, got, "▍ ◆ Build it", "from outside the section, the first")
}

func TestAnItemThatArrivesNeedingMeIsMarkedNewUntilSelected(t *testing.T) {
	task := func(id string) api.WorkItem {
		return api.WorkItem{ID: id, Type: "task", Status: "in_progress", Title: "Task " + id, Done: true, Approver: "owner"}
	}
	s := storeWith(nil)
	ps := projects.New(nil)
	var page common.Page = today.New(s, &agents.Store{}, &ps, tuitest.PlainTheme())
	page, _ = page.Update(tea.WindowSizeMsg{Width: 60, Height: 30})
	// The frame applies a list to the store, then hands it to the page.
	list := func(its ...api.WorkItem) {
		l := work.Listed{List: api.WorkListResponse{Items: its}}
		*s, _ = s.Update(l)
		page, _ = page.Update(l)
	}
	list(task("a"))
	assert.NotContains(t, page.View(), "new", "the first read marks nothing")
	list(task("b"), task("a"))
	assert.Regexp(t, "Task b +new", page.View())
	assert.NotRegexp(t, "Task a +new", page.View())
	assert.Contains(t, ansi.Strip(page.View()), "▍ ◆ Task a", "B sorts first, the bar stays on A")
	page, _ = page.Update(tuitest.Key('k'))
	assert.NotContains(t, page.View(), "new", "selecting it clears the mark")
}

func TestTheAgentLineNamesTheRunningTasksAgentAndMarksItBlocked(t *testing.T) {
	a, _ := agents.New(nil).Update(agents.Listed{Agents: []agents.Agent{{Workspace: "ws-x", Name: "impl", State: "blocked"}, {Workspace: "ws-lead", Name: "lead", State: "idle"}}})
	l := []api.WorkItem{
		{ID: "g1", Type: "goal", Status: "in_progress", Title: "One", Assignee: "ws-lead.lead"},
		{ID: "t1", Type: "task", Status: "in_progress", Title: "Build", Parent: "g1", Assignee: "ws-x.impl"},
		{ID: "t2", Type: "task", Status: "in_progress", Title: "Test", Parent: "g1", Assignee: "ws-y.other"},
		{ID: "g2", Type: "goal", Status: "open", Title: "Two"},
		{ID: "t3", Type: "task", Status: "in_progress", Title: "Run", Parent: "g2", Assignee: "ws-lead.lead"},
	}
	got, _ := run(t, tuitest.PlainTheme(), storeWith(l), &a, 60, 30)
	got = ansi.Strip(got)
	assert.Contains(t, got, "! ws-x.impl on Build", "the blocked check is on the task's agent, not the goal's")
	assert.Contains(t, got, "  ws-lead.lead on Run")
	assert.NotContains(t, got, "! ws-lead.lead")
	assert.Equal(t, 2, strings.Count(got, "◐"), "two goals in progress, the first with two running tasks")
	got, _ = run(t, tuitest.PlainTheme(), storeWith([]api.WorkItem{{ID: "g", Type: "goal", Status: "open", Title: "G"}, {ID: "t", Type: "task", Status: "in_progress", Title: "Run", Parent: "g"}}), &a, 60, 30)
	assert.Contains(t, ansi.Strip(got), "\n    on Run", "no assignee, no leading space")
}

func TestTheOpenGoalsTasksAreInTheOrderOfTheGoalPage(t *testing.T) {
	task := func(id string, after ...string) api.WorkItem {
		return api.WorkItem{ID: id, Type: "task", Status: "open", Title: "task " + id, Parent: "g1", After: after}
	}
	l := []api.WorkItem{{ID: "g1", Type: "goal", Status: "open", Title: "Goal"}, task("d", "b"), task("o"), task("b", "a"), task("a")}
	got, _ := text(t, storeWith(l))
	var titles []string
	for _, line := range strings.Split(got, "\n")[2:] {
		titles = append(titles, strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "▍")))
	}
	assert.Equal(t, []string{"○ Goal", "○ task o", "○ task a", "! task b", "! task d"}, titles)
}

func TestAtPhoneWidthEveryRowFitsAndTheCountAndAgeStay(t *testing.T) {
	long := strings.Repeat("long title ", 8)
	l := []api.WorkItem{
		{ID: "g1", Type: "goal", Status: "open", Title: "A goal with a rather long title indeed"},
		{ID: "t1", Type: "task", Status: "in_progress", Title: long, Parent: "g1", Done: true, Approver: "owner", Notes: "Done by a.b: " + long, UpdatedAt: ago(2 * time.Hour)},
		{ID: "g2", Type: "goal", Status: "in_progress", Title: long},
		{ID: "t2", Type: "task", Status: "in_progress", Title: long, Parent: "g2", Assignee: "ws-x.impl"},
	}
	got, _ := run(t, tuitest.PlainTheme(), storeWith(l), &agents.Store{}, 46, 30)
	rows := strings.Split(ansi.Strip(got), "\n")
	for _, r := range rows {
		assert.LessOrEqual(t, ansi.StringWidth(r), 46, r)
	}
	assert.True(t, strings.HasSuffix(rows[2], "2h"), rows[2])
	assert.True(t, strings.HasSuffix(rows[7], "0 of 1"), rows[7])
}

func TestShiftNOpensTheNewGoalDialog(t *testing.T) {
	_, sent := text(t, storeWith(items()), tea.KeyPressMsg{Code: 'N', Text: "N"})
	require.Len(t, sent, 1)
	_, ok := sent[0].(common.ShowMsg)
	assert.True(t, ok)
}

func TestTheSelectedItemStaysInViewAndTheSectionsAreDrawnInTheirRoles(t *testing.T) {
	var l []api.WorkItem
	for i := range 10 {
		l = append(l, api.WorkItem{ID: fmt.Sprintf("g%d", i), Type: "goal", Status: "open", Title: fmt.Sprintf("Goal %d", i)})
	}
	var moves []tea.Msg
	for range 9 {
		moves = append(moves, tuitest.Key('j'))
	}
	got, _ := text(t, storeWith(l), moves...)
	assert.Contains(t, got, "▍ ○ Goal 9")

	th := tuitest.RoleTheme()
	frame, _ := run(t, th, storeWith(items()), &agents.Store{}, 60, 30)
	tuitest.RequireBold(t, th, frame, theme.RoleTextStrong, "Needs you")
	tuitest.RequireBold(t, th, frame, theme.RoleTextStrong, "Build it")
	tuitest.RequireFg(t, th, frame, theme.RoleTextMuted, "Review goal")
	tuitest.RequireFg(t, th, frame, theme.RoleTextFaint, "Paused goal · paused")
}
