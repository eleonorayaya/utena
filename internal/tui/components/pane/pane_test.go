package pane_test

import (
	"errors"
	"strings"
	"testing"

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
	assert.Equal(t, []string{"Goals", "", "▍ Build the pane", "  Waiting goal", "  All tasks closed                ◆", "", "", "Agents", "", "  ⠋ a.impl", "  ! a.rev", ""}, got)
}

func TestThePaneUsesTheRolesOfItsParts(t *testing.T) {
	th := tuitest.RoleTheme()
	h, ok := tuitest.Run(t, host(th, goals, list, pane.Goals), pane.Width, 14).(*tuitest.Host)
	require.True(t, ok)
	f := h.Frame()
	tuitest.RequireFg(t, th, f, theme.RoleTextMuted, "Goals")
	tuitest.RequireFg(t, th, f, theme.RoleTextMuted, "Agents")
	tuitest.RequireFg(t, th, f, theme.RoleBrand, "▍")
	tuitest.RequireBold(t, th, f, theme.RoleTextStrong, "Build the pane")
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
	for _, want := range []string{"▍ Build the pane", "  Waiting goal", "All tasks closed", "  Paused goal", "· a.lead", "⠋ a.impl", "! a.rev"} {
		assert.Contains(t, out, want)
	}
	assert.Regexp(t, "All tasks closed +◆", out)
	assert.NotContains(t, out, "ws-a")
	assert.NotContains(t, out, "Old goal")
	assert.NotContains(t, out, "A task")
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

func TestFocusedPaneMovesOverTheAgentsAndOpensOnlyABlockedOne(t *testing.T) {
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
	assert.Nil(t, cmd, "an agent that is not blocked does not open")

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

func TestManyGoalsDoNotCutOffTheAgents(t *testing.T) {
	var many []api.WorkItem
	for _, id := range []string{"a", "b", "c", "d", "e", "f", "g", "h"} {
		many = append(many, api.WorkItem{ID: id, Type: "goal", Status: "open", Title: "Goal " + id})
	}
	view := func(height int, list []agents.Agent) string {
		m, _ := pane.Model{}.Update(tea.WindowSizeMsg{Width: pane.Width, Height: height})
		w, _ := work.New(nil).Update(work.Listed{List: api.WorkListResponse{Items: many}})
		a, _ := agents.New(nil).Update(agents.Listed{Agents: list})
		return ansi.Strip(m.View(tuitest.PlainTheme(), w, a))
	}

	out := view(10, nil)
	assert.Contains(t, out, "Agents")
	assert.Contains(t, out, "none")
	assert.Contains(t, out, "+6 more", "the goals that are cut are counted")
	assert.Len(t, strings.Split(out, "\n"), 10)

	out = view(10, list)
	assert.Contains(t, out, "a.lead")
	assert.Contains(t, out, "+2 more")
	assert.Len(t, strings.Split(out, "\n"), 10)
}
