package tui

import (
	"errors"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/exp/teatest/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/config"
	"github.com/eleonorayaya/utena/internal/tui/common"
	"github.com/eleonorayaya/utena/internal/tui/keymap"
	"github.com/eleonorayaya/utena/internal/tui/pages/diffpage"
	"github.com/eleonorayaya/utena/internal/tui/pages/goalpage"
	"github.com/eleonorayaya/utena/internal/tui/pages/taskpage"
	"github.com/eleonorayaya/utena/internal/tui/pages/today"
	"github.com/eleonorayaya/utena/internal/tui/store"
	"github.com/eleonorayaya/utena/internal/tui/store/agents"
	"github.com/eleonorayaya/utena/internal/tui/store/artifacts"
	"github.com/eleonorayaya/utena/internal/tui/store/comments"
	"github.com/eleonorayaya/utena/internal/tui/store/diff"
	"github.com/eleonorayaya/utena/internal/tui/store/projects"
	"github.com/eleonorayaya/utena/internal/tui/store/toasts"
	"github.com/eleonorayaya/utena/internal/tui/store/work"
	"github.com/eleonorayaya/utena/internal/tui/theme"
	"github.com/eleonorayaya/utena/internal/tui/tuitest"
)

type testPage struct {
	theme *theme.Theme
	got   []string
	size  tea.WindowSizeMsg
}

func (p *testPage) Title() string { return "Today" }
func (p *testPage) Keys() keymap.KeyMap {
	next, open, approve := keymap.Bind("n", "next", "n"), keymap.Bind("enter", "open", "enter"), keymap.Bind("a", "approve", "a")
	return keymap.PageKeys{Short: []key.Binding{next, open}, Full: [][]key.Binding{{next, open, approve}}}
}

func (p *testPage) Focused() bool { return false }
func (p *testPage) Init() tea.Cmd { return nil }

func (p *testPage) setTheme(t *theme.Theme) { p.theme = t }

func (p *testPage) View() string {
	return p.theme.Fg(theme.RoleText).Render(strings.Repeat("word ", 60))
}

func (p *testPage) Update(msg tea.Msg) (common.Page, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		p.got = append(p.got, msg.String())
	case tea.WindowSizeMsg:
		p.size = msg
	}
	return p, nil
}

// deliver runs the command of a key as the runtime would and hands its message back to the frame.
func deliver(m *Model, cmd tea.Cmd) {
	if cmd != nil {
		_, _ = m.Update(cmd())
	}
}

func sized(m *Model, w, h int) *Model {
	_, _ = m.Update(tea.WindowSizeMsg{Width: w, Height: h})
	return m
}

func send(m *Model, s string) tea.Cmd {
	var k tea.KeyPressMsg
	switch s {
	case "esc":
		k = tea.KeyPressMsg{Code: tea.KeyEscape}
	case "tab":
		k = tea.KeyPressMsg{Code: tea.KeyTab}
	case "ctrl+c":
		k = tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}
	default:
		k = tea.KeyPressMsg{Code: rune(s[0]), Text: s}
	}
	_, cmd := m.Update(k)
	return cmd
}

// needs tells the frame, as the work store's answers would, that n tasks await the caller.
func needs(m *Model, n int) {
	_, _ = m.Update(work.Identified{Principal: "owner"})
	_, _ = m.Update(work.Listed{List: tuitest.Approvals(n)})
}

func lines(m *Model) []string { return strings.Split(ansi.Strip(m.render()), "\n") }

func TestColumnWidth(t *testing.T) {
	assert.Equal(t, 100, ColumnWidth(210))
	assert.Equal(t, 100, ColumnWidth(108))
	assert.Equal(t, 92, ColumnWidth(100))
	assert.Equal(t, 43, ColumnWidth(46), "a phone: one blank on the left, two on the right")
	assert.Equal(t, 21, ColumnWidth(24))
	assert.Equal(t, 7, ColumnWidth(10))
}

func TestFrameNeverOverflowsFrom46To210(t *testing.T) {
	for w := 46; w <= 210; w++ {
		for _, overlay := range []bool{false, true} {
			m := sized(New(Options{Root: root(&testPage{})}), w, 30)
			needs(m, 5)
			if overlay {
				send(m, "?")
			}
			ls := lines(m)
			require.Len(t, ls, 30, "w=%d", w)
			for _, l := range ls {
				require.LessOrEqual(t, ansi.StringWidth(l), w, "w=%d line %q", w, l)
			}
		}
	}
}

func TestColumnIsCentred(t *testing.T) {
	m := sized(New(Options{Root: root(&testPage{})}), 210, 20)
	needs(m, 5)
	first := lines(m)[0]
	assert.Equal(t, 55, len(first)-len(strings.TrimLeft(first, " ")))
	assert.Contains(t, first, "◆ 5 need you")
}

func TestHeaderShowsLocationAndCountOnlyWhenSomethingNeedsYou(t *testing.T) {
	m := sized(New(Options{Root: root(&testPage{})}), 100, 20)
	assert.Contains(t, lines(m)[0], "Today")
	assert.NotContains(t, lines(m)[0], "need you")
	needs(m, 3)
	assert.Contains(t, lines(m)[0], "◆ 3 need you")
}

func TestKeyBarShowsPageKeysAndMore(t *testing.T) {
	m := sized(New(Options{Root: root(&testPage{})}), 100, 20)
	ls := lines(m)
	bar := ls[len(ls)-1]
	assert.Contains(t, bar, "n next")
	assert.Contains(t, bar, "enter open")
	assert.Contains(t, bar, "? more")
	assert.NotContains(t, bar, "approve")
}

func TestQuestionMarkOpensAndClosesTheOverlay(t *testing.T) {
	p := &testPage{}
	m := sized(New(Options{Root: root(p), Warning: "theme.json: 2 values ignored"}), 100, 24)
	send(m, "?")
	body := strings.Join(lines(m), "\n")
	assert.Contains(t, body, "approve")
	assert.Contains(t, body, "quit")
	assert.Contains(t, body, "theme.json: 2 values ignored")
	send(m, "n")
	assert.Empty(t, p.got, "keys do not reach the page under the overlay")
	deliver(m, send(m, "esc"))
	assert.Empty(t, m.overlays)
	send(m, "n")
	assert.Equal(t, []string{"n"}, p.got)
	send(m, "?")
	deliver(m, send(m, "?"))
	assert.Empty(t, m.overlays)
}

func TestQuitKeys(t *testing.T) {
	m := sized(New(Options{}), 80, 20)
	for _, k := range []string{"q", "ctrl+c"} {
		cmd := send(m, k)
		require.NotNil(t, cmd, k)
		_, isQuit := cmd().(tea.QuitMsg)
		assert.True(t, isQuit, k)
	}
	send(m, "?")
	cmd := send(m, "q")
	require.NotNil(t, cmd)
}

func TestOpenMsgOpensTheRoutesPageAndAnUnknownRouteOpensNothing(t *testing.T) {
	var opened string
	m := New(Options{Routes: map[string]func(string, *store.Stores, *theme.Theme) common.Page{"goal": func(id string, _ *store.Stores, t *theme.Theme) common.Page {
		opened = id
		return &testPage{theme: t}
	}}})
	_, _ = m.Update(common.OpenMsg{Route: "task", ID: "t1"})
	assert.Len(t, m.pages, 1)
	_, _ = m.Update(common.OpenMsg{Route: "goal", ID: "g1"})
	assert.Len(t, m.pages, 2)
	assert.Equal(t, "g1", opened)
}

func TestOpeningAGoalAndGoingBackKeepsTheListSelection(t *testing.T) {
	m := New(Options{Root: func(s *store.Stores, t *theme.Theme) common.Page {
		return today.New(s.Work, s.Agents, s.Projects, "", t)
	}, Routes: map[string]func(string, *store.Stores, *theme.Theme) common.Page{"goal": func(id string, s *store.Stores, t *theme.Theme) common.Page {
		return goalpage.New(id, s.Work, s.Artifacts, s.Agents, "", t)
	}}})
	sized(m, 80, 24)
	_, _ = m.Update(work.Listed{List: api.WorkListResponse{Items: []api.WorkItem{
		{ID: "g1", Type: "goal", Status: "open", Title: "First goal"},
		{ID: "g2", Type: "goal", Status: "open", Title: "Second goal", Description: "Why."},
	}}})
	send(m, "j")
	_, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	_, _ = m.Update(cmd())
	assert.Contains(t, ansi.Strip(m.render()), "Why.")
	_, cmd = m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	_, _ = m.Update(cmd())
	assert.Contains(t, ansi.Strip(m.render()), "▍ ○ Second goal")
}

func TestOpeningATaskAndGoingBackSelectsItOnTheGoal(t *testing.T) {
	m := New(Options{Root: func(s *store.Stores, t *theme.Theme) common.Page {
		return today.New(s.Work, s.Agents, s.Projects, "", t)
	}, Routes: map[string]func(string, *store.Stores, *theme.Theme) common.Page{
		"goal": func(id string, s *store.Stores, t *theme.Theme) common.Page {
			return goalpage.New(id, s.Work, s.Artifacts, s.Agents, "", t)
		},
		"task": func(id string, s *store.Stores, t *theme.Theme) common.Page {
			return taskpage.New(id, s.Work, s.Artifacts, s.Comments, s.Diff, t)
		},
	}})
	sized(m, 80, 24)
	_, _ = m.Update(work.Listed{List: api.WorkListResponse{Items: []api.WorkItem{
		{ID: "g1", Type: "goal", Status: "open", Title: "First goal"},
		{ID: "t1", Type: "task", Status: "open", Title: "Build it", Parent: "g1"},
		{ID: "t2", Type: "task", Status: "open", Title: "Test it", Parent: "g1", Description: "Run them."},
	}}})
	_, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	_, _ = m.Update(cmd())
	send(m, "j")
	_, cmd = m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	_, _ = m.Update(cmd())
	assert.Contains(t, ansi.Strip(m.render()), "Run them.")
	_, cmd = m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	_, _ = m.Update(cmd())
	assert.Contains(t, ansi.Strip(m.render()), "●   Test it")
}

func backModel() *Model {
	m := New(Options{Root: func(s *store.Stores, t *theme.Theme) common.Page {
		return today.New(s.Work, s.Agents, s.Projects, "", t)
	}, Routes: map[string]func(string, *store.Stores, *theme.Theme) common.Page{
		"goal": func(id string, s *store.Stores, t *theme.Theme) common.Page {
			return goalpage.New(id, s.Work, s.Artifacts, s.Agents, "", t)
		},
		"task": func(id string, s *store.Stores, t *theme.Theme) common.Page {
			return taskpage.New(id, s.Work, s.Artifacts, s.Comments, s.Diff, t)
		},
	}})
	sized(m, 80, 40)
	_, _ = m.Update(work.Listed{List: api.WorkListResponse{Items: []api.WorkItem{
		{ID: "g1", Type: "goal", Status: "open", Title: "First goal"},
		{ID: "t1", Type: "task", Status: "open", Title: "Build it", Parent: "g1"},
		{ID: "t2", Type: "task", Status: "open", Title: "Test it", Parent: "g1", After: []string{"t1"}, Description: "Run them."},
	}}})
	return m
}

func TestGoingBackFromATaskReachedByGreaterSelectsThatTaskOnTheGoal(t *testing.T) {
	m := backModel()
	_, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	runAll(m, cmd)
	_, cmd = m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	runAll(m, cmd)
	assert.Contains(t, ansi.Strip(m.render()), "First goal › Build it")
	runAll(m, send(m, ">"))
	assert.Contains(t, ansi.Strip(m.render()), "First goal › Test it")
	runAll(m, send(m, "esc"))
	var marked []string
	for _, l := range lines(m) {
		if strings.HasPrefix(strings.TrimSpace(l), "▍") {
			marked = append(marked, l)
		}
	}
	require.NotEmpty(t, marked, ansi.Strip(m.render()))
	assert.Contains(t, marked[0], "Test it")
}

func TestGoingBackFromATaskOpenedOnTodayIsUnchanged(t *testing.T) {
	m := backModel()
	before := ansi.Strip(m.render())
	_, cmd := m.Update(common.OpenMsg{Route: "task", ID: "t2"})
	runAll(m, cmd)
	assert.Contains(t, ansi.Strip(m.render()), "Run them.")
	runAll(m, send(m, "esc"))
	assert.Equal(t, before, ansi.Strip(m.render()))
}

func TestApprovingATaskGoesBackToItsGoalWithTheNextTaskThatNeedsMeSelected(t *testing.T) {
	m := New(Options{Root: func(s *store.Stores, t *theme.Theme) common.Page {
		return today.New(s.Work, s.Agents, s.Projects, "", t)
	}, Routes: map[string]func(string, *store.Stores, *theme.Theme) common.Page{
		"goal": func(id string, s *store.Stores, t *theme.Theme) common.Page {
			return goalpage.New(id, s.Work, s.Artifacts, s.Agents, "", t)
		},
		"task": func(id string, s *store.Stores, t *theme.Theme) common.Page {
			return taskpage.New(id, s.Work, s.Artifacts, s.Comments, s.Diff, t)
		},
	}})
	sized(m, 80, 24)
	list := func(t1 string) api.WorkListResponse {
		return api.WorkListResponse{Items: []api.WorkItem{
			{ID: "g1", Type: "goal", Status: "open", Title: "First goal"},
			{ID: "t1", Type: "task", Status: t1, Title: "Build it", Parent: "g1", Done: true, Approver: "owner"},
			{ID: "t2", Type: "task", Status: "in_progress", Title: "Test it", Parent: "g1", Done: true, Approver: "owner"},
		}}
	}
	_, _ = m.Update(work.Identified{Principal: "owner"})
	_, _ = m.Update(work.Listed{List: list("in_progress")})
	send(m, "j")
	send(m, "j")
	for range 2 { // the goal, then its first task that needs me
		_, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
		_, _ = m.Update(cmd())
	}
	assert.Contains(t, ansi.Strip(m.render()), "Waiting for your approval")
	_, _ = m.Update(work.Listed{List: list("closed")})
	_, cmd := m.Update(work.Approved{ID: "t1"})
	_, _ = m.Update(cmd())
	got := ansi.Strip(m.render())
	assert.NotContains(t, got, "Waiting for your approval")
	assert.Contains(t, got, "◆   Test it")
}

func TestEnterOnANeedsYouRowOpensTheTaskAndEscComesBack(t *testing.T) {
	m := New(Options{Root: func(s *store.Stores, t *theme.Theme) common.Page {
		return today.New(s.Work, s.Agents, s.Projects, "", t)
	}, Routes: map[string]func(string, *store.Stores, *theme.Theme) common.Page{
		"task": func(id string, s *store.Stores, t *theme.Theme) common.Page {
			return taskpage.New(id, s.Work, s.Artifacts, s.Comments, s.Diff, t)
		},
	}})
	sized(m, 80, 24)
	_, _ = m.Update(work.Identified{Principal: "owner"})
	_, _ = m.Update(work.Listed{List: api.WorkListResponse{Items: []api.WorkItem{
		{ID: "g1", Type: "goal", Status: "open", Title: "First goal"},
		{ID: "t1", Type: "task", Status: "in_progress", Title: "Build it", Parent: "g1", Done: true, Approver: "owner", Description: "Built."},
	}}})
	assert.Contains(t, ansi.Strip(m.render()), "n next")
	_, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	_, _ = m.Update(cmd())
	assert.Contains(t, ansi.Strip(m.render()), "Built.")
	_, cmd = m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	_, _ = m.Update(cmd())
	assert.Contains(t, ansi.Strip(m.render()), "▍ ◆ Build it")
}

type typing struct{ testPage }

func (typing) Focused() bool { return true }
func (typing) Init() tea.Cmd { return nil }
func (p *typing) Update(msg tea.Msg) (common.Page, tea.Cmd) {
	_, cmd := p.testPage.Update(msg)
	return p, cmd
}

func TestAPageThatIsFocusedGetsQAndQuestionMark(t *testing.T) {
	p := &typing{}
	m := sized(New(Options{Root: root(p)}), 80, 20)
	assert.Nil(t, send(m, "q"))
	send(m, "?")
	assert.Empty(t, m.overlays)
	assert.Equal(t, []string{"q", "?"}, p.got)
	cmd := send(m, "ctrl+c")
	require.NotNil(t, cmd)
}

func TestQQuitsAndQuestionMarkOpensHelpOnPagesWithAnEmptyList(t *testing.T) {
	w := &work.Store{}
	for name, p := range map[string]common.Page{"today": today.New(w, &agents.Store{}, &projects.Store{}, "", tuitest.PlainTheme()), "goalpage": goalpage.New("g1", w, &artifacts.Store{}, &agents.Store{}, "", tuitest.PlainTheme())} {
		m := sized(New(Options{Root: func(*store.Stores, *theme.Theme) common.Page { return p }}), 80, 20)
		send(m, "?")
		assert.Len(t, m.overlays, 1, name)
		m = sized(New(Options{Root: func(*store.Stores, *theme.Theme) common.Page { return p }}), 80, 20)
		cmd := send(m, "q")
		require.NotNil(t, cmd, name)
		_, quit := cmd().(tea.QuitMsg)
		assert.True(t, quit, name)
	}
}

func TestPushAndPop(t *testing.T) {
	m := sized(New(Options{}), 80, 20)
	_, _ = m.Update(common.PushMsg{Page: &testPage{theme: m.theme}})
	assert.Contains(t, lines(m)[0], "Today")
	_, _ = m.Update(common.PopMsg{})
	assert.Contains(t, lines(m)[0], "utena")
	_, _ = m.Update(common.PopMsg{})
	assert.Len(t, m.pages, 1)
}

func TestTinyScreensDoNotPanic(t *testing.T) {
	for _, s := range [][2]int{{0, 0}, {1, 1}, {10, 3}, {20, 4}, {46, 5}} {
		m := sized(New(Options{Root: root(&testPage{})}), s[0], s[1])
		_ = m.render()
	}
}

var sgrColourRE = regexp.MustCompile("\x1b\\[[0-9;]*[34]8;2;(\\d+);(\\d+);(\\d+)[;m]")

func TestEveryColourDrawnIsAThemeToken(t *testing.T) {
	file := config.Theme{Tokens: map[string]config.ThemeColor{"brand": {Light: "#010203", Dark: "#040506"}}}
	for _, dark := range []bool{false, true} {
		m := New(Options{Root: root(&testPage{}), Theme: file})
		m.termDark = dark
		m.retheme()
		sized(m, 100, 20)
		needs(m, 2)
		allowed := map[string]bool{}
		for _, r := range theme.Roles {
			rr, g, b, _ := m.theme.Color(r).RGBA()
			allowed[strconv.Itoa(int(rr>>8))+","+strconv.Itoa(int(g>>8))+","+strconv.Itoa(int(b>>8))] = true
		}
		found := sgrColourRE.FindAllStringSubmatch(m.render(), -1)
		require.NotEmpty(t, found)
		for _, f := range found {
			assert.True(t, allowed[f[1]+","+f[2]+","+f[3]], "dark=%v colour %v", dark, f[1:])
		}
	}
}

func TestNoColorPaintsNothing(t *testing.T) {
	m := sized(New(Options{Root: root(&testPage{}), NoColor: true}), 100, 20)
	needs(m, 2)
	out := m.render()
	assert.NotRegexp(t, "[34]8;[25];", out)
	assert.Contains(t, ansi.Strip(out), "◆ 2 need you")
}

func TestThePageGetsTheSpaceLeftAfterTheChromeAsAWindowSizeMsg(t *testing.T) {
	p := &testPage{}
	sized(New(Options{Root: root(p)}), 100, 30)
	assert.Equal(t, tea.WindowSizeMsg{Width: 92, Height: 26}, p.size)
	q := &testPage{}
	m := sized(New(Options{Root: root(p)}), 46, 20)
	_, _ = m.Update(common.PushMsg{Page: q})
	assert.Equal(t, tea.WindowSizeMsg{Width: 43, Height: 16}, q.size, "a pushed page is sized before its first View")
	_, _ = m.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	assert.Equal(t, tea.WindowSizeMsg{Width: 100, Height: 36}, q.size)
	assert.Equal(t, tea.WindowSizeMsg{Width: 100, Height: 36}, p.size, "every page on the stack follows")
}

func TestAnOverlayIsAStackThatEscClosesOneAtATime(t *testing.T) {
	m := sized(New(Options{Root: root(&testPage{})}), 100, 24)
	send(m, "?")
	require.Len(t, m.overlays, 1)
	deliver(m, send(m, "esc"))
	assert.Empty(t, m.overlays)
}

// goldenPage is the page the frame is driven with: two bar keys, one more under ?.
type goldenPage struct{ theme *theme.Theme }

func (*goldenPage) Title() string { return "Today" }
func (*goldenPage) Keys() keymap.KeyMap {
	a, b, c := keymap.Bind("n", "next", "n"), keymap.Bind("enter", "open", "enter"), keymap.Bind("a", "approve", "a")
	return keymap.PageKeys{Short: []key.Binding{a, b}, Full: [][]key.Binding{{a, b, c}}}
}
func (*goldenPage) Focused() bool                           { return false }
func (*goldenPage) Init() tea.Cmd                           { return nil }
func (p *goldenPage) Update(tea.Msg) (common.Page, tea.Cmd) { return p, nil }
func (p *goldenPage) setTheme(t *theme.Theme)               { p.theme = t }
func (p *goldenPage) View() string {
	return p.theme.Fg(theme.RoleText).Render(strings.Repeat("word ", 60)) + "\n" + p.theme.Bold(theme.RoleBrand).Render("Needs you")
}

// root gives the frame a test page, which draws with the theme the frame keeps current.
func root(p interface {
	common.Page
	setTheme(*theme.Theme)
},
) func(*store.Stores, *theme.Theme) common.Page {
	return func(_ *store.Stores, t *theme.Theme) common.Page { p.setTheme(t); return p }
}

// drive runs the frame as a program at the given size, sends the messages and returns the frame as it was
// drawn last.
func drive(t *testing.T, opts Options, need, w, h int, msgs ...tea.Msg) string {
	t.Helper()
	m := New(opts)
	needs(m, need)
	final, ok := tuitest.Run(t, m, w, h, msgs...).(*Model)
	require.True(t, ok)
	return final.render()
}

func rows(frame string) []string {
	out := strings.Split(ansi.Strip(frame), "\n")
	for i, l := range out {
		out[i] = strings.TrimRight(l, " ")
	}
	return out
}

func TestThePageSitsInTheColumnBetweenTheHeaderAndTheKeyBar(t *testing.T) {
	opts := Options{Root: root(&goldenPage{}), NoColor: true}
	got := rows(drive(t, opts, 5, 80, 24))
	require.Len(t, got, 24)
	assert.True(t, strings.HasPrefix(got[0], "    utena  Today"), got[0])
	assert.True(t, strings.HasSuffix(got[0], "◆ 5 need you"), got[0])
	assert.Equal(t, "", got[1])
	assert.Equal(t, "    word word word word word word word word word word word word word word w…", got[2])
	assert.Equal(t, "    Needs you", got[3])
	assert.Equal(t, "    n next   enter open   ? more", got[23], "80 columns cannot show the pane, so tab is not listed")
}

func TestThePageIsCutToTheNarrowerColumnAt46Columns(t *testing.T) {
	got := rows(drive(t, Options{Root: root(&goldenPage{}), NoColor: true}, 5, 46, 24))
	assert.Equal(t, " utena  Today                            ◆ 5", got[0])
	assert.Equal(t, " word word word word word word word word wo…", got[2])
	assert.Equal(t, " Needs you", got[3])
	assert.Equal(t, " n next  enter open  ? more", got[23], "a phone's key bar has no tab")
}

func TestTheHelpOverlayReplacesThePageWithTheKeysTheWarningAndTheCloseBar(t *testing.T) {
	opts := Options{Root: root(&goldenPage{}), NoColor: true, Warning: "theme.json: 2 values ignored"}
	got := rows(drive(t, opts, 5, 80, 24, tuitest.Key('?')))
	assert.True(t, strings.HasPrefix(got[0], "    utena  Today"), got[0])
	assert.Equal(t, []string{
		"    Keys", "",
		"      n       next",
		"      enter   open",
		"      a       approve", "",
		"    Everywhere", "",
		"      ?       show or hide all keys",
		"      g t     go to the first page",
		"      g g     go to goals",
		"      g p     go to the parent",
		"      q       quit",
		"      ctrl+c  quit", "",
		"    ! theme.json: 2 values ignored",
	}, got[2:18])
	assert.NotContains(t, strings.Join(got, "\n"), "word word")
	assert.Equal(t, "    ? close   q quit", got[23])
}

func TestTheGChordsAreShortLinesThatFitAt46And120Columns(t *testing.T) {
	for _, w := range []int{46, 120} {
		got := strings.Join(rows(drive(t, Options{Root: root(&goldenPage{}), NoColor: true}, 5, w, 24, tuitest.Key('?'))), "\n")
		for _, line := range []string{"g t     go to the first page", "g g     go to goals", "g p     go to the parent"} {
			assert.Contains(t, got, line, "width %d", w)
		}
		// The pane's chords are listed only where the pane can show.
		assert.Equal(t, w >= 120, strings.Contains(got, "g s     go to the side pane"), "width %d", w)
		assert.Equal(t, w >= 120, strings.Contains(got, "g a     go to agents"), "width %d", w)
		assert.NotContains(t, got, "…", "width %d", w)
	}
}

func TestKeysDriveTheFrame(t *testing.T) {
	tm := teatest.NewTestModel(t, New(Options{Root: root(&goldenPage{}), NoColor: true}), teatest.WithInitialTermSize(100, 24))
	teatest.WaitFor(t, tm.Output(), tuitest.Contains("n next"))
	tm.Send(tuitest.Key('?'))
	teatest.WaitFor(t, tm.Output(), tuitest.Contains("Everywhere"))
	tm.Send(tuitest.Key(tea.KeyEscape))
	teatest.WaitFor(t, tm.Output(), tuitest.Contains("n next"))
	tm.Send(tuitest.Key('q'))
	final, ok := tm.FinalModel(t, teatest.WithFinalTimeout(5*time.Second)).(*Model)
	require.True(t, ok)
	assert.Empty(t, final.overlays)
}

func TestCtrlCQuitsFromTheOverlay(t *testing.T) {
	final, ok := tuitest.Run(t, New(Options{Root: root(&goldenPage{}), NoColor: true}), 80, 20, tuitest.Key('?'), tuitest.CtrlC()).(*Model)
	require.True(t, ok)
	assert.Len(t, final.overlays, 1)
}

func TestTheHeaderCountComesFromTheWorkStoreAndFollowsThePoll(t *testing.T) {
	fake := tuitest.NewFakeWork(tuitest.Approvals(3))
	tm := teatest.NewTestModel(t, New(Options{Root: root(&testPage{}), Work: fake, NoColor: true}), teatest.WithInitialTermSize(100, 24))
	teatest.WaitFor(t, tm.Output(), tuitest.Contains("◆ 3 need you"))
	fake.Set(tuitest.Approvals(1), nil)
	tm.Send(work.Polled{})
	require.Eventually(t, func() bool { return len(fake.Calls()) == 3 }, 5*time.Second, 10*time.Millisecond)
	time.Sleep(50 * time.Millisecond)
	tm.Send(tea.QuitMsg{})
	final, ok := tm.FinalModel(t, teatest.WithFinalTimeout(5*time.Second)).(*Model)
	require.True(t, ok)
	assert.Contains(t, ansi.Strip(final.render()), "◆ 1 need you")
	assert.Equal(t, []string{"whoami", "list", "list"}, fake.Calls(), "who I am once, then one list per refresh")
}

func TestAToastShowsAboveTheKeyBarUntilItExpires(t *testing.T) {
	m := sized(New(Options{Root: root(&testPage{}), NoColor: true}), 100, 20)
	_, cmd := m.Update(toasts.Toast{Text: "Could not approve x"})
	require.NotNil(t, cmd, "the frame starts the toast's timer")
	ls := lines(m)
	require.Len(t, ls, 20)
	assert.Equal(t, "Could not approve x", strings.TrimSpace(ls[len(ls)-2]))
	send(m, "j")
	assert.Equal(t, "Could not approve x", strings.TrimSpace(lines(m)[19-1]), "a key does not clear it")
	_, _ = m.Update(m.toasts.Expiry()())
	ls = lines(m)
	assert.Equal(t, "", strings.TrimSpace(ls[len(ls)-2]))
	assert.Contains(t, m.pages[0].(*testPage).got, "j", "the key still reaches the page")
}

func TestAFailedApproveShowsAToastAboveTheKeyBarAndLeavesTheRefreshAlone(t *testing.T) {
	fake := tuitest.NewFakeWork(tuitest.Approvals(1))
	tm := teatest.NewTestModel(t, New(Options{Root: root(&testPage{}), Work: fake, NoColor: true}), teatest.WithInitialTermSize(100, 20))
	teatest.WaitFor(t, tm.Output(), tuitest.Contains("◆ 1 need you"))
	tm.Send(work.Approved{ID: "ut-1", Err: errors.New("refused")})
	teatest.WaitFor(t, tm.Output(), tuitest.Contains("Could not approve ut-1: refused"))
	tm.Send(tea.QuitMsg{})
	final, ok := tm.FinalModel(t, teatest.WithFinalTimeout(5*time.Second)).(*Model)
	require.True(t, ok)
	ls := strings.Split(ansi.Strip(final.render()), "\n")
	assert.Equal(t, "Could not approve ut-1: refused", strings.TrimSpace(ls[len(ls)-2]))
	assert.Contains(t, ls[0], "◆ 1 need you")
	assert.NoError(t, final.stores.Err(), "the refresh error is untouched")
}

func TestSeveralFailedApprovesAreListedOnTheToastLine(t *testing.T) {
	m := sized(New(Options{Root: root(&testPage{}), Work: tuitest.NewFakeWork(tuitest.Approvals(2)), NoColor: true}), 100, 20)
	_, _ = m.Update(work.Approved{ID: "ut-1", Err: errors.New("refused")})
	_, _ = m.Update(work.Approved{ID: "ut-2", Err: errors.New("refused")})
	ls := lines(m)
	assert.Equal(t, "Could not approve ut-1: refused  Could not approve ut-2: refused", strings.TrimSpace(ls[len(ls)-2]))
}

func TestABulkApproveSkipsATaskAlreadyInFlight(t *testing.T) {
	fake := tuitest.NewFakeWork(tuitest.Approvals(2))
	m := sized(New(Options{Root: root(&testPage{}), Work: fake, NoColor: true}), 100, 20)
	_, first := m.Update(work.ApproveMsg{ID: "ut-1"})
	_, again := m.Update(work.ApproveMsg{ID: "ut-1"})
	_, other := m.Update(work.ApproveMsg{ID: "ut-2"})
	assert.Nil(t, again, "ut-1 is in flight")
	require.NotNil(t, first)
	require.NotNil(t, other)
	first()
	other()
	assert.Equal(t, []string{"approve ut-1", "approve ut-2"}, fake.Calls())
}

func TestSendBackMsgSendsThroughTheServerAndARefusalIsAToast(t *testing.T) {
	fake := tuitest.NewFakeWork(tuitest.Approvals(1))
	m := sized(New(Options{Root: root(&testPage{}), Work: fake, NoColor: true}), 100, 20)
	_, cmd := m.Update(work.SendBackMsg{ID: "ut-1", Reason: "no"})
	require.NotNil(t, cmd)
	assert.Equal(t, work.SentBack{ID: "ut-1"}, cmd())
	assert.Equal(t, []string{"sendback ut-1 no"}, fake.Calls())
	_, _ = m.Update(work.SentBack{ID: "ut-1", Err: errors.New("refused")})
	ls := lines(m)
	assert.Equal(t, "Could not send back ut-1: refused", strings.TrimSpace(ls[len(ls)-2]))
}

func TestAFailedRefreshShowsTheErrorLineAndRRetries(t *testing.T) {
	fake := tuitest.NewFakeWork(tuitest.Approvals(1))
	fake.Set(tuitest.Approvals(1), errors.New("boom"))
	tm := teatest.NewTestModel(t, New(Options{Root: root(&testPage{}), Work: fake, NoColor: true}), teatest.WithInitialTermSize(100, 20))
	teatest.WaitFor(t, tm.Output(), tuitest.Contains("boom   r retry"))
	fake.Set(tuitest.Approvals(1), nil)
	tm.Send(tuitest.Key('r'))
	teatest.WaitFor(t, tm.Output(), tuitest.Contains("◆ 1 need you"))
	tm.Send(tea.QuitMsg{})
	final, ok := tm.FinalModel(t, teatest.WithFinalTimeout(5*time.Second)).(*Model)
	require.True(t, ok)
	assert.Equal(t, "", strings.TrimSpace(strings.Split(ansi.Strip(final.render()), "\n")[1]), "a refresh that works clears the error")
}

func TestAFailedApproveIsAToastAndLeavesTheErrorLineAlone(t *testing.T) {
	m := sized(New(Options{Root: root(&testPage{}), NoColor: true}), 100, 20)
	_, _ = m.Update(work.Approved{ID: "ut-1", Err: errors.New("refused")})
	assert.Equal(t, "", strings.TrimSpace(lines(m)[1]))
	assert.NoError(t, m.stores.Err())
}

func TestOfflineShowsAtTheRightOfTheKeyBarWithTheLastUpdateAndKeepsTheData(t *testing.T) {
	m := sized(New(Options{Root: root(&testPage{}), NoColor: true}), 100, 20)
	needs(m, 3)
	_, _ = m.Update(work.Listed{Err: tuitest.ClosedPortError()})
	ls := lines(m)
	bar := ls[len(ls)-1]
	assert.Contains(t, bar, "? more")
	assert.True(t, strings.HasSuffix(strings.TrimSpace(bar), "offline · updated "+m.stores.Updated().Format("15:04")), bar)
	assert.Equal(t, "", strings.TrimSpace(ls[1]), "offline is on the key bar, not the error line")
	assert.Contains(t, ls[0], "◆ 3 need you", "the data stays")

	needs(m, 2)
	assert.NotContains(t, lines(m)[len(ls)-1], "offline", "the next list that arrives recovers")
}

func TestRDoesNothingWithoutAnError(t *testing.T) {
	fake := tuitest.NewFakeWork(tuitest.Approvals(1))
	m := sized(New(Options{Root: root(&testPage{}), Work: fake, NoColor: true}), 100, 20)
	assert.Nil(t, send(m, "r"))
	assert.Empty(t, fake.Calls())
}

func TestDoneMsgMarksDoneThroughTheServerAndARefusalIsAToast(t *testing.T) {
	fake := tuitest.NewFakeWork(tuitest.Approvals(1))
	m := sized(New(Options{Root: root(&testPage{}), Work: fake, NoColor: true}), 100, 20)
	_, cmd := m.Update(work.DoneMsg{ID: "g1"})
	require.NotNil(t, cmd)
	assert.Equal(t, work.Completed{ID: "g1"}, cmd())
	assert.Equal(t, []string{"done g1"}, fake.Calls())
	_, _ = m.Update(work.Completed{ID: "g1", Err: errors.New("refused")})
	ls := lines(m)
	assert.Equal(t, "Could not mark g1 done: refused", strings.TrimSpace(ls[len(ls)-2]))
}

func TestApproveMsgApprovesThroughTheServerAndTheListIsReadAgain(t *testing.T) {
	fake := tuitest.NewFakeWork(tuitest.Approvals(1))
	tm := teatest.NewTestModel(t, New(Options{Root: root(&testPage{}), Work: fake, NoColor: true}), teatest.WithInitialTermSize(100, 20))
	teatest.WaitFor(t, tm.Output(), tuitest.Contains("◆ 1 need you"))
	tm.Send(work.ApproveMsg{ID: "ut-1"})
	require.Eventually(t, func() bool {
		c := fake.Calls()
		return len(c) > 0 && c[len(c)-1] == "list" && slices.Contains(c, "approve ut-1")
	}, 2*time.Second, 10*time.Millisecond)
	tm.Send(tea.QuitMsg{})
	tm.WaitFinished(t, teatest.WithFinalTimeout(5*time.Second))
}

func TestArtifactRequestsGoThroughTheFramesStoreAndItsAnswersToTheStore(t *testing.T) {
	fake := tuitest.NewFakeArtifacts(map[string][]tuitest.Version{"t1": {{Name: "plan.md", Body: "# Hi"}}})
	m := New(Options{Artifacts: fake, NoColor: true})
	_, cmd := m.Update(artifacts.ListMsg{Item: "t1"})
	require.NotNil(t, cmd)
	assert.True(t, m.stores.Artifacts.Artifacts("t1").Loading)
	_, _ = m.Update(cmd())
	got := m.stores.Artifacts.Artifacts("t1")
	assert.False(t, got.Loading)
	require.Len(t, got.Data, 1)
	assert.Equal(t, []string{"list t1"}, fake.Calls())
}

func TestCommentRequestsGoThroughTheFramesStoreAndAFailedDraftIsAToast(t *testing.T) {
	fake := tuitest.NewFakeComments()
	fake.Fail = errors.New("nope")
	m := New(Options{Comments: fake, NoColor: true})
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 20})
	ref := comments.Ref{Item: "t1", Name: "a.txt", Version: 1}
	_, cmd := m.Update(comments.ListMsg{Ref: ref})
	require.NotNil(t, cmd)
	m.Update(cmd())
	_, cmd = m.Update(comments.AddMsg{Ref: ref, From: 1, To: 1, Body: "x"})
	m.Update(cmd())
	assert.Contains(t, ansi.Strip(m.View().Content), "Could not write the comment")
	assert.Equal(t, []string{"list t1 a.txt 1", "add t1 a.txt 1 1-1 x"}, fake.Calls())
}

func TestAFailedReplyOrResolveIsAToastAndResolvingTwiceIsTheServersConflict(t *testing.T) {
	done := api.Comment{
		Number: 1, Artifact: "a.txt", Version: 1, LineFrom: 1, LineTo: 1, Sent: true, CurVersion: 1,
		Resolved: &api.CommentResolved{By: "ann", In: 1},
	}
	fake := tuitest.NewFakeComments(done)
	m := New(Options{Comments: fake, NoColor: true})
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 20})
	ref := comments.Ref{Item: "t1", Name: "a.txt", Version: 1}
	_, cmd := m.Update(comments.ResolveMsg{Ref: ref, Number: 1})
	assert.True(t, m.stores.Comments.InFlight(ref), "in flight until the server answers")
	m.Update(cmd())
	assert.False(t, m.stores.Comments.InFlight(ref))
	got := ansi.Strip(m.View().Content)
	assert.Contains(t, got, "Could not resolve the comment")
	assert.Contains(t, got, "comment 1 is already resolved")
}

func TestAFailedReplyIsAToast(t *testing.T) {
	fake := tuitest.NewFakeComments()
	fake.Fail = errors.New("nope")
	m := New(Options{Comments: fake, NoColor: true})
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 20})
	_, cmd := m.Update(comments.ReplyMsg{Ref: comments.Ref{Item: "t1", Name: "a.txt", Version: 1}, Number: 1, Body: "x"})
	m.Update(cmd())
	assert.Contains(t, ansi.Strip(m.View().Content), "Could not reply to the comment: nope")
}

// runCmd runs cmd and the commands of any batch it returns, and gives back the messages they made.
func runCmd(cmd tea.Cmd) []tea.Msg {
	if cmd == nil {
		return nil
	}
	if b, ok := cmd().(tea.BatchMsg); ok {
		var out []tea.Msg
		for _, c := range b {
			out = append(out, runCmd(c)...)
		}
		return out
	}
	return nil
}

func TestAFailedReviewIsAToastWithTheServersReason(t *testing.T) {
	fake := tuitest.NewFakeComments()
	fake.Fail = errors.New("no drafts to send")
	m := New(Options{Comments: fake, NoColor: true})
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 20})
	_, cmd := m.Update(comments.SendMsg{Item: "t1", Body: "x"})
	m.Update(cmd())
	got := ansi.Strip(m.View().Content)
	assert.Contains(t, got, "Could not send the review")
	assert.Contains(t, got, "no drafts to send")
}

func TestASentBackReviewRefreshesTheWorkListAndACommentOnlyOneDoesNot(t *testing.T) {
	for _, sendBack := range []bool{true, false} {
		work := tuitest.NewFakeWork(api.WorkListResponse{})
		m := New(Options{Work: work, Comments: tuitest.NewFakeComments(), NoColor: true})
		_, cmd := m.Update(comments.Sent{Item: "t1", SendBack: sendBack})
		runCmd(cmd)
		if sendBack {
			assert.Equal(t, []string{"list"}, work.Calls())
		} else {
			assert.Empty(t, work.Calls())
		}
	}
}

type initPage struct{ testPage }

type inited struct{}

func (*initPage) Init() tea.Cmd { return func() tea.Msg { return inited{} } }

func TestPushingAPageRunsItsInit(t *testing.T) {
	m := New(Options{})
	_, cmd := m.Update(common.PushMsg{Page: &initPage{}})
	require.NotNil(t, cmd)
	assert.Equal(t, inited{}, cmd())
}

type sidePage struct {
	title string
	got   []string
	size  tea.WindowSizeMsg
	full  bool // the last FullscreenMsg
}

func (p *sidePage) Title() string { return p.title }
func (p *sidePage) Init() tea.Cmd { return func() tea.Msg { return inited{} } }
func (p *sidePage) Focused() bool { return false }
func (p *sidePage) View() string  { return "PANEL " + strings.Join(p.got, "") }
func (p *sidePage) Keys() keymap.KeyMap {
	older, back := keymap.Bind("[", "older", "["), keymap.Bind("esc", "back", "esc", "b")
	return keymap.PageKeys{Short: []key.Binding{back, older}, Full: [][]key.Binding{{back, older}}}
}

func (p *sidePage) Update(msg tea.Msg) (common.Page, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		p.got = append(p.got, msg.String())
	case tea.WindowSizeMsg:
		p.size = msg
	case common.FullscreenMsg:
		p.full = msg.On
	}
	return p, nil
}

func withPanel(w int) (*Model, *testPage, *sidePage) {
	base := &testPage{}
	m := sized(New(Options{Root: root(base)}), w, 24)
	side := &sidePage{title: "reader"}
	deliver(m, func() tea.Msg { return common.ShowPanelMsg{Page: side} })
	return m, base, side
}

func TestAPanelOpensBesideThePageFromTheThreshold(t *testing.T) {
	m, _, _ := withPanel(140)
	require.NotNil(t, m.panel)
	assert.Len(t, m.pages, 1)
	body := strings.Join(lines(m), "\n")
	assert.Contains(t, body, "word word")
	assert.Contains(t, body, "PANEL")
	for _, l := range lines(m) {
		assert.LessOrEqual(t, ansi.StringWidth(l), 140)
	}
}

func TestBelowTheThresholdThePanelIsAFullPage(t *testing.T) {
	m, _, side := withPanel(139)
	assert.Nil(t, m.panel)
	assert.Len(t, m.pages, 2)
	assert.Same(t, side, m.page())
	assert.Contains(t, ansi.Strip(m.render()), "PANEL")
}

func TestTabMovesFocusAndTheFocusedSideGetsTheKeys(t *testing.T) {
	m, base, side := withPanel(160)
	send(m, "j")
	assert.Equal(t, []string{"j"}, side.got)
	assert.Empty(t, base.got)
	assert.Contains(t, lines(m)[0], "reader")
	send(m, "tab")
	assert.False(t, m.panelFocus)
	send(m, "j")
	assert.Equal(t, []string{"j"}, base.got)
	bar := lines(m)[23]
	assert.Contains(t, bar, "n next")
	assert.Contains(t, bar, "tab switch side")
	assert.NotContains(t, bar, "fullscreen", "f only works while the panel has focus")
	assert.Contains(t, lines(m)[0], "Today")
	send(m, "tab")
	bar = lines(m)[23]
	assert.Contains(t, bar, "older")
	assert.Contains(t, bar, "fullscreen")
	assert.NotContains(t, bar, "esc back", "esc closes the panel, so the page's esc is not listed")
	assert.Contains(t, bar, "b back", "the page's other key for the same action still works")
}

func TestInFullscreenTabGoesToThePanelPageAndOtherwiseSwitchesSide(t *testing.T) {
	m, _, side := withPanel(160)
	send(m, "f")
	assert.True(t, side.full, "the panel page is told it is fullscreen")
	send(m, "tab")
	assert.Equal(t, []string{"tab"}, side.got, "the panel page got tab")
	send(m, "f")
	assert.False(t, side.full, "and that it is not any more")
	send(m, "tab")
	assert.Equal(t, []string{"tab"}, side.got, "outside fullscreen tab switches side and the page does not get it")
}

func TestEscClosesThePanelAndFLeavesAndEntersFullscreen(t *testing.T) {
	m, _, side := withPanel(160)
	send(m, "f")
	assert.True(t, m.fullscreen)
	assert.Equal(t, 152, side.size.Width)
	assert.NotContains(t, strings.Join(lines(m), "\n"), "word word")
	assert.NotContains(t, lines(m)[23], "tab")
	send(m, "tab")
	assert.True(t, m.panelFocus)
	deliver(m, send(m, "esc"))
	assert.False(t, m.fullscreen)
	assert.NotNil(t, m.panel)
	deliver(m, send(m, "esc"))
	assert.Nil(t, m.panel)
	assert.Contains(t, strings.Join(lines(m), "\n"), "word word")
}

func TestResizingAcrossTheThresholdKeepsThePanelOpenInTheRightForm(t *testing.T) {
	m, _, side := withPanel(160)
	send(m, "j")
	_, _ = m.Update(tea.WindowSizeMsg{Width: 100, Height: 24})
	assert.Nil(t, m.panel)
	require.Len(t, m.pages, 2)
	assert.Same(t, side, m.page())
	_, _ = m.Update(tea.WindowSizeMsg{Width: 170, Height: 24})
	assert.NotNil(t, m.panel)
	assert.Len(t, m.pages, 1)
	assert.Equal(t, []string{"j"}, side.got)
}

func TestPushingOrPoppingAPageClosesThePanel(t *testing.T) {
	m, _, _ := withPanel(160)
	_, _ = m.Update(common.PushMsg{Page: &testPage{theme: m.theme}})
	assert.Nil(t, m.panel)
	assert.Len(t, m.pages, 2)
	m, _, _ = withPanel(160)
	_, _ = m.Update(common.PopMsg{})
	assert.Nil(t, m.panel)
}

func TestOverlaysGetTheWholeColumnWhileAPanelIsOpen(t *testing.T) {
	m, _, _ := withPanel(160)
	send(m, "?")
	require.Len(t, m.overlays, 1)
	assert.Equal(t, 152, m.bodySize().Width)
	assert.Less(t, m.pageSize().Width, 152)
}

func TestHelpListsTheFocusedSidesKeys(t *testing.T) {
	m, _, _ := withPanel(160)
	send(m, "?")
	body := strings.Join(lines(m), "\n")
	assert.Contains(t, body, "older")
	assert.Contains(t, body, "fullscreen")
	assert.NotContains(t, body, "approve")
}

func TestTheDividerIsHeavyWhileThePanelHasFocusEvenWithoutColour(t *testing.T) {
	m := New(Options{Root: root(&testPage{}), NoColor: true})
	sized(m, 160, 24)
	deliver(m, func() tea.Msg { return common.ShowPanelMsg{Page: &sidePage{}} })
	body := ansi.Strip(m.render())
	assert.Contains(t, body, "┃")
	assert.NotContains(t, body, "│")
	send(m, "tab")
	body = ansi.Strip(m.render())
	assert.Contains(t, body, "│")
	assert.NotContains(t, body, "┃")
}

func withPane(w int) (*Model, *sidePage) {
	m := withData(sized(New(Options{Root: root(&goldenPage{}), Theme: config.Theme{Base: "light"}}), w, 24))
	send(m, "tab")
	side := &sidePage{title: "reader"}
	deliver(m, func() tea.Msg { return common.ShowPanelMsg{Page: side} })
	return m, side
}

func TestThePanelSplitsTheSpaceBesideThePaneAndTabDoesNotToggleThePaneWhileItIsOpen(t *testing.T) {
	m, _ := withPane(200)
	require.NotNil(t, m.panel)
	require.True(t, m.paneShown())
	body := all(m)
	assert.Contains(t, body, "Ship the pane")
	assert.Contains(t, body, "PANEL")
	assert.NotContains(t, lines(m)[23], "goals & agents")
	for _, l := range lines(m) {
		assert.LessOrEqual(t, ansi.StringWidth(l), 200)
	}
	send(m, "tab")
	assert.True(t, m.paneShown())
	assert.False(t, m.panelFocus)
}

func TestThePanelFollowsTheSpaceLeftByThePane(t *testing.T) {
	m, side := withPane(170)
	assert.Nil(t, m.panel, "170 columns less the pane is under the threshold")
	assert.Same(t, side, m.page())
	assert.Contains(t, lines(m)[23], "goals & agents")
	send(m, "tab")
	assert.False(t, m.paneShown())
	assert.NotNil(t, m.panel, "with the pane closed there is room for the panel")
	assert.Len(t, m.pages, 1)
	assert.True(t, m.panelFocus)
}

func TestThePanelIsBesideThePageFullscreenOrAPageByWidthAndKeyWithItsOwnKeyBar(t *testing.T) {
	for _, c := range []struct {
		name   string
		w      int
		keys   []string
		page   string
		panel  string
		keyBar string
	}{
		{"split", 160, nil, "    word word word word word word word word word word word word word word word word … ┃ PANEL", "", "    b back   [ older   tab switch side   f fullscreen   esc close   ? more"},
		{"fullscreen", 160, []string{"f"}, "    PANEL", "", "    b back   [ older   f fullscreen   esc close   ? more"},
		{"narrow", 100, nil, "    PANEL", "", "    esc back   [ older   ? more   tab goals & agents"},
	} {
		t.Run(c.name, func(t *testing.T) {
			m := New(Options{Root: root(&goldenPage{}), NoColor: true})
			needs(m, 2)
			_, _ = m.Update(tea.WindowSizeMsg{Width: c.w, Height: 24})
			deliver(m, func() tea.Msg { return common.ShowPanelMsg{Page: &sidePage{title: "reader"}} })
			for _, k := range c.keys {
				send(m, k)
			}
			got := rows(m.render())
			assert.True(t, strings.HasPrefix(got[0], "    utena  reader"), got[0])
			assert.True(t, strings.HasSuffix(got[0], "◆ 2 need you"), got[0])
			assert.Equal(t, c.page, got[2])
			assert.Equal(t, c.keyBar, got[23])
		})
	}
}

func runAll(m *Model, cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	switch msg := cmd().(type) {
	case tea.BatchMsg:
		for _, c := range msg {
			runAll(m, c)
		}
	case nil:
	default:
		_, next := m.Update(msg)
		runAll(m, next)
	}
}

func openAttachment(t *testing.T, w int) *Model {
	t.Helper()
	fake := tuitest.NewFakeArtifacts(map[string][]tuitest.Version{"t2": {{Name: "plan.md", Body: "# Old heading"}, {Name: "plan.md", Body: "# Plan heading"}}})
	m := New(Options{Artifacts: fake, NoColor: true, Routes: map[string]func(string, *store.Stores, *theme.Theme) common.Page{
		"task": func(id string, s *store.Stores, t *theme.Theme) common.Page {
			return taskpage.New(id, s.Work, s.Artifacts, s.Comments, s.Diff, t)
		},
	}})
	sized(m, w, 30)
	_, _ = m.Update(work.Listed{List: api.WorkListResponse{Items: []api.WorkItem{{ID: "t2", Type: "task", Status: "open", Title: "Test it", Description: "Run them."}}}})
	_, cmd := m.Update(common.OpenMsg{Route: "task", ID: "t2"})
	runAll(m, cmd)
	_, cmd = m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	runAll(m, cmd)
	return m
}

func TestEnterOnAnAttachmentOpensTheReaderBesideTheTaskWhenWide(t *testing.T) {
	m := openAttachment(t, 160)
	require.NotNil(t, m.panel)
	body := strings.Join(lines(m), "\n")
	assert.Contains(t, body, "Run them.")
	assert.Contains(t, body, "Plan heading")
	assert.Contains(t, body, "v2 of 2")
	assert.Contains(t, lines(m)[len(lines(m))-1], "older version")
	assert.NotContains(t, lines(m)[len(lines(m))-1], "esc back")
	deliverAll(m, send(m, "["))
	body = strings.Join(lines(m), "\n")
	assert.Contains(t, body, "v1 of 2")
	assert.Contains(t, body, "Old heading")
	deliverAll(m, send(m, "]"))
	body = strings.Join(lines(m), "\n")
	assert.Contains(t, body, "v2 of 2")
	assert.Contains(t, body, "Plan heading")
}

func TestCommentKeysAndEscGoToTheReaderInThePanelWhileItSelectsLines(t *testing.T) {
	m := openAttachment(t, 160)
	require.NotNil(t, m.panel)
	deliverAll(m, send(m, "v"))
	bar := lines(m)[len(lines(m))-1]
	assert.NotContains(t, bar, "esc close", "esc ends the selection, it does not close the panel")
	deliverAll(m, send(m, "c"))
	assert.Empty(t, m.overlays, "the editor is inline, not a dialog")
	assert.Contains(t, strings.Join(lines(m), "\n"), "╭")
	assert.Contains(t, lines(m)[len(lines(m))-1], "enter save")
	deliverAll(m, send(m, "esc"))
	assert.NotContains(t, strings.Join(lines(m), "\n"), "╭")
	require.NotNil(t, m.panel)
	deliverAll(m, send(m, "esc"))
	require.NotNil(t, m.panel, "the second esc leaves the line mode")
	assert.Contains(t, lines(m)[len(lines(m))-1], "esc close")
	deliverAll(m, send(m, "esc"))
	assert.Nil(t, m.panel)
}

func TestEnterOnAnAttachmentOpensTheReaderAsAPageWhenNarrow(t *testing.T) {
	m := openAttachment(t, 100)
	assert.Nil(t, m.panel)
	assert.Len(t, m.pages, 3)
	assert.Contains(t, ansi.Strip(m.render()), "Plan heading")
}

func deliverAll(m *Model, cmd tea.Cmd) { runAll(m, cmd) }

func TestThePaneIsOnTheLeftOfThePageAndThePanelOnTheRight(t *testing.T) {
	m, _ := withPane(200)
	got := rows(m.render())
	assert.Contains(t, got[0], "reader")
	assert.True(t, strings.HasPrefix(got[2], "Goals"), got[2])
	assert.True(t, strings.HasSuffix(got[2], "┃ PANEL"), got[2])
	assert.True(t, strings.HasPrefix(got[4], "  Ship the pane"), got[4])
	assert.True(t, strings.HasPrefix(got[7], "Agents"), got[7])
	assert.True(t, strings.HasPrefix(got[9], "  ⠋ a.impl"), got[9])
	for _, r := range got[2:22] {
		assert.Contains(t, r, "│", r)
	}
	assert.Equal(t, "b back   [ older   tab switch side   f fullscreen   esc close   ? more", strings.TrimSpace(got[23]))
}

func TestTheDiffPageInThePanelClosesOnEscAndBDoesNotPopThePageBeside(t *testing.T) {
	base := &testPage{}
	m := sized(New(Options{Root: root(base)}), 160, 24)
	deliver(m, func() tea.Msg { return common.ShowPanelMsg{Page: diffpage.New("t1", &diff.Store{}, m.theme)} })
	require.NotNil(t, m.panel)
	assert.Equal(t, "Diff t1", m.title())
	send(m, "b")
	assert.NotNil(t, m.panel, "b is not a back key of the diff page")
	send(m, "esc")
	assert.Nil(t, m.panel)
	assert.Len(t, m.pages, 1)
}

func TestTheFrameReadsAGoalTheListLacksAndRoutesTheAnswerToTheWorkStore(t *testing.T) {
	fake := tuitest.NewFakeWork(api.WorkListResponse{})
	fake.Hidden = []api.WorkItem{{ID: "g9", Type: "goal", Title: "Hidden goal"}}
	m := New(Options{Root: root(&testPage{}), Work: fake, NoColor: true})
	_, cmd := m.Update(work.Listed{List: api.WorkListResponse{Items: []api.WorkItem{{ID: "g9.1", Type: "task", Status: "open", Parent: "g9"}}}})
	var run func(c tea.Cmd)
	run = func(c tea.Cmd) {
		if c == nil {
			return
		}
		switch msg := c().(type) {
		case tea.BatchMsg:
			for _, c := range msg {
				run(c)
			}
		case work.Shown:
			_, next := m.Update(msg)
			run(next)
		}
	}
	run(cmd)
	g, ok := m.stores.Work.Item("g9")
	require.True(t, ok)
	assert.Equal(t, "Hidden goal", g.Title)
}

func TestOnAPhoneTheFrameIsOneHeaderLineAndThreeKeysAndMore(t *testing.T) {
	m := New(Options{Root: func(s *store.Stores, t *theme.Theme) common.Page {
		return today.New(s.Work, s.Agents, s.Projects, "", t)
	}})
	sized(m, 46, 40)
	_, _ = m.Update(work.Identified{Principal: "owner"})
	_, _ = m.Update(work.Listed{List: api.WorkListResponse{Items: []api.WorkItem{
		{ID: "g1", Type: "goal", Status: "open", Title: "Agent identity"},
		{ID: "t1", Type: "task", Status: "in_progress", Title: "Build it", Parent: "g1", Done: true, Approver: "owner", Notes: "Done by a.b: PR 1"},
	}}})
	lines := strings.Split(ansi.Strip(m.render()), "\n")
	assert.Equal(t, " utena  Today                            ◆ 1", strings.TrimRight(lines[0], " "))
	assert.Equal(t, " n next  o open  a approve  ? more", strings.TrimRight(lines[len(lines)-1], " "))
	for _, l := range lines {
		assert.LessOrEqual(t, ansi.StringWidth(l), 46)
	}
}
