package today_test

import (
	"fmt"
	"slices"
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
	var page common.Page = today.New(s, a, &ps, "", th)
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
		"",
		"",
		"Needs you",
		"",
		"▍ ◆ Build it  t1   Review goal                            2h",
		"    PR 1",
		"",
		"",
		"In progress",
		"",
		"  ◐ Running goal                                      1 of 2",
		"    ws-x.impl on Second · 12m",
		"",
		"",
		"Open goals",
		"",
		"  ◆ Review goal                                       0 of 1",
		"",
		"  ○ Quiet goal                                        1 of 2",
		"    ○ Todo",
		"",
		"  ‖ Paused goal · paused                              0 of 0",
	}, "\n")
	assert.Equal(t, want, tuitest.Trimmed(got))
}

func TestAnOpenGoalRowKeepsItsCountOnAPhoneAndAPausedGoalShowsThatItNeedsMe(t *testing.T) {
	l := items()
	l[5].Title = "A quiet goal with a title longer than a phone is wide"
	l = append(l, api.WorkItem{ID: "t6", Type: "task", Status: "in_progress", Title: "Check it", Parent: "g4", Done: true, Approver: "owner"})
	got, _ := run(t, tuitest.PlainTheme(), storeWith(l), &agents.Store{}, 43, 40)
	assert.Regexp(t, `(?m)^  ○ A quiet goal .*…  1 of 2$`, ansi.Strip(got))
	assert.Regexp(t, `(?m)^  ◆ Paused goal · paused +0 of 1$`, ansi.Strip(got))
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
	var page common.Page = today.New(s, &agents.Store{}, &ps, "", tuitest.PlainTheme())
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
	assert.Regexp(t, "Task b  b +new", page.View())
	assert.NotRegexp(t, "Task a  a +new", page.View())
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
	for _, line := range strings.Split(got, "\n")[4:] {
		titles = append(titles, strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "▍")))
	}
	assert.Equal(t, []string{"○ Goal                                              0 of 4", "○ task o", "○ task a", "! task b", "! task d"}, titles)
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
	assert.True(t, strings.HasSuffix(rows[4], "2h"), rows[4])
	i := slices.IndexFunc(rows, func(r string) bool { return strings.Contains(r, "0 of 1") })
	require.GreaterOrEqual(t, i, 0)
	assert.True(t, strings.HasSuffix(rows[i], "0 of 1"), rows[i])
}

func TestAtPhoneWidthTheNeedsRowShowsTheNoteWithoutTheAgentAndTheGoal(t *testing.T) {
	l := []api.WorkItem{
		{ID: "g1", Type: "goal", Status: "open", Title: "Goal title here"},
		{ID: "t1", Type: "task", Status: "in_progress", Title: "A task with a fairly long title", Parent: "g1", Done: true, Approver: "owner", Notes: "Done by tui-keybar-nav.impl: PR https://x/1", UpdatedAt: ago(2 * time.Hour)},
	}
	got, _ := run(t, tuitest.PlainTheme(), storeWith(l), &agents.Store{}, 46, 30)
	s := ansi.Strip(got)
	assert.Contains(t, s, "    PR https://x/1")
	assert.Contains(t, s, "Goal title here")
	assert.NotContains(t, s, "Done by")
	assert.NotContains(t, s, "tui-keybar-nav")
}

func TestTheNeedsRowShowsTheWorkIDMutedAtEveryWidth(t *testing.T) {
	long := strings.Repeat("long title ", 8)
	l := []api.WorkItem{
		{ID: "g1", Type: "goal", Status: "open", Title: "Goal title here"},
		{ID: "ut-14.1", Type: "task", Status: "in_progress", Title: long, Parent: "g1", Done: true, Approver: "owner", Notes: "Done by a.b: PR 1", UpdatedAt: ago(2 * time.Hour)},
	}
	for _, w := range []int{120, 80, 46} {
		got, _ := run(t, tuitest.PlainTheme(), storeWith(l), &agents.Store{}, w, 30)
		rows := strings.Split(ansi.Strip(got), "\n")
		i := slices.IndexFunc(rows, func(r string) bool { return strings.Contains(r, "◆ long title") })
		require.GreaterOrEqual(t, i, 0, w)
		assert.Contains(t, rows[i], "  ut-14.1", w)
		assert.LessOrEqual(t, ansi.StringWidth(rows[i]), w, w)
		assert.True(t, strings.HasSuffix(rows[i], "2h"), "the age stays at the right: %q", rows[i])
	}
}

func TestALongTitleIsCutToAnEllipsisWithTwoCellsBeforeTheAgeOrCount(t *testing.T) {
	long := strings.Repeat("a long title ", 30)
	l := []api.WorkItem{
		{ID: "g1", Type: "goal", Status: "open", Title: "Goal"},
		{ID: "t1", Type: "task", Status: "in_progress", Title: long, Parent: "g1", Done: true, Approver: "owner", Notes: "Done by a.b: PR 1", UpdatedAt: ago(2 * time.Hour)},
		{ID: "g2", Type: "goal", Status: "in_progress", Title: long},
		{ID: "t2", Type: "task", Status: "closed", Title: "x", Parent: "g2"},
	}
	for _, w := range []int{46, 120, 210} {
		got, _ := run(t, tuitest.PlainTheme(), storeWith(l), &agents.Store{}, w, 30)
		var checked int
		for _, r := range strings.Split(ansi.Strip(got), "\n") {
			for _, end := range []string{"2h", "1 of 1"} {
				if strings.Contains(r, "a long title") && strings.HasSuffix(r, end) {
					checked++
					assert.Equal(t, w, ansi.StringWidth(r), r)
					assert.Regexp(t, "…  ([^ ]+  )?"+end+"$", r, "an ellipsis, two cells, then the work ID if any, two cells, the right side")
				}
			}
		}
		assert.Equal(t, 2, checked, "the Needs you row and the goal row at %d", w)
	}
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

var space = tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}

func twoAwaiting() []api.WorkItem {
	return append(items(), api.WorkItem{ID: "t6", Type: "task", Status: "in_progress", Title: "Also done", Parent: "g1", Done: true, Approver: "owner"})
}

// batch is the messages a command sends: one, or those of a batch.
func batch(cmd tea.Cmd) []tea.Msg {
	msg := cmd()
	if b, ok := msg.(tea.BatchMsg); ok {
		var out []tea.Msg
		for _, c := range b {
			out = append(out, c())
		}
		return out
	}
	return []tea.Msg{msg}
}

func newPage(l []api.WorkItem) common.Page {
	ps := projects.New(nil)
	var page common.Page = today.New(storeWith(l), &agents.Store{}, &ps, "", tuitest.PlainTheme())
	page, _ = page.Update(tea.WindowSizeMsg{Width: 60, Height: 30})
	return page
}

func helps(p common.Page) []string {
	var out []string
	for _, b := range p.Keys().ShortHelp() {
		out = append(out, b.Help().Key+" "+b.Help().Desc)
	}
	return out
}

func TestSpaceMarksATaskThatNeedsMeAndTheKeyBarActsOnTheMarked(t *testing.T) {
	page := newPage(twoAwaiting())
	assert.NotContains(t, helps(page), "a approve (1 marked)")
	page, _ = page.Update(space)
	page, _ = page.Update(tuitest.Key('j'))
	page, _ = page.Update(space)
	assert.Equal(t, []string{"space select", "a approve (2 marked)", "s send back", "esc clear"}, helps(page))
	page, _ = page.Update(space)
	assert.Contains(t, helps(page), "a approve (1 marked)", "space again unmarks")
	page, _ = page.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	assert.Equal(t, []string{"j down", "k up", "enter open", "n next", "N new goal", "space select", "u goal"}, helps(page))
}

func TestHelpWithRowsMarkedListsEveryPageKeyAndTheMarkKeys(t *testing.T) {
	page := newPage(twoAwaiting())
	page, _ = page.Update(space)
	var got []string
	for _, g := range page.Keys().FullHelp() {
		for _, b := range g {
			got = append(got, b.Help().Key+" "+b.Help().Desc)
		}
	}
	assert.Equal(t, []string{"j down", "k up", "enter open", "n next", "N new goal", "space select", "u goal", "a approve (1 marked)", "s send back", "esc clear"}, got)
}

func TestAtPhoneWidthHelpWithRowsMarkedListsThePhoneKeysAndTheMarkKeys(t *testing.T) {
	page := newPage(twoAwaiting())
	page, _ = page.Update(tea.WindowSizeMsg{Width: 43, Height: 30})
	page, _ = page.Update(space)
	var got []string
	for _, g := range page.Keys().FullHelp() {
		for _, b := range g {
			got = append(got, b.Help().Key+" "+b.Help().Desc)
		}
	}
	assert.Equal(t, []string{"j down", "k up", "o open", "n next", "N new goal", "space select", "a approve (1 marked)", "s send back", "esc clear"}, got)
}

func TestAMarkedRowHasABarInTheMarkRoleAndKeepsItsKindGlyph(t *testing.T) {
	th := tuitest.RoleTheme()
	frame, _ := run(t, th, storeWith(twoAwaiting()), &agents.Store{}, 60, 30, space, tuitest.Key('j'))
	tuitest.RequireFg(t, th, frame, theme.RoleMark, "▌")
	got := ansi.Strip(frame)
	assert.Contains(t, got, "▌ ◆ Build it", "the marked row has the half bar and keeps its kind glyph")
	assert.Contains(t, got, "▍ ◆ ", "the cursor keeps the three-quarter bar")
	frame, _ = run(t, th, storeWith(twoAwaiting()), &agents.Store{}, 60, 30, tuitest.Key('j'))
	assert.NotContains(t, frame, th.Fg(theme.RoleMark).Render("▌"))
}

func TestAnItemThatDoesNotNeedMeIsNotMarked(t *testing.T) {
	page := newPage(twoAwaiting())
	for range 3 {
		page, _ = page.Update(tuitest.Key('j'))
	}
	page, _ = page.Update(space)
	assert.NotContains(t, helps(page), "esc clear")
}

func TestApproveSendsOneApproveForEachMarkedTaskAndClearsTheMarks(t *testing.T) {
	page := newPage(twoAwaiting())
	page, _ = page.Update(tuitest.Key('a'))
	page, _ = page.Update(space)
	page, _ = page.Update(tuitest.Key('j'))
	page, _ = page.Update(space)
	page, cmd := page.Update(tuitest.Key('a'))
	assert.ElementsMatch(t, []tea.Msg{work.ApproveMsg{ID: "t1"}, work.ApproveMsg{ID: "t6"}}, batch(cmd))
	assert.NotContains(t, helps(page), "esc clear")
}

func TestSendBackAsksOneReasonAndSendsItForEachMarkedTask(t *testing.T) {
	page := newPage(twoAwaiting())
	page, _ = page.Update(space)
	page, _ = page.Update(tuitest.Key('j'))
	page, _ = page.Update(space)
	_, cmd := page.Update(tuitest.Key('s'))
	show, ok := cmd().(common.ShowMsg)
	require.True(t, ok)
	o := show.Overlay
	assert.Contains(t, ansi.Strip(o.View(tuitest.PlainTheme())), "Send back 2 tasks")
	var out tea.Cmd
	for _, k := range []tea.Msg{tuitest.Key('n'), tuitest.Key('o'), tea.KeyPressMsg{Code: tea.KeyEnter}} {
		o, out = o.Update(k)
	}
	var reason tea.Msg
	for _, m := range batch(out) {
		if _, closing := m.(common.CloseOverlayMsg); !closing {
			reason = m
		}
	}
	require.NotNil(t, reason)
	page, cmd = page.Update(reason)
	assert.ElementsMatch(t, []tea.Msg{work.SendBackMsg{ID: "t1", Reason: "no"}, work.SendBackMsg{ID: "t6", Reason: "no"}}, batch(cmd))
	assert.NotContains(t, helps(page), "esc clear")
}

func TestAMarkIsDroppedWhenTheTaskNoLongerNeedsMe(t *testing.T) {
	s := storeWith(twoAwaiting())
	ps := projects.New(nil)
	var page common.Page = today.New(s, &agents.Store{}, &ps, "", tuitest.PlainTheme())
	page, _ = page.Update(tea.WindowSizeMsg{Width: 60, Height: 30})
	page, _ = page.Update(space)
	l := work.Listed{List: api.WorkListResponse{Items: items()[2:]}}
	*s, _ = s.Update(l)
	page, _ = page.Update(l)
	assert.NotContains(t, helps(page), "esc clear")
}

func TestUOpensTheGoalOfASelectedTaskAndNotOfAGoal(t *testing.T) {
	_, sent := text(t, storeWith(items()), tuitest.Key('u'))
	assert.Equal(t, []tea.Msg{common.OpenMsg{Route: "goal", ID: "g1"}}, sent, "a task that needs me")
	_, sent = text(t, storeWith(items()), tuitest.Key('j'), tuitest.Key('u'))
	assert.Empty(t, sent, "an In progress row is a goal already")
	_, sent = text(t, storeWith(items()), tuitest.Key('j'), tuitest.Key('j'), tuitest.Key('j'), tuitest.Key('j'), tuitest.Key('u'))
	assert.Equal(t, []tea.Msg{common.OpenMsg{Route: "goal", ID: "g3"}}, sent, "a task under an open goal")
}

func TestUIsOnTheKeyBarOnlyForATask(t *testing.T) {
	ps := projects.New(nil)
	page := today.New(storeWith(items()), &agents.Store{}, &ps, "", tuitest.PlainTheme())
	_, _ = page.Update(tea.WindowSizeMsg{Width: 80, Height: 30})
	listed := func() []string {
		var out []string
		for _, b := range page.Keys().ShortHelp() {
			out = append(out, b.Help().Key)
		}
		return out
	}
	assert.Contains(t, listed(), "u")
	_, _ = page.Update(tuitest.Key('j'))
	assert.NotContains(t, listed(), "u")
}

func TestEverySectionHasTwoBlankLinesAboveIt(t *testing.T) {
	got, _ := text(t, storeWith(items()))
	lines := strings.Split(got, "\n")
	seen := 0
	for i, l := range lines {
		switch l {
		case "Needs you", "In progress", "Open goals":
			seen++
			require.GreaterOrEqual(t, i, 2, l)
			assert.Equal(t, []string{"", ""}, lines[i-2:i], l)
			if i > 2 {
				assert.NotEmpty(t, lines[i-3], l)
			}
		}
	}
	assert.Equal(t, 3, seen)
}

func TestWithOnlySomeSectionsTheFirstOneHasTwoBlankLinesToo(t *testing.T) {
	got, _ := text(t, storeWith([]api.WorkItem{
		{ID: "g3", Type: "goal", Status: "open", Title: "Quiet goal"},
		{ID: "t4", Type: "task", Status: "open", Title: "Todo", Parent: "g3"},
		{ID: "g2", Type: "goal", Status: "in_progress", Title: "Running goal"},
	}))
	lines := strings.Split(got, "\n")
	assert.Equal(t, []string{"", "", "In progress"}, lines[:3])
	i := slices.Index(lines, "Open goals")
	require.Positive(t, i)
	assert.Equal(t, []string{"", ""}, lines[i-2:i])
	assert.NotContains(t, got, "Needs you")
}

func TestATaskThatNeedsMeShowsItsGoalsTitleWhenTheListLacksTheGoal(t *testing.T) {
	s := storeWith([]api.WorkItem{{ID: "g9.1", Type: "task", Status: "in_progress", Title: "Orphan task", Parent: "g9", Done: true, Approver: "owner"}})
	got, _ := text(t, s)
	assert.NotContains(t, got, "Hidden goal")
	s2, _ := s.Update(work.Shown{ID: "g9", Item: api.WorkItem{ID: "g9", Type: "goal", Title: "Hidden goal"}})
	got, _ = text(t, &s2)
	assert.Contains(t, got, "Hidden goal")
}

func TestOnAPhoneANeedsYouItemTakesThreeLinesAndTheNoteWraps(t *testing.T) {
	l := items()
	l[1].Notes = "Done by a.b: PR 1 is open with the fixes for the pause refusals"
	got, _ := run(t, tuitest.PlainTheme(), storeWith(l), &agents.Store{}, 43, 30)
	assert.Contains(t, tuitest.Trimmed(ansi.Strip(got)), strings.Join([]string{
		"▍ ◆ Build it  t1                         2h",
		"    Review goal",
		"      PR 1 is open with the fixes for the",
		"      pause refusals",
	}, "\n"))
}

func TestOnAPhoneTheKeysAreNextOpenAndApprove(t *testing.T) {
	p := today.New(storeWith(items()), &agents.Store{}, &projects.Store{}, "", tuitest.PlainTheme())
	_, _ = p.Update(tea.WindowSizeMsg{Width: 43, Height: 30})
	var got []string
	for _, b := range p.Keys().ShortHelp() {
		got = append(got, b.Help().Key+" "+b.Help().Desc)
	}
	assert.Equal(t, []string{"n next", "o open", "a approve"}, got)
}

func TestOnAPhoneAApprovesTheSelectedItemThatNeedsMeAndOOpensIt(t *testing.T) {
	_, sent := run(t, tuitest.PlainTheme(), storeWith(items()), &agents.Store{}, 46, 30, tuitest.Key('a'))
	assert.Equal(t, []tea.Msg{work.ApproveMsg{ID: "t1"}}, sent)
	_, sent = text(t, storeWith(items()), tuitest.Key('o'))
	assert.Equal(t, []tea.Msg{common.OpenMsg{Route: "task", ID: "t1"}}, sent)
}

func TestAOnWideTodayWithNoMarksSendsNothing(t *testing.T) {
	_, sent := run(t, tuitest.PlainTheme(), storeWith(items()), &agents.Store{}, 80, 30, tuitest.Key('a'))
	assert.Empty(t, sent)
}

func TestAOnAPhoneActsOnTheMarksWhenThereAreSome(t *testing.T) {
	l := append(items(), api.WorkItem{ID: "t6", Type: "task", Status: "in_progress", Title: "Other", Parent: "g1", Done: true, Approver: "owner", Notes: "Done by a.b: PR 2", UpdatedAt: ago(time.Hour)})
	_, sent := run(t, tuitest.PlainTheme(), storeWith(l), &agents.Store{}, 46, 30, tuitest.Key('j'), tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}, tuitest.Key('k'), tuitest.Key('a'))
	require.Len(t, sent, 1)
	assert.Equal(t, work.ApproveMsg{ID: "t6"}, sent[0], "the marked item, not the selected one")
}
