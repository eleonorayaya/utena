package pane_test

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/tui/common"
	"github.com/eleonorayaya/utena/internal/tui/components/pane"
	"github.com/eleonorayaya/utena/internal/tui/store/agents"
	"github.com/eleonorayaya/utena/internal/tui/store/work"
	"github.com/eleonorayaya/utena/internal/tui/theme"
	"github.com/eleonorayaya/utena/internal/tui/tuitest"
)

func host(th *theme.Theme, goals []api.WorkItem, list []agents.Agent, start pane.Section) *tuitest.Host {
	m := pane.Model{}.Jump(start)
	w, _ := work.New(nil).Update(work.Listed{List: api.WorkListResponse{Items: goals}})
	a, _ := agents.New(nil).Update(agents.Listed{Agents: list})
	return &tuitest.Host{
		Theme: th,
		OnMsg: func(msg tea.Msg) tea.Cmd {
			var cmd tea.Cmd
			m, cmd = m.Update(msg)
			return cmd
		},
		Draw: func(t *theme.Theme) string { return m.View(t, w, a) },
	}
}

var (
	goals = []api.WorkItem{
		{ID: "g1", Type: "goal", Status: "in_progress", Title: "Build the pane"},
		{ID: "g2", Type: "goal", Status: "open", Title: "Waiting goal"},
		{ID: "g3", Type: "goal", Status: "open", Title: "All tasks closed", TasksClosed: true},
		{ID: "g5", Type: "goal", Status: "paused", Title: "Paused goal"},
		{ID: "g4", Type: "goal", Status: "closed", Title: "Old goal"},
		{ID: "t1", Type: "task", Status: "open", Title: "A task"},
	}
	list = []agents.Agent{
		{Workspace: "ws-a", Name: "lead", State: "idle"},
		{Workspace: "ws-a", Name: "impl", State: "working"},
		{Workspace: "ws-a", Name: "rev", State: "blocked"},
	}
)

func TestThePaneIsGoalsThenAgentsInOrderWithTheMarkAtTheRight(t *testing.T) {
	h, ok := tuitest.Run(t, host(tuitest.PlainTheme(), goals[:3], list[1:], pane.Goals), pane.Width, 12).(*tuitest.Host)
	require.True(t, ok)
	var got []string
	for _, row := range strings.Split(ansi.Strip(h.Frame()), "\n") {
		got = append(got, strings.TrimRight(strings.TrimSuffix(row, "│ "), " "))
	}
	assert.Equal(t, []string{"Goals", "", "  Build the pane", "  Waiting goal", "  All tasks closed                ◆", "", "", "Agents", "", "  ⠋ a.impl", "  ! a.rev", ""}, got)
}

func TestThePaneUsesTheRolesOfItsParts(t *testing.T) {
	th := tuitest.RoleTheme()
	h, ok := tuitest.Run(t, host(th, goals, list, pane.Goals), pane.Width, 14).(*tuitest.Host)
	require.True(t, ok)
	f := h.Frame()
	tuitest.RequireFg(t, th, f, theme.RoleTextMuted, "Goals")
	tuitest.RequireFg(t, th, f, theme.RoleTextMuted, "Agents")
	tuitest.RequireFg(t, th, f, theme.RoleTextSecondary, "Build the pane")
	tuitest.RequireFg(t, th, f, theme.RoleTextSecondary, "Waiting goal")
	tuitest.RequireFg(t, th, f, theme.RoleTextFaint, "Paused goal")
	tuitest.RequireFg(t, th, f, theme.RoleNeeds, "◆")
	tuitest.RequireFg(t, th, f, theme.RoleWorking, "⠋")
	tuitest.RequireFg(t, th, f, theme.RoleBlocked, "!")
	tuitest.RequireFg(t, th, f, theme.RoleTextFaint, "│")
}

func TestItListsOpenGoalsAndAgentsWithTheirStates(t *testing.T) {
	h, ok := tuitest.Run(t, host(tuitest.PlainTheme(), goals, list, pane.Goals), pane.Width, 14).(*tuitest.Host)
	require.True(t, ok)
	out := ansi.Strip(h.Frame())
	for _, want := range []string{"  Build the pane", "  Waiting goal", "All tasks closed", "  Paused goal", "· a.lead", "⠋ a.impl", "! a.rev"} {
		assert.Contains(t, out, want)
	}
	assert.Regexp(t, "All tasks closed +◆", out)
	assert.NotContains(t, out, "ws-a")
	assert.NotContains(t, out, "Old goal")
	assert.NotContains(t, out, "A task")
}

func TestAnAgentRowSaysWhatItWorksOnAndForHowLong(t *testing.T) {
	at := time.Now().Add(-12 * time.Minute)
	item := func(typ, status, title string, done bool) api.WorkItem {
		return api.WorkItem{ID: "x", Type: typ, Status: status, Title: title, Assignee: "ws-a.impl", Done: done, UpdatedAt: &at}
	}
	for name, tc := range map[string]struct {
		items []api.WorkItem
		want  string
	}{
		"task in progress":     {[]api.WorkItem{item("goal", "in_progress", "Goal", false), item("task", "in_progress", "Fix it", false)}, `  ⠋ impl on Fix it +12m`},
		"long title":           {[]api.WorkItem{item("task", "in_progress", "Pane rows say what the agent works on", false)}, `  ⠋ impl on Pane rows say what.*… 12m`},
		"task of another":      {[]api.WorkItem{{ID: "x", Type: "task", Status: "in_progress", Title: "Fix it", Assignee: "ws-b.impl"}}, `  ⠋ a\.impl`},
		"done, closed or open": {[]api.WorkItem{item("task", "in_progress", "Fix it", true), item("task", "closed", "Fix it", false), item("task", "open", "Fix it", false)}, `  ⠋ a\.impl`},
	} {
		t.Run(name, func(t *testing.T) {
			h, ok := tuitest.Run(t, host(tuitest.PlainTheme(), tc.items, list[1:2], pane.Agents), pane.Width, 3).(*tuitest.Host)
			require.True(t, ok)
			rows := strings.Split(ansi.Strip(h.Frame()), "\n")
			assert.Regexp(t, "^"+tc.want+" *│ $", rows[2])
			assert.Equal(t, pane.Width, ansi.StringWidth(rows[2]))
		})
	}
}

func TestJumpingToAgentsStartsTheListThere(t *testing.T) {
	h, ok := tuitest.Run(t, host(tuitest.PlainTheme(), goals, list, pane.Agents), pane.Width, 14).(*tuitest.Host)
	require.True(t, ok)
	out := ansi.Strip(h.Frame())
	assert.Regexp(t, "^Agents", out)
	assert.NotContains(t, out, "Goals")
}

func TestEmptySections(t *testing.T) {
	h, ok := tuitest.Run(t, host(tuitest.PlainTheme(), nil, nil, pane.Goals), pane.Width, 6).(*tuitest.Host)
	require.True(t, ok)
	out := ansi.Strip(h.Frame())
	assert.Contains(t, out, "none open")
	assert.Contains(t, out, "none")
}

func TestTheDividerEndsEveryLine(t *testing.T) {
	h, ok := tuitest.Run(t, host(tuitest.PlainTheme(), goals, list, pane.Goals), pane.Width, 14).(*tuitest.Host)
	require.True(t, ok)
	rows := strings.Split(ansi.Strip(h.Frame()), "\n")
	require.Len(t, rows, 14)
	for _, r := range rows {
		assert.Equal(t, pane.Width, ansi.StringWidth(r))
		assert.Equal(t, "│ ", r[len(r)-len("│ "):])
	}
}

func TestTheSpinnerTurnsWhileStartedAndStopsAfterStop(t *testing.T) {
	m, cmd := pane.Model{}.Start()
	require.NotNil(t, cmd)
	m, cmd = m.Update(pane.Ticked{Gen: 1})
	assert.NotNil(t, cmd)
	_, cmd = m.Update(pane.Ticked{Gen: 0})
	assert.Nil(t, cmd, "a tick of an earlier run is dropped")
	_, cmd = m.Stop().Update(pane.Ticked{Gen: 1})
	assert.Nil(t, cmd)
}

func TestFocusedPaneMovesOverTheAgentsAndOpensTheOneUnderTheCursor(t *testing.T) {
	idle := agents.Agent{Workspace: "ws-a", Name: "lead", State: "idle"}
	stuck := agents.Agent{Workspace: "ws-a", Name: "impl", State: "blocked"}
	a, _ := agents.New(nil).Update(agents.Listed{Agents: []agents.Agent{idle, stuck}})
	keys := pane.DefaultKeys()
	press := func(m pane.Model, s string) (pane.Model, tea.Cmd, bool) {
		k := tea.KeyPressMsg{Code: rune(s[0]), Text: s}
		if s == "enter" {
			k = tea.KeyPressMsg{Code: tea.KeyEnter}
		}
		return m.Press(k, keys, a)
	}

	m := pane.Model{}
	_, _, handled := press(m, "j")
	assert.False(t, handled, "an unfocused pane takes no keys")

	m = m.Focus()
	got, ok := m.Selected(a)
	require.True(t, ok)
	assert.Equal(t, idle, got)
	m, cmd, handled := press(m, "enter")
	assert.True(t, handled)
	require.NotNil(t, cmd, "an agent that is not blocked opens too")
	assert.Equal(t, common.OpenMsg{Route: "agent", ID: "ws-a.lead"}, cmd())
	assert.Len(t, m.KeyMap(keys, a).ShortHelp(), 4, "open is listed")
	assert.Len(t, m.KeyMap(keys, agents.New(nil)).ShortHelp(), 3, "open is not listed with no agents")

	m, _, _ = press(m, "j")
	m, _, _ = press(m, "j")
	got, _ = m.Selected(a)
	assert.Equal(t, stuck, got, "the cursor stops at the last agent")
	_, cmd, _ = press(m, "enter")
	require.NotNil(t, cmd)
	assert.Equal(t, common.OpenMsg{Route: "agent", ID: "ws-a.impl"}, cmd())

	m, _, _ = press(m, "k")
	got, _ = m.Selected(a)
	assert.Equal(t, idle, got)
	_, _, handled = press(m, "x")
	assert.False(t, handled)
}

func TestBeforeTheFirstReadTheAgentsAreLoadingNotNone(t *testing.T) {
	m, _ := pane.Model{}.Update(tea.WindowSizeMsg{Width: pane.Width, Height: 10})
	w, _ := work.New(nil).Update(work.Listed{})
	view := func(a agents.Store) string { return ansi.Strip(m.View(tuitest.PlainTheme(), w, a)) }

	fresh := agents.New(nil)
	assert.Contains(t, view(fresh), "loading")
	assert.NotRegexp(t, "(?m)^  none +│", view(fresh), "no read has answered yet")

	answered, _ := fresh.Update(agents.Listed{})
	assert.NotContains(t, view(answered), "loading")
	assert.Regexp(t, "(?m)^  none +│", view(answered))

	failed, _ := fresh.Update(agents.Listed{Err: errors.New("down")})
	assert.Contains(t, view(failed), "could not read agents")
	assert.NotContains(t, view(failed), "loading")
}

func shortView(t *testing.T, h, g, n, focus int) string {
	t.Helper()
	var gs []api.WorkItem
	var as []agents.Agent
	for i := range g {
		gs = append(gs, api.WorkItem{ID: fmt.Sprint("g", i), Type: "goal", Status: "open", Title: fmt.Sprint("item", i)})
	}
	for i := range n {
		as = append(as, agents.Agent{Workspace: "ws-a", Name: fmt.Sprint("n", i), State: "idle"})
	}
	m, _ := pane.Model{}.Update(tea.WindowSizeMsg{Width: pane.Width, Height: h})
	if focus >= 0 {
		m = m.Focus()
	}
	w, _ := work.New(nil).Update(work.Listed{List: api.WorkListResponse{Items: gs}})
	a, _ := agents.New(nil).Update(agents.Listed{Agents: as})
	for range focus {
		m, _, _ = m.Press(tea.KeyPressMsg{Code: 'j', Text: "j"}, pane.DefaultKeys(), a)
	}
	var rows []string
	for _, r := range strings.Split(ansi.Strip(m.View(tuitest.PlainTheme(), w, a)), "\n") {
		rows = append(rows, strings.TrimRight(strings.TrimSuffix(r, "│ "), " "))
	}
	return strings.Join(rows, "\n")
}

func TestRowsAreNeverHiddenWithoutACount(t *testing.T) {
	more := regexp.MustCompile(`^  \+(\d+) more$`)
	total := regexp.MustCompile(`^(?:Goals|Agents) \((\d+)\)$`)
	for _, h := range []int{2, 3, 4, 5, 6, 7, 8, 9, 10, 12, 40} {
		for _, g := range []int{0, 1, 3, 8} {
			for _, n := range []int{0, 1, 3, 8} {
				name := fmt.Sprintf("height %d, %d goals, %d agents", h, g, n)
				rows := strings.Split(shortView(t, h, g, n, -1), "\n")
				require.Len(t, rows, h, name)
				shown, counted := map[string]int{}, map[string]int{}
				section := ""
				for _, r := range rows {
					switch {
					case strings.HasPrefix(r, "Goals"):
						section = "Goals"
					case strings.HasPrefix(r, "Agents"):
						section = "Agents"
					case strings.Contains(r, "item"), strings.Contains(r, ".n"):
						shown[section]++
					}
					if mm := total.FindStringSubmatch(r); mm != nil {
						counted[section], _ = strconv.Atoi(mm[1])
					} else if mm := more.FindStringSubmatch(r); mm != nil {
						counted[section], _ = strconv.Atoi(mm[1])
					}
				}
				for sec, want := range map[string]int{"Goals": g, "Agents": n} {
					assert.Equal(t, want, shown[sec]+counted[sec], name+": "+sec+" shown plus counted")
				}
			}
		}
	}
}

func TestShortPanesSplitTheHeightByLength(t *testing.T) {
	cases := []struct {
		h, g, n int
		want    []string
	}{
		{10, 8, 8, []string{"Goals", "", "  item0", "  item1", "  +6 more", "Agents", "", "  · a.n0", "  · a.n1", "  +6 more"}},
		{10, 1, 8, []string{"Goals", "", "  item0", "Agents", "", "  · a.n0", "  · a.n1", "  · a.n2", "  · a.n3", "  +4 more"}},
		{10, 8, 1, []string{"Goals", "", "  item0", "  item1", "  item2", "  item3", "  +4 more", "Agents", "", "  · a.n0"}},
		{6, 8, 8, []string{"Goals (8)", "Agents", "", "  · a.n0", "  · a.n1", "  +6 more"}},
		{6, 0, 0, []string{"Goals", "", "  none open", "Agents", "", "  none"}},
		{12, 1, 1, []string{"Goals", "", "  item0", "", "", "Agents", "", "  · a.n0", "", "", "", ""}},
	}
	for _, c := range cases {
		assert.Equal(t, strings.Join(c.want, "\n"), shortView(t, c.h, c.g, c.n, -1), fmt.Sprint(c.h, c.g, c.n))
	}
}

func TestACutAgentListKeepsTheCursorRowVisible(t *testing.T) {
	out := shortView(t, 7, 0, 8, 5)
	assert.Contains(t, out, "▍ · a.n5")
	assert.Contains(t, out, "+7 more")
}
