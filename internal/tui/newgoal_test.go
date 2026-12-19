package tui

import (
	"slices"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/exp/teatest/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/tui/common"
	"github.com/eleonorayaya/utena/internal/tui/pages/today"
	"github.com/eleonorayaya/utena/internal/tui/store"
	"github.com/eleonorayaya/utena/internal/tui/store/agents"
	"github.com/eleonorayaya/utena/internal/tui/theme"
	"github.com/eleonorayaya/utena/internal/tui/tuitest"
)

func newGoalFrame(t *testing.T, fake *tuitest.FakeWork, fa *tuitest.FakeAgents) *teatest.TestModel {
	t.Helper()
	root := func(s *store.Stores, th *theme.Theme) common.Page {
		return today.New(s.Work, s.Agents, s.Projects, "h1", th)
	}
	tm := teatest.NewTestModel(t, New(Options{Root: root, Work: fake, Agents: fa, Projects: tuitest.NewFakeProjects("ut"), NoColor: true}), teatest.WithInitialTermSize(100, 40))
	teatest.WaitFor(t, tm.Output(), tuitest.Contains("Today"))
	tm.Send(tea.KeyPressMsg{Code: 'N', Text: "N"})
	teatest.WaitFor(t, tm.Output(), tuitest.Contains("Start work"))
	typeText(tm, "Ship it")
	for range 4 {
		tm.Send(tea.KeyPressMsg{Code: tea.KeyTab})
	}
	return tm
}

func TestAGoalMadeWithoutStartWorkOpensNoAgentForm(t *testing.T) {
	fake := tuitest.NewFakeWork(api.WorkListResponse{})
	tm := newGoalFrame(t, fake, tuitest.NewFakeAgents())
	tm.Send(tea.KeyPressMsg{Code: tea.KeyEnter})
	require.Eventually(t, func() bool { return slices.Contains(fake.Calls(), "new Ship it ") }, 2*time.Second, 10*time.Millisecond)
	assert.Empty(t, finishGoal(t, tm).overlays)
}

func TestAGoalMadeWithStartWorkOpensTheAgentFormOnTheNewGoalAndStartsTheLead(t *testing.T) {
	fake := tuitest.NewFakeWork(api.WorkListResponse{})
	fa := tuitest.NewFakeAgents()
	tm := newGoalFrame(t, fake, fa)
	tm.Send(tea.KeyPressMsg{Code: tea.KeyRight})
	tm.Send(tea.KeyPressMsg{Code: tea.KeyEnter})
	teatest.WaitFor(t, tm.Output(), tuitest.Contains("Workspace"))
	for range 4 {
		tm.Send(tea.KeyPressMsg{Code: tea.KeyTab})
	}
	typeText(tm, "Split it")
	tm.Send(tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl})
	require.Eventually(t, func() bool { return len(fa.Created()) == 1 }, 2*time.Second, 10*time.Millisecond)
	assert.Equal(t, agents.Request{Goal: "ut-new", Host: "h1", Workspace: "ut-new", Kind: "claude", Name: "lead", Prompt: "Split it"}, fa.Created()[0])
	finishGoal(t, tm)
}
