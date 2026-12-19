package goalpage_test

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
	"github.com/eleonorayaya/utena/internal/tui/components/form"
	"github.com/eleonorayaya/utena/internal/tui/pages/goalpage"
	"github.com/eleonorayaya/utena/internal/tui/store/agents"
	"github.com/eleonorayaya/utena/internal/tui/store/artifacts"
	"github.com/eleonorayaya/utena/internal/tui/store/diff"
	"github.com/eleonorayaya/utena/internal/tui/store/work"
	"github.com/eleonorayaya/utena/internal/tui/theme"
	"github.com/eleonorayaya/utena/internal/tui/tuitest"
)

func items() []api.WorkItem {
	return []api.WorkItem{
		{ID: "g1", Type: "goal", Status: "open", Title: "First goal", Description: "Make it work.", Acceptance: "It works."},
		{ID: "t1", Type: "task", Status: "in_progress", Title: "Build it", Parent: "g1"},
		{ID: "t2", Type: "task", Status: "open", Title: "Test it", Parent: "g1"},
		{ID: "t3", Type: "task", Status: "open", Title: "Other goal's task", Parent: "g2"},
		{ID: "t4", Type: "task", Status: "open", Title: "Ship it", Parent: "g1", After: []string{"t1", "t2"}},
	}
}

func host(th *theme.Theme, id string, sent *[]tea.Msg) *tuitest.Host {
	s, _ := work.New(nil).Update(work.Listed{List: api.WorkListResponse{Items: items()}})
	var page common.Page = goalpage.New(id, &s, &artifacts.Store{}, &agents.Store{}, "", th)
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
	}
}

func text(t *testing.T, id string, msgs ...tea.Msg) (string, []tea.Msg) {
	t.Helper()
	return textAt(t, 80, id, msgs...)
}

func textAt(t *testing.T, width int, id string, msgs ...tea.Msg) (string, []tea.Msg) {
	t.Helper()
	var sent []tea.Msg
	got, ok := tuitest.Run(t, host(tuitest.PlainTheme(), id, &sent), width, 30, append([]tea.Msg{tea.WindowSizeMsg{Width: width, Height: 30}}, msgs...)...).(*tuitest.Host)
	require.True(t, ok)
	return ansi.Strip(got.Frame()), sent
}

func TestTheGoalPageShowsTheGoalThenItsTasksAsAGraphWithTheSelectionMarked(t *testing.T) {
	got, _ := text(t, "g1", tuitest.Key('j'))
	assert.Equal(t, "First goal"+strings.Repeat(" ", 80-len("First goal")-len("1 task in progress"))+"1 task in progress\nGoal\n\nMake it work.\n\nNow   ◐ 1 in progress   ! 1 blocked\n\n"+
		"  ●     Build it\n"+
		"  │\n"+
		"  │\n"+
		"▍ │ ●   Test it\n"+
		"  │ │\n"+
		"  ├─╯\n"+
		"  ○     Ship it\n"+
		"  │     blocked by Build it, Test it   unblocks goal done\n"+
		"  │\n"+
		"  │\n"+
		"  ◇     Goal done\n\n"+
		"        Goal acceptance criteria\n"+
		"        ○ It works.", tuitest.Trimmed(got))
}

func selected(s string) string {
	for _, l := range strings.Split(s, "\n") {
		if strings.HasPrefix(l, "▍ ") {
			return l
		}
	}
	return ""
}

func TestJAndKMoveOverTheTasksAndStopAtTheEnds(t *testing.T) {
	got, _ := text(t, "g1", tuitest.Key('j'), tuitest.Key('j'), tuitest.Key('j'))
	assert.Contains(t, selected(got), "Ship it")
	got, _ = text(t, "g1", tuitest.Key('j'), tuitest.Key('k'), tuitest.Key('k'))
	assert.Contains(t, selected(got), "Build it")
	assert.NotContains(t, got, "Other goal's task")
}

func awaitingPage() *goalpage.Page {
	s, _ := work.New(nil).Update(work.Identified{Principal: "owner"})
	it := items()
	it[2].Done, it[2].Approver = true, "owner" // t2
	s, _ = s.Update(work.Listed{List: api.WorkListResponse{Items: it}})
	p := goalpage.New("g1", &s, &artifacts.Store{}, &agents.Store{}, "", tuitest.PlainTheme())
	p.Update(tea.WindowSizeMsg{Width: 80, Height: 40})
	return p
}

func TestTheHeaderCountsTheTasksAwaitingMeAndTheFirstIsSelectedAndMarked(t *testing.T) {
	got := ansi.Strip(awaitingPage().View())
	assert.Contains(t, got, "◆ 1 need you")
	assert.Contains(t, selected(got), "Test it")
	assert.Contains(t, selected(got), "◆ needs you")
	assert.Equal(t, 1, strings.Count(got, "◆ needs you"))
}

func TestTheReviewCardAndTheSendBackFormShowTheTaskIDAtEveryWidth(t *testing.T) {
	for _, w := range []int{120, 80, 40} {
		p := awaitingPage()
		p.Update(tea.WindowSizeMsg{Width: w, Height: 40})
		got := ansi.Strip(p.View())
		assert.Regexp(t, "(?m)^▍ .*Test it  t2", got, w)
		assert.NotRegexp(t, "(?m)Build it  t1", got, w, "only the card that waits on me shows it")
		press(p, tuitest.Key('s'))
		assert.Contains(t, ansi.Strip(p.View()), "Send back t2 Test it: reason"[:min(len("Send back t2 Test it: reason"), w-2)], w)
	}
}

func TestTheReviewCardKeepsTheTaskIDNextToALongTitleWhenItHasAnAssignee(t *testing.T) {
	for _, w := range []int{80, 40} {
		s, _ := work.New(nil).Update(work.Identified{Principal: "owner"})
		it := items()
		it[2].Done, it[2].Approver, it[2].Assignee = true, "owner", "ws-x.impl"
		it[2].Title = strings.Repeat("A rather long title ", 4)
		s, _ = s.Update(work.Listed{List: api.WorkListResponse{Items: it}})
		p := goalpage.New("g1", &s, &artifacts.Store{}, &agents.Store{}, "", tuitest.PlainTheme())
		p.Update(tea.WindowSizeMsg{Width: w, Height: 40})
		got := ansi.Strip(p.View())
		want := "(?m)^▍ .*…  t2  impl"
		if w < 52 { // the phone layout puts the role on the line below
			want = "(?m)^▍ .*…  t2$"
			assert.Contains(t, got, "impl", w)
		}
		assert.Regexp(t, want, got, w)
		for _, l := range strings.Split(got, "\n") {
			assert.LessOrEqual(t, ansi.StringWidth(l), w, l)
		}
	}
}

func TestNothingIsMarkedWhenNothingAwaitsMe(t *testing.T) {
	got, _ := text(t, "g1")
	assert.NotContains(t, got, "◆")
}

func TestATaskNamesWhatItIsBlockedBy(t *testing.T) {
	got, _ := text(t, "g1")
	assert.Contains(t, got, "blocked by Build it, Test it")
}

func TestEnterAsksTheFrameToOpenTheSelectedTask(t *testing.T) {
	_, sent := text(t, "g1", tuitest.Key('j'), tea.KeyPressMsg{Code: tea.KeyEnter})
	assert.Equal(t, []tea.Msg{common.OpenMsg{Route: "task", ID: "t2"}}, sent)
}

func TestEscAsksTheFrameToGoBack(t *testing.T) {
	_, sent := text(t, "g1", tea.KeyPressMsg{Code: tea.KeyEscape})
	assert.Equal(t, []tea.Msg{common.PopMsg{}}, sent)
}

func allDone() []api.WorkItem {
	return []api.WorkItem{
		{ID: "g1", Type: "goal", Status: "open", Title: "First goal", TasksClosed: true},
		{ID: "t1", Type: "task", Status: "closed", Title: "Build it", Parent: "g1"},
		{ID: "t2", Type: "task", Status: "closed", Title: "Test it", Parent: "g1"},
	}
}

func TestAGoalWithAllTasksDoneSaysSoAndDMarksItDone(t *testing.T) {
	s, _ := work.New(nil).Update(work.Listed{List: api.WorkListResponse{Items: allDone()}})
	p := goalpage.New("g1", &s, &artifacts.Store{}, &agents.Store{}, "", tuitest.PlainTheme())
	p.Update(tea.WindowSizeMsg{Width: 80, Height: 40})
	assert.Contains(t, ansi.Strip(p.View()), "All 2 tasks done")
	_, cmd := p.Update(tuitest.Key('d'))
	require.NotNil(t, cmd)
	assert.Equal(t, work.DoneMsg{ID: "g1"}, cmd())
}

func TestAt46ColumnsTheAllDoneLineStacksAndBGoesBack(t *testing.T) {
	s, _ := work.New(nil).Update(work.Listed{List: api.WorkListResponse{Items: allDone()}})
	p := goalpage.New("g1", &s, &artifacts.Store{}, &agents.Store{}, "", tuitest.PlainTheme())
	p.Update(tea.WindowSizeMsg{Width: 46, Height: 40})
	assert.Contains(t, tuitest.Trimmed(ansi.Strip(p.View())), "\nAll 2 tasks done\n d  Mark goal done\n t  Add task\n")
	_, cmd := p.Update(tuitest.Key('b'))
	require.NotNil(t, cmd)
	assert.IsType(t, common.PopMsg{}, cmd())
}

func TestBTypesIntoTheOpenSendBackForm(t *testing.T) {
	p := awaitingPage()
	press(p, tuitest.Key('s'))
	assert.Empty(t, press(p, tuitest.Key('b')), "b is text, not back")
	assert.True(t, p.Focused())
	assert.Equal(t, []tea.Msg{work.SendBackMsg{ID: "t2", Reason: "b"}}, press(p, tea.KeyPressMsg{Code: tea.KeyEnter}))
}

func TestDDoesNothingWhileATaskIsOpen(t *testing.T) {
	got, sent := text(t, "g1", tuitest.Key('d'))
	assert.NotContains(t, got, "All ")
	assert.Empty(t, sent)
}

func TestAGoalTheStoreDoesNotHaveIsSaidPlainly(t *testing.T) {
	got, _ := text(t, "gone")
	assert.Equal(t, "No goal gone.", tuitest.Trimmed(got))
}

func pressW(t *testing.T, goal api.WorkItem) []tea.Msg {
	t.Helper()
	s, _ := work.New(nil).Update(work.Listed{List: api.WorkListResponse{Items: []api.WorkItem{goal}}})
	_, cmd := goalpage.New(goal.ID, &s, &artifacts.Store{}, &agents.Store{}, "", tuitest.PlainTheme()).Update(tuitest.Key('w'))
	if cmd == nil {
		return nil
	}
	return []tea.Msg{cmd()}
}

func TestWOpensTheNewAgentFormOnlyForAnOpenGoalWithNoAssignee(t *testing.T) {
	open := api.WorkItem{ID: "g1", Type: "goal", Status: "open"}
	got := pressW(t, open)
	require.Len(t, got, 1)
	_, ok := got[0].(common.ShowMsg)
	assert.True(t, ok)

	open.Assignee = "ws.lead"
	assert.Empty(t, pressW(t, open), "an assigned goal")
	assert.Empty(t, pressW(t, api.WorkItem{ID: "g1", Type: "goal", Status: "closed"}), "a closed goal")
}

func TestTheGoalPageSaysWhileAnAgentIsBeingStartedForIt(t *testing.T) {
	s, _ := work.New(nil).Update(work.Listed{List: api.WorkListResponse{Items: items()}})
	a, _ := agents.New(tuitest.NewFakeAgents()).Create(agents.Request{Goal: "g1"})
	for goal, want := range map[string]bool{"g1": true, "g2": false} {
		p := goalpage.New(goal, &s, &artifacts.Store{}, &a, "", tuitest.PlainTheme())
		p.Update(tea.WindowSizeMsg{Width: 80, Height: 40})
		assert.Equal(t, want, strings.Contains(ansi.Strip(p.View()), "Starting an agent"), goal)
	}
}

func manyTasks(n int) []api.WorkItem {
	out := []api.WorkItem{{ID: "g1", Type: "goal", Status: "open", Title: "Big goal"}}
	for i := 1; i <= n; i++ {
		out = append(out, api.WorkItem{ID: fmt.Sprintf("t%d", i), Type: "task", Status: "open", Title: fmt.Sprintf("Task number %d", i), Parent: "g1"})
	}
	return out
}

func scrolled(t *testing.T, msgs ...tea.Msg) string {
	t.Helper()
	s, _ := work.New(nil).Update(work.Listed{List: api.WorkListResponse{Items: manyTasks(20)}})
	var page common.Page = goalpage.New("g1", &s, &artifacts.Store{}, &agents.Store{}, "", tuitest.PlainTheme())
	h := &tuitest.Host{
		Theme: tuitest.PlainTheme(),
		OnMsg: func(msg tea.Msg) tea.Cmd { page, _ = page.Update(msg); return nil },
		Draw:  func(*theme.Theme) string { return page.View() },
	}
	got, ok := tuitest.Run(t, h, 60, 10, append([]tea.Msg{tea.WindowSizeMsg{Width: 60, Height: 8}}, msgs...)...).(*tuitest.Host)
	require.True(t, ok)
	return ansi.Strip(got.Frame())
}

func TestJAndKKeepTheSelectedCardInViewOnATallGoal(t *testing.T) {
	var keys []tea.Msg
	for range 12 {
		keys = append(keys, tuitest.Key('j'))
	}
	got := scrolled(t, keys...)
	assert.Contains(t, selected(got), "Task number 13")
	assert.NotContains(t, got, "Big goal")
	keys = nil
	for range 12 {
		keys = append(keys, tuitest.Key('k'))
	}
	got = scrolled(t, append(append([]tea.Msg{}, keys...), keys...)...)
	assert.Contains(t, got, "Big goal")
	assert.Contains(t, selected(got), "Task number 1")
}

func TestPageKeysScrollTheGoalPage(t *testing.T) {
	assert.Contains(t, scrolled(t), "Big goal")
	for _, k := range []tea.Msg{tea.KeyPressMsg{Code: tea.KeyPgDown}, tea.KeyPressMsg{Code: 'd', Mod: tea.ModCtrl}} {
		got := scrolled(t, k)
		assert.NotContains(t, got, "Big goal")
		assert.Contains(t, got, "Task number")
	}
	got := scrolled(t, tea.KeyPressMsg{Code: tea.KeyPgDown}, tea.KeyPressMsg{Code: tea.KeyPgUp})
	assert.Contains(t, got, "Big goal")
	got = scrolled(t, tea.KeyPressMsg{Code: tea.KeyPgDown}, tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl})
	assert.Contains(t, got, "Big goal")
}

func listed(cmd tea.Cmd) (out []string) {
	if cmd == nil {
		return nil
	}
	switch m := cmd().(type) {
	case tea.BatchMsg:
		for _, c := range m {
			out = append(out, listed(c)...)
		}
	case artifacts.ListMsg:
		out = append(out, m.Item)
	}
	return out
}

func TestThePageAsksForTheArtifactsOfEachTaskOnceUntilTheTaskChanges(t *testing.T) {
	s, _ := work.New(nil).Update(work.Listed{List: api.WorkListResponse{Items: items()}})
	p := goalpage.New("g1", &s, &artifacts.Store{}, &agents.Store{}, "", tuitest.PlainTheme())
	assert.ElementsMatch(t, []string{"t1", "t2", "t4"}, listed(p.Init()))
	_, cmd := p.Update(work.Listed{})
	assert.Empty(t, listed(cmd))
	at := time.Now()
	changed := items()
	changed[2].UpdatedAt = &at
	s, _ = s.Update(work.Listed{List: api.WorkListResponse{Items: changed}})
	_, cmd = p.Update(work.Listed{})
	assert.Equal(t, []string{"t2"}, listed(cmd))
}

func TestACardShowsTheNamesOfItsTasksArtifactsInTheLinkColour(t *testing.T) {
	fake := tuitest.NewFakeArtifacts(map[string][]tuitest.Version{"t1": {{Name: "plan.md", Body: "v1"}, {Name: "plan.md", Body: "v2"}, {Name: "notes.md", Body: "n"}}})
	s, _ := work.New(nil).Update(work.Listed{List: api.WorkListResponse{Items: items()}})
	as := artifacts.New(fake)
	var cmd tea.Cmd
	as, cmd = as.List("t1")
	as, _ = as.Update(cmd())
	th := tuitest.Theme()
	p := goalpage.New("g1", &s, &as, &agents.Store{}, "", th)
	p.Update(tea.WindowSizeMsg{Width: 80, Height: 40})
	got := p.View()
	assert.Contains(t, ansi.Strip(got), "▤ plan.md +1")
	assert.NotContains(t, ansi.Strip(got), "notes.md")
	assert.Equal(t, 1, strings.Count(ansi.Strip(got), "plan.md"))
	assert.Contains(t, got, th.Fg(theme.RoleLink).Render("▤ plan.md +1"))
}

func TestACardLeavesOutTheDiffArtifacts(t *testing.T) {
	fake := tuitest.NewFakeArtifacts(map[string][]tuitest.Version{"t1": {{Name: "plan.md", Body: "v1"}, {Name: "diff-utena", Body: "d", ContentType: diff.ContentType}}})
	s, _ := work.New(nil).Update(work.Listed{List: api.WorkListResponse{Items: items()}})
	as := artifacts.New(fake)
	var cmd tea.Cmd
	as, cmd = as.List("t1")
	as, _ = as.Update(cmd())
	p := goalpage.New("g1", &s, &as, &agents.Store{}, "", tuitest.PlainTheme())
	p.Update(tea.WindowSizeMsg{Width: 80, Height: 40})
	got := ansi.Strip(p.View())
	assert.Contains(t, got, "▤ plan.md")
	assert.NotContains(t, got, "plan.md +", "a diff artifact is not counted")
	assert.NotContains(t, got, "diff-utena")
}

func TestTOffersOnlyTheGoalsOpenTasksAsBlockedByAndSendsThePickedOnes(t *testing.T) {
	its := append(items(), api.WorkItem{ID: "t5", Type: "task", Status: "closed", Title: "Done already", Parent: "g1"})
	s, _ := work.New(nil).Update(work.Listed{List: api.WorkListResponse{Items: its}})
	_, cmd := goalpage.New("g1", &s, &artifacts.Store{}, &agents.Store{}, "", tuitest.PlainTheme()).Update(tuitest.Key('t'))
	require.NotNil(t, cmd)
	show, ok := cmd().(common.ShowMsg)
	require.True(t, ok)
	th := tuitest.PlainTheme()
	o, _ := show.Overlay.Update(tea.WindowSizeMsg{Width: 80, Height: 40})
	for _, m := range []tea.Msg{tuitest.Key('x'), tea.KeyPressMsg{Code: tea.KeyTab}, tuitest.Key(' '), tea.KeyPressMsg{Code: tea.KeyDown}, tuitest.Key(' ')} {
		o, _ = o.Update(m)
	}
	v := ansi.Strip(o.View(th))
	assert.Contains(t, v, "Blocked by")
	for _, title := range []string{"Build it", "Test it", "Ship it"} {
		assert.Contains(t, v, title)
	}
	assert.NotContains(t, v, "Done already")
	assert.NotContains(t, v, "Other goal's task")

	_, cmd = o.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	require.NotNil(t, cmd)
	var sent []tea.Msg
	if b, ok := cmd().(tea.BatchMsg); ok {
		for _, c := range b {
			sent = append(sent, c())
		}
	}
	assert.Contains(t, sent, work.CreateMsg{Req: api.NewWorkRequest{Title: "x", Parent: "g1", After: []string{"t1", "t2"}}})
}

func finished() []api.WorkItem {
	made := time.Date(2026, 12, 7, 9, 0, 0, 0, time.Local)
	closed := time.Date(2026, 12, 14, 9, 20, 0, 0, time.Local)
	return []api.WorkItem{
		{
			ID: "g1", Type: "goal", Status: "closed", Title: "Agent identity", Assignee: "ws-agent-identity.lead", CreatedAt: &made, ClosedAt: &closed,
			Description: "Every agent acts under its own identity.", Acceptance: "- Each call carries its identity\n* An agent can't act outside its grants\n\nRefusals say who may act",
		},
		{ID: "t1", Type: "task", Status: "closed", Title: "Model", Parent: "g1"},
		{ID: "t2", Type: "task", Status: "closed", Title: "Hook", Parent: "g1", After: []string{"t1"}},
	}
}

func finishedPage(th *theme.Theme, width int) *goalpage.Page {
	s, _ := work.New(nil).Update(work.Listed{List: api.WorkListResponse{Items: finished()}})
	p := goalpage.New("g1", &s, &artifacts.Store{}, &agents.Store{}, "", th)
	p.Update(tea.WindowSizeMsg{Width: width, Height: 60})
	return p
}

func TestAFinishedGoalHasItsStateAtTheRightAndAGoalLineWithWorkspaceAndDates(t *testing.T) {
	lines := strings.Split(ansi.Strip(finishedPage(tuitest.PlainTheme(), 60).View()), "\n")
	assert.Equal(t, "Agent identity"+strings.Repeat(" ", 42)+"Done", lines[0])
	assert.Equal(t, "Goal · ws-agent-identity · Dec 7 — Dec 14", strings.TrimSpace(lines[1]))
	assert.Equal(t, "Every agent acts under its own identity.", strings.TrimSpace(lines[3]))
	assert.Equal(t, "Now   ✓ 2 done", strings.TrimSpace(lines[5]))
}

func TestTheHeaderIsStyledByRole(t *testing.T) {
	th := tuitest.Theme()
	got := finishedPage(th, 60).View()
	assert.Contains(t, got, th.Bold(theme.RoleTextStrong).Render("Agent identity"))
	assert.Contains(t, got, th.Fg(theme.RoleDone).Render("Done"))
	assert.Contains(t, got, th.Fg(theme.RoleTextMuted).Render("Goal · ws-agent-identity · Dec 7 — Dec 14"))
	assert.Contains(t, got, th.Fg(theme.RoleTextMuted).Render("Now"))
	assert.Contains(t, got, th.Fg(theme.RoleTextMuted).Render("Goal acceptance criteria"))
}

func TestTheAcceptanceCriteriaFollowTheGoalDoneNodeEachMarkedMetOnceTheGoalIsDone(t *testing.T) {
	th := tuitest.Theme()
	got := finishedPage(th, 60).View()
	plain := ansi.Strip(got)
	i := strings.Index(plain, "Goal done")
	require.Positive(t, i)
	after := plain[i:]
	for _, l := range []string{"✓ Each call carries its identity", "✓ An agent can't act outside its grants", "✓ Refusals say who may act", "Marked done · 09:20"} {
		assert.Contains(t, after, l)
	}
	assert.Equal(t, 3, strings.Count(after, "✓"), "one ✓ per criterion")
	assert.Contains(t, got, th.Fg(theme.RoleDone).Render("✓")+" "+th.Fg(theme.RoleText).Render("Refusals say who may act"))
	assert.NotContains(t, plain, "- Each")
}

func TestTheAcceptanceIsAlignedWithTheCardsTextAndWrapsUnderItsMark(t *testing.T) {
	lines := strings.Split(ansi.Strip(finishedPage(tuitest.PlainTheme(), 34).View()), "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " ")
	}
	col := func(l, s string) int { return ansi.StringWidth(l[:strings.Index(l, s)]) }
	var at int
	for i, l := range lines {
		if strings.HasSuffix(l, "Goal done") {
			at = col(l, "Goal done")
		}
		if strings.Contains(l, "Each call") {
			assert.Equal(t, at+2, col(l, "Each"), l)
			assert.Equal(t, at, col(l, "✓"), l)
			assert.Equal(t, "identity", strings.TrimSpace(lines[i+1]))
			assert.Equal(t, at+2, col(lines[i+1], "identity"))
		}
	}
	assert.Positive(t, at)
}

func TestWhatUtenaHasNoDataForIsLeftOut(t *testing.T) {
	g := []api.WorkItem{{ID: "g1", Type: "goal", Status: "open", Title: "Bare"}, {ID: "t1", Type: "task", Status: "open", Title: "Only", Parent: "g1"}}
	s, _ := work.New(nil).Update(work.Listed{List: api.WorkListResponse{Items: g}})
	p := goalpage.New("g1", &s, &artifacts.Store{}, &agents.Store{}, "", tuitest.PlainTheme())
	p.Update(tea.WindowSizeMsg{Width: 60, Height: 30})
	got := ansi.Strip(p.View())
	for _, no := range []string{"Now", "acceptance", "Marked done", "#", " · "} {
		assert.NotContains(t, got, no)
	}
	assert.Equal(t, "Goal", strings.TrimSpace(strings.Split(got, "\n")[1]))
}

func longGoal(n int) []api.WorkItem {
	l := []api.WorkItem{{ID: "g1", Type: "goal", Status: "open", Title: "Long goal", Description: "Make it work.", Acceptance: "It works."}}
	for i := 1; i <= n; i++ {
		l = append(l, api.WorkItem{ID: fmt.Sprintf("t%d", i), Type: "task", Status: "open", Title: fmt.Sprintf("Task %d", i), Parent: "g1"})
	}
	return l
}

func shortPage(height int, keys ...tea.Msg) string {
	s, _ := work.New(nil).Update(work.Listed{List: api.WorkListResponse{Items: longGoal(8)}})
	p := goalpage.New("g1", &s, &artifacts.Store{}, &agents.Store{}, "", tuitest.PlainTheme())
	p.Update(tea.WindowSizeMsg{Width: 80, Height: height})
	for _, k := range keys {
		p.Update(k)
	}
	return ansi.Strip(p.View())
}

func presses(k rune, n int) []tea.Msg {
	l := make([]tea.Msg, n)
	for i := range l {
		l[i] = tuitest.Key(k)
	}
	return l
}

func TestGoalPage_SelectingTheLastTaskShowsTheEndOfThePage(t *testing.T) {
	t.Parallel()
	for _, h := range []int{6, 8, 12} {
		got := shortPage(h, presses('j', 7)...)
		assert.Contains(t, got, "Task 8", "height %d", h)
		assert.Contains(t, got, "Goal done", "height %d", h)
		assert.Contains(t, selected(got), "Task 8", "height %d", h)
	}
}

func TestGoalPage_MovingDownKeepsTheSelectionAndSomeContextBelowItInView(t *testing.T) {
	t.Parallel()
	got := shortPage(10, presses('j', 3)...)
	l := strings.Split(got, "\n")
	at := slices.IndexFunc(l, func(s string) bool { return strings.HasPrefix(s, "▍ ") })
	assert.Contains(t, l[at], "Task 4")
	assert.GreaterOrEqual(t, len(l)-1-at, 2)
}

func TestGoalPage_MovingBackUpBringsTheSelectionBackIntoView(t *testing.T) {
	t.Parallel()
	got := shortPage(8, append(presses('j', 7), presses('k', 7)...)...)
	assert.Contains(t, selected(got), "Task 1")
}

func TestGoalPage_PageDownScrollsAndPageUpComesBack(t *testing.T) {
	t.Parallel()
	top := shortPage(8)
	down := shortPage(8, tea.KeyPressMsg{Code: tea.KeyPgDown})
	assert.NotEqual(t, top, down)
	assert.Equal(t, top, shortPage(8, tea.KeyPressMsg{Code: tea.KeyPgDown}, tea.KeyPressMsg{Code: tea.KeyPgUp}))
}

func TestGoalPage_TheScrollKeysAreInTheKeyHelp(t *testing.T) {
	t.Parallel()
	s, _ := work.New(nil).Update(work.Listed{List: api.WorkListResponse{Items: items()}})
	var helps []string
	for _, b := range goalpage.New("g1", &s, &artifacts.Store{}, &agents.Store{}, "", tuitest.PlainTheme()).Keys().ShortHelp() {
		helps = append(helps, b.Help().Key)
	}
	assert.Contains(t, helps, "pgup")
	assert.Contains(t, helps, "pgdn")
}

func patch(added, removed int) string {
	s := fmt.Sprintf("--- a/f\n+++ b/f\n@@ -1,%d +1,%d @@\n", removed, added)
	for range removed {
		s += "-old\n"
	}
	for range added {
		s += "+new\n"
	}
	return s
}

func withDiffs(t *testing.T, versions map[string][]tuitest.Version) (*goalpage.Page, *tuitest.FakeArtifacts, func() string) {
	t.Helper()
	fake := tuitest.NewFakeArtifacts(versions)
	s, _ := work.New(nil).Update(work.Listed{List: api.WorkListResponse{Items: items()}})
	as := artifacts.New(fake)
	th := tuitest.Theme()
	p := goalpage.New("g1", &s, &as, &agents.Store{}, "", th)
	p.Update(tea.WindowSizeMsg{Width: 80, Height: 40})
	load := func() string {
		for _, id := range []string{"t1", "t2", "t4"} {
			var cmd tea.Cmd
			as, cmd = as.List(id)
			as, _ = as.Update(cmd())
			_, cmd = p.Update(artifacts.Listed{Item: id})
			for _, m := range msgs(cmd) {
				r := m.(artifacts.ReadMsg)
				as, cmd = as.Read(r.Item, r.Name, r.Version)
				if cmd != nil {
					as, _ = as.Update(cmd())
				}
				p.Update(artifacts.BodyRead{Item: r.Item, Name: r.Name, Version: r.Version})
			}
		}
		return p.View()
	}
	return p, fake, load
}

func msgs(cmd tea.Cmd) (out []tea.Msg) {
	if cmd == nil {
		return nil
	}
	if b, ok := cmd().(tea.BatchMsg); ok {
		for _, c := range b {
			out = append(out, msgs(c)...)
		}
		return out
	}
	return []tea.Msg{cmd()}
}

func dv(name, body string) tuitest.Version {
	return tuitest.Version{Name: name, Body: body, ContentType: diff.ContentType}
}

func TestACardShowsTheLinesAddedAndRemovedBySumOfTheLatestVersionOfEachRepoDiff(t *testing.T) {
	_, _, load := withDiffs(t, map[string][]tuitest.Version{"t1": {
		dv("diff-utena", patch(1, 1)), dv("diff-utena", patch(7, 2)), dv("diff-docs", patch(3, 0)),
	}})
	got := ansi.Strip(load())
	assert.Contains(t, got, "+10 -2")
	assert.Equal(t, 1, strings.Count(got, "+10 -2"))
	assert.NotContains(t, got, "+1 -1")
}

func TestACardWithoutADiffArtifactShowsNoCounts(t *testing.T) {
	_, _, load := withDiffs(t, map[string][]tuitest.Version{"t1": {{Name: "plan.md", Body: patch(5, 5), ContentType: "text/markdown"}}})
	got := ansi.Strip(load())
	assert.NotContains(t, got, "+5")
	assert.Contains(t, got, "▤ plan.md")
}

func TestTheCountsAreDrawnInTheAddedAndRemovedColours(t *testing.T) {
	_, _, load := withDiffs(t, map[string][]tuitest.Version{"t1": {dv("diff-utena", patch(4, 3))}})
	got := load()
	th := tuitest.Theme()
	assert.Contains(t, got, th.Fg(theme.RoleAdded).Render("+4"))
	assert.Contains(t, got, th.Fg(theme.RoleRemoved).Render("-3"))
}

func TestACardShowsNoCountsUntilTheDiffHasBeenRead(t *testing.T) {
	p, _, _ := withDiffs(t, map[string][]tuitest.Version{"t1": {dv("diff-utena", patch(4, 3))}})
	assert.NotContains(t, ansi.Strip(p.View()), "+4")
}

func TestEachDiffVersionIsReadOnce(t *testing.T) {
	_, fake, load := withDiffs(t, map[string][]tuitest.Version{"t1": {dv("diff-utena", patch(4, 3))}})
	load()
	load()
	reads := 0
	for _, c := range fake.Calls() {
		if strings.HasPrefix(c, "read t1 diff-utena") {
			reads++
		}
	}
	assert.Equal(t, 1, reads)
}

func TestTheTitleIsTheGoalsTitleNotItsID(t *testing.T) {
	s, _ := work.New(nil).Update(work.Listed{List: api.WorkListResponse{Items: items()}})
	assert.Equal(t, "First goal", goalpage.New("g1", &s, &artifacts.Store{}, &agents.Store{}, "", tuitest.PlainTheme()).Title())
	assert.Equal(t, "nope", goalpage.New("nope", &s, &artifacts.Store{}, &agents.Store{}, "", tuitest.PlainTheme()).Title(), "a goal not in the store")
}

// press sends the messages to the page and returns what its commands answered; the answer of the reason form goes
// back to the page, as the frame does.
func press(p *goalpage.Page, msgs ...tea.Msg) []tea.Msg {
	var sent []tea.Msg
	for _, m := range msgs {
		_, cmd := p.Update(m)
		for cmd != nil {
			out := cmd()
			cmd = nil
			switch out.(type) {
			case form.Submitted, form.Cancelled:
				_, cmd = p.Update(out)
			case nil:
			default:
				sent = append(sent, out)
			}
		}
	}
	return sent
}

func typeText(s string) []tea.Msg {
	var out []tea.Msg
	for _, r := range s {
		out = append(out, tuitest.Key(r))
	}
	return out
}

func keyLabels(p *goalpage.Page) []string {
	var out []string
	for _, b := range p.Keys().ShortHelp() {
		out = append(out, b.Help().Key)
	}
	return out
}

func TestAApprovesOnlyTheSelectedTaskThatAwaitsMeAndWStartsAnAgentOnEither(t *testing.T) {
	p := awaitingPage() // t2 awaits me and is selected
	assert.Equal(t, []tea.Msg{work.ApproveMsg{ID: "t2"}}, press(p, tuitest.Key('a')))

	assert.Empty(t, press(p, tuitest.Key('j'), tuitest.Key('a')), "t4 does not await me: a does nothing")

	got := press(p, tuitest.Key('w'))
	require.Len(t, got, 1)
	_, ok := got[0].(common.ShowMsg)
	assert.True(t, ok, "w opens the new-agent form")
}

func TestSOpensTheReasonFormForTheSelectedTaskAndEnterSendsItBack(t *testing.T) {
	p := awaitingPage()
	assert.Empty(t, press(p, tuitest.Key('s')))
	assert.True(t, p.Focused())
	got := ansi.Strip(p.View())
	assert.Contains(t, got, "Send back t2 Test it: reason")
	assert.Contains(t, got, "Build it", "the graph stays on the page")

	assert.Empty(t, press(p, tea.KeyPressMsg{Code: tea.KeyEnter}), "an empty reason is not sent")
	assert.Contains(t, ansi.Strip(p.View()), "a reason is needed")
	assert.True(t, p.Focused())

	assert.Equal(t, []tea.Msg{work.SendBackMsg{ID: "t2", Reason: "q ?"}}, press(p, append(typeText("q ?"), tea.KeyPressMsg{Code: tea.KeyEnter})...), "q and ? are text in the form")
	assert.False(t, p.Focused())
	assert.NotContains(t, ansi.Strip(p.View()), "Send back t2 Test it")
}

func TestEscClosesTheReasonFormWithoutSendingAndSDoesNothingOnATaskNotAwaitingMe(t *testing.T) {
	p := awaitingPage()
	assert.Empty(t, press(p, tuitest.Key('s'), tea.KeyPressMsg{Code: tea.KeyEscape}, tea.KeyPressMsg{Code: tea.KeyEscape}), "the first esc leaves insert mode, the second cancels")
	assert.False(t, p.Focused())
	assert.NotContains(t, ansi.Strip(p.View()), "Send back Test it")

	press(p, tuitest.Key('j'), tuitest.Key('s'))
	assert.False(t, p.Focused())
}

func TestTheKeyBarOffersApproveAndSendBackOnlyOnATaskAwaitingMeAndTheFormsKeysWhileItIsOpen(t *testing.T) {
	p := awaitingPage()
	assert.Subset(t, keyLabels(p), []string{"a", "s", "<", ">", "w"})
	press(p, tuitest.Key('j'))
	assert.NotContains(t, keyLabels(p), "a")
	assert.Contains(t, keyLabels(p), "w")
	press(p, tuitest.Key('k'))
	press(p, tuitest.Key('j'))
	assert.NotContains(t, keyLabels(p), "s")
	assert.Contains(t, keyLabels(p), "<")
	press(p, tuitest.Key('k'), tuitest.Key('s'))
	assert.Contains(t, keyLabels(p), "esc")
	assert.NotContains(t, keyLabels(p), "<")
}

func TestAngleBracketsMoveToWhatTheSelectedTaskIsBlockedByAndWhatItUnblocks(t *testing.T) {
	p := awaitingPage() // t2 is selected; t4 waits on t1 and t2
	press(p, tuitest.Key('>'))
	assert.Contains(t, selected(ansi.Strip(p.View())), "Ship it")
	press(p, tuitest.Key('>'))
	assert.Contains(t, selected(ansi.Strip(p.View())), "Ship it", "it unblocks nothing")
	press(p, tuitest.Key('<'))
	assert.Contains(t, selected(ansi.Strip(p.View())), "Build it", "the first it is blocked by, in the order of the graph")
	press(p, tuitest.Key('<'))
	assert.Contains(t, selected(ansi.Strip(p.View())), "Build it", "it is blocked by nothing")
	press(p, tuitest.Key('>'))
	assert.Contains(t, selected(ansi.Strip(p.View())), "Ship it")
}

// foldedPage is a goal with two closed tasks, c1 and c2, which fold, and two open ones after them.
func foldedPage() *goalpage.Page {
	its := []api.WorkItem{
		{ID: "g1", Type: "goal", Status: "open", Title: "First goal"},
		{ID: "c1", Type: "task", Status: "closed", Title: "Closed one", Parent: "g1"},
		{ID: "c2", Type: "task", Status: "closed", Title: "Closed two", Parent: "g1", After: []string{"c1"}},
		{ID: "o1", Type: "task", Status: "open", Title: "Open one", Parent: "g1", After: []string{"c2"}},
		{ID: "o2", Type: "task", Status: "open", Title: "Open two", Parent: "g1", After: []string{"o1"}},
	}
	s, _ := work.New(nil).Update(work.Listed{List: api.WorkListResponse{Items: its}})
	p := goalpage.New("g1", &s, &artifacts.Store{}, &agents.Store{}, "", tuitest.PlainTheme())
	p.Update(tea.WindowSizeMsg{Width: 80, Height: 40})
	return p
}

func TestARunOfClosedTasksIsOneRowThatTheCursorStartsOnAndJAndKStepOverAsOne(t *testing.T) {
	p := foldedPage()
	got := ansi.Strip(p.View())
	assert.Contains(t, selected(got), "✓ 2 done")
	assert.NotContains(t, got, "Closed one")
	press(p, tuitest.Key('j'))
	assert.Contains(t, selected(ansi.Strip(p.View())), "Open one", "one j steps over the whole fold")
	press(p, tuitest.Key('k'))
	assert.Contains(t, selected(ansi.Strip(p.View())), "2 done")
	press(p, tuitest.Key('k'))
	assert.Contains(t, selected(ansi.Strip(p.View())), "2 done", "k stops at the top")
}

func TestEnterOnAFoldShowsItsTasksAndEnterOnATaskOpensIt(t *testing.T) {
	p := foldedPage()
	assert.Empty(t, press(p, tea.KeyPressMsg{Code: tea.KeyEnter}), "enter on a fold opens nothing")
	got := ansi.Strip(p.View())
	assert.Contains(t, got, "Closed one")
	assert.Contains(t, got, "Closed two")
	assert.Equal(t, 1, strings.Count(got, "2 done"), "the header counts them, the fold row is gone")
	assert.Contains(t, selected(got), "Closed one", "the cursor stays on the first task of the run")
	press(p, tuitest.Key('j'))
	assert.Contains(t, selected(ansi.Strip(p.View())), "Closed two", "j moves task by task through an expanded run")
	assert.Equal(t, []tea.Msg{common.OpenMsg{Route: "task", ID: "c2"}}, press(p, tea.KeyPressMsg{Code: tea.KeyEnter}), "enter opens any task of the run but its first")
}

func TestTheKeyBarOffersExpandOnAFoldAndOpenOnATask(t *testing.T) {
	desc := func(p *goalpage.Page) []string {
		var out []string
		for _, b := range p.Keys().ShortHelp() {
			out = append(out, b.Help().Desc)
		}
		return out
	}
	p := foldedPage()
	assert.Contains(t, desc(p), "expand")
	assert.NotContains(t, desc(p), "open")
	press(p, tuitest.Key('j'))
	assert.Contains(t, desc(p), "open")
	assert.NotContains(t, desc(p), "expand")
}

func TestAngleBracketsSkipTheTasksOfAFoldAndDoNothingOnIt(t *testing.T) {
	p := foldedPage()
	press(p, tuitest.Key('>'))
	assert.Contains(t, selected(ansi.Strip(p.View())), "2 done", "a fold unblocks nothing")
	press(p, tuitest.Key('j'), tuitest.Key('<'))
	assert.Contains(t, selected(ansi.Strip(p.View())), "Open one", "o1 waits only on a task in a fold")
	press(p, tuitest.Key('>'))
	assert.Contains(t, selected(ansi.Strip(p.View())), "Open two")
	press(p, tuitest.Key('<'))
	assert.Contains(t, selected(ansi.Strip(p.View())), "Open one")
}

func TestEnterOnTheFirstTaskOfAnExpandedRunFoldsItAgain(t *testing.T) {
	p := foldedPage()
	folded := ansi.Strip(p.View())
	assert.Empty(t, press(p, tea.KeyPressMsg{Code: tea.KeyEnter}))
	assert.NotEqual(t, folded, ansi.Strip(p.View()))
	assert.Contains(t, keyDescs(p), "fold")
	assert.Empty(t, press(p, tea.KeyPressMsg{Code: tea.KeyEnter}), "enter folds, it does not open the task")
	assert.Equal(t, folded, ansi.Strip(p.View()), "the drawing is the folded one again")
	assert.Contains(t, selected(ansi.Strip(p.View())), "2 done", "the cursor is on the run's first task, now the fold")
	assert.Contains(t, keyDescs(p), "expand")
}

func keyDescs(p *goalpage.Page) []string {
	var out []string
	for _, b := range p.Keys().ShortHelp() {
		out = append(out, b.Help().Desc)
	}
	return out
}

func TestAGoalReadApartFromTheListShowsItsTitleAndItsTasks(t *testing.T) {
	s, _ := work.New(nil).Update(work.Listed{List: api.WorkListResponse{Items: []api.WorkItem{{ID: "g9.1", Type: "task", Status: "open", Title: "Orphan task", Parent: "g9"}}}})
	s, _ = s.Update(work.Shown{ID: "g9", Item: api.WorkItem{ID: "g9", Type: "goal", Status: "open", Title: "Hidden goal"}})
	p := goalpage.New("g9", &s, &artifacts.Store{}, &agents.Store{}, "", tuitest.PlainTheme())
	p.Update(tea.WindowSizeMsg{Width: 80, Height: 40})
	got := ansi.Strip(p.View())
	assert.Contains(t, got, "Hidden goal")
	assert.Contains(t, got, "Orphan task")
	assert.NotContains(t, got, "No goal")
	assert.Equal(t, "Hidden goal", p.Title())
}

func TestAt46ColumnsOnlyTheSelectedTaskOpensAndTheNowCountsStack(t *testing.T) {
	got, _ := textAt(t, 46, "g1", tuitest.Key('j'))
	assert.Equal(t, "First goal                                Open\nGoal\n\nMake it work.\n\nNow\n  ◐ 1 in progress\n  ! 1 blocked\n\n"+
		"  ●     Build it\n"+
		"  │\n"+
		"  │\n"+
		"▍ │ ●   Test it\n"+
		"▍ │ │   after start\n"+
		"▍ │ │   then  Ship it\n"+
		"  │ │\n"+
		"  ├─╯\n"+
		"  ○     Ship it\n"+
		"  │\n"+
		"  │\n"+
		"  ◇     Goal done\n\n"+
		"        Goal acceptance criteria\n"+
		"        ○ It works.", tuitest.Trimmed(got))
}

func wordyGoal(w, h int, keys ...rune) (*goalpage.Page, string) {
	var words []string
	for i := 1; i <= 120; i++ {
		words = append(words, fmt.Sprintf("word%d", i))
	}
	it := items()
	it[0].Description = strings.Join(words, " ")
	s, _ := work.New(nil).Update(work.Listed{List: api.WorkListResponse{Items: it}})
	p := goalpage.New("g1", &s, &artifacts.Store{}, &agents.Store{}, "", tuitest.PlainTheme())
	p.Update(tea.WindowSizeMsg{Width: w, Height: h})
	for _, k := range keys {
		p.Update(tuitest.Key(k))
	}
	return p, ansi.Strip(p.View())
}

func TestGoalPage_ALongDescriptionShowsFourLinesEndingInAnEllipsisAndTheGraphIsOnTheFirstScreen(t *testing.T) {
	t.Parallel()
	for _, size := range [][2]int{{120, 36}, {46, 30}} {
		_, got := wordyGoal(size[0], size[1])
		lines := strings.Split(got, "\n")
		require.LessOrEqual(t, len(lines), size[1])
		assert.True(t, strings.HasPrefix(lines[0], "First goal"), "the title is on the first row at %dx%d", size[0], size[1])
		start := slices.IndexFunc(lines, func(l string) bool { return strings.HasPrefix(l, "word1 ") })
		require.Positive(t, start)
		assert.True(t, strings.HasSuffix(strings.TrimRight(lines[start+3], " "), "…"), "the fourth line ends in an ellipsis")
		assert.NotContains(t, got, "word120")
		assert.Contains(t, got, "Build it", "the graph shows at %dx%d", size[0], size[1])
	}
}

func TestGoalPage_MShowsTheWholeDescriptionAndHidesItAgain(t *testing.T) {
	t.Parallel()
	for _, size := range [][2]int{{120, 36}, {46, 30}} {
		p, _ := wordyGoal(size[0], size[1])
		p.Update(tuitest.Key('m'))
		assert.Contains(t, strings.Join(strings.Fields(ansi.Strip(p.View())), " "), "word118 word119 word120")
		p.Update(tuitest.Key('m'))
		assert.NotContains(t, ansi.Strip(p.View()), "word120")
	}
}

func TestGoalPage_TheKeyIsInTheKeyBarOnlyForALongDescription(t *testing.T) {
	t.Parallel()
	helps := func(p *goalpage.Page) (out []string) {
		for _, b := range p.Keys().ShortHelp() {
			out = append(out, b.Help().Key)
		}
		return out
	}
	p, _ := wordyGoal(80, 30)
	assert.Contains(t, helps(p), "m")
	assert.NotContains(t, helps(awaitingPage()), "m")
	got, _ := text(t, "g1", tuitest.Key('m'))
	assert.Contains(t, got, "Make it work.")
}

// reviewPage is the goal page at this width with t2 and t4 awaiting me and t2 holding the given acceptance.
func reviewPage(width int, acceptance string) *goalpage.Page {
	s, _ := work.New(nil).Update(work.Identified{Principal: "owner"})
	it := items()
	it[2].Done, it[2].Approver, it[2].Acceptance = true, "owner", acceptance
	it[4].Done, it[4].Approver = true, "owner"
	s, _ = s.Update(work.Listed{List: api.WorkListResponse{Items: it}})
	p := goalpage.New("g1", &s, &artifacts.Store{}, &agents.Store{}, "", tuitest.PlainTheme())
	p.Update(tea.WindowSizeMsg{Width: width, Height: 60})
	return p
}

// card is the rows of the selected card: the ones that start with the selection bar.
func card(s string) string {
	var out []string
	for _, l := range strings.Split(ansi.Strip(s), "\n") {
		if strings.HasPrefix(l, "▍") {
			out = append(out, strings.TrimRight(l, " "))
		}
	}
	return strings.Join(out, "\n")
}

func TestGoalPage_TheSelectedCardOfATaskAwaitingMeOpensIntoItsAcceptanceAndTheActionRow(t *testing.T) {
	got := card(reviewPage(80, "- It builds\n- It has tests").View())
	assert.Contains(t, got, "Test it")
	assert.Contains(t, got, "• It builds")
	assert.Contains(t, got, "• It has tests")
	assert.Contains(t, got, "a  Approve    s  Send back   enter  Open task")
	assert.Less(t, strings.Index(got, "It has tests"), strings.Index(got, "Approve"), "the row is under the acceptance")
}

func TestGoalPage_OnlyTheSelectedCardOpensAndNoOtherCardGainsTheRow(t *testing.T) {
	p := reviewPage(80, "- It builds")
	assert.Equal(t, 1, strings.Count(ansi.Strip(p.View()), "Approve"), "t4 awaits me too but is not selected")

	press(p, tuitest.Key('j')) // t4: awaits me, no acceptance
	got := ansi.Strip(p.View())
	assert.Equal(t, 1, strings.Count(got, "Approve"))
	assert.NotContains(t, got, "It builds", "the acceptance of t2 closes with its card")
	assert.Contains(t, card(got), "Ship it")

	nothing, _ := text(t, "g1")
	assert.NotContains(t, nothing, "Approve", "no task awaits me")
	assert.NotContains(t, nothing, "Open task")
}

func TestGoalPage_ATaskAwaitingMeWithNoAcceptanceStillShowsTheActionRow(t *testing.T) {
	got := card(reviewPage(80, "").View())
	assert.Contains(t, got, "a  Approve    s  Send back   enter  Open task")
	assert.NotContains(t, got, "•")
}

func TestGoalPage_OnAPhoneTheActionsAreOneToALineAndTheAcceptanceWraps(t *testing.T) {
	got := card(reviewPage(40, "It builds and the whole suite passes on a clean checkout").View())
	rows := strings.Split(got, "\n")
	for _, l := range rows {
		assert.LessOrEqual(t, ansi.StringWidth(l), 40, l)
	}
	assert.Contains(t, got, "  a  Approve")
	assert.Contains(t, got, "  s  Send back\n")
	assert.Contains(t, got, "enter  Open task")
	assert.NotContains(t, got, "Approve    s")
	assert.Contains(t, got, "• It builds and")
}

func TestGoalPage_TheActionRowGoesWhileTheSendBackFormIsOpen(t *testing.T) {
	p := reviewPage(80, "- It builds")
	press(p, tuitest.Key('s'))
	assert.NotContains(t, ansi.Strip(p.View()), "Open task")
	assert.True(t, p.Focused())
}

func TestGoalPage_TheActionRowIsFilledInTheBrandColour(t *testing.T) {
	th := tuitest.Theme()
	s, _ := work.New(nil).Update(work.Identified{Principal: "owner"})
	it := items()
	it[2].Done, it[2].Approver = true, "owner"
	s, _ = s.Update(work.Listed{List: api.WorkListResponse{Items: it}})
	p := goalpage.New("g1", &s, &artifacts.Store{}, &agents.Store{}, "", th)
	p.Update(tea.WindowSizeMsg{Width: 80, Height: 60})
	var row string
	for _, l := range strings.Split(p.View(), "\n") {
		if strings.Contains(ansi.Strip(l), "Approve") {
			row = l
		}
	}
	assert.Contains(t, row, th.Filled(theme.RoleBrand, theme.RoleOnBrand).Render(" a  Approve "))
}

func TestGoalPage_ATaskAwaitingMeShowsTheNeedsMarkNotTheInProgressDot(t *testing.T) {
	got := ansi.Strip(awaitingPage().View())
	assert.Regexp(t, "◆ +Test it", got)
	assert.NotRegexp(t, "● +Test it", got)
}

func TestGoalPage_TheStateAtTheRightOfTheTitleSaysWhatWaitsOnWhom(t *testing.T) {
	first := func(s string) string { return strings.SplitN(ansi.Strip(s), "\n", 2)[0] }
	got := first(awaitingPage().View())
	assert.True(t, strings.HasSuffix(got, "1 task needs review"), got)
	assert.NotContains(t, got, "Open")

	plain, _ := text(t, "g1")
	assert.True(t, strings.HasSuffix(strings.TrimSpace(strings.SplitN(plain, "\n", 2)[0]), "1 task in progress"), plain)

	two := reviewPage(80, "")
	assert.Contains(t, first(two.View()), "2 tasks need review")
	assert.Contains(t, first(two.View()), "First goal")
}

func TestGoalPage_TheNeedsReviewStateIsInTheNeedsColour(t *testing.T) {
	th := tuitest.Theme()
	s, _ := work.New(nil).Update(work.Identified{Principal: "owner"})
	it := items()
	it[2].Done, it[2].Approver = true, "owner"
	s, _ = s.Update(work.Listed{List: api.WorkListResponse{Items: it}})
	p := goalpage.New("g1", &s, &artifacts.Store{}, &agents.Store{}, "", th)
	p.Update(tea.WindowSizeMsg{Width: 80, Height: 40})
	assert.Contains(t, p.View(), th.Fg(theme.RoleNeeds).Render("1 task needs review"))
}
