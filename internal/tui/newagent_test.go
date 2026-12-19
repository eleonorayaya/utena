package tui

import (
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/exp/teatest/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/tui/common"
	"github.com/eleonorayaya/utena/internal/tui/pages/goalpage"
	"github.com/eleonorayaya/utena/internal/tui/store"
	"github.com/eleonorayaya/utena/internal/tui/store/agents"
	"github.com/eleonorayaya/utena/internal/tui/theme"
	"github.com/eleonorayaya/utena/internal/tui/tuitest"
)

func agentFrame(t *testing.T, fake *tuitest.FakeAgents) *teatest.TestModel {
	t.Helper()
	work := tuitest.NewFakeWork(api.WorkListResponse{Items: []api.WorkItem{{ID: "g1", Type: "goal", Status: "open", Title: "A goal"}}})
	root := func(s *store.Stores, th *theme.Theme) common.Page {
		return goalpage.New("g1", s.Work, s.Artifacts, s.Agents, "h1", th)
	}
	tm := teatest.NewTestModel(t, New(Options{Root: root, Work: work, Agents: fake, NoColor: true}), teatest.WithInitialTermSize(100, 40))
	teatest.WaitFor(t, tm.Output(), tuitest.Contains("A goal"))
	tm.Send(tuitest.Key('w'))
	teatest.WaitFor(t, tm.Output(), tuitest.Contains("New agent"))
	return tm
}

func TestWOnTheGoalPageStartsAnAgentOnTheGoalFromTheForm(t *testing.T) {
	fake := tuitest.NewFakeAgents()
	tm := agentFrame(t, fake)
	for range 4 {
		tm.Send(tea.KeyPressMsg{Code: tea.KeyTab})
	}
	for _, r := range "Do it" {
		tm.Send(tuitest.Key(r))
	}
	tm.Send(tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl})
	require.Eventually(t, func() bool { return len(fake.Created()) == 1 }, 2*time.Second, 10*time.Millisecond)
	assert.Equal(t, agents.Request{Goal: "g1", Host: "h1", Workspace: "g1", Kind: "claude", Name: "lead", Prompt: "Do it"}, fake.Created()[0])
	assert.Eventually(t, func() bool { return fake.Calls() >= 1 }, 2*time.Second, 10*time.Millisecond, "the list is read again")
	finishGoal(t, tm)
}

func TestAFailedStartIsAToast(t *testing.T) {
	fake := tuitest.NewFakeAgents()
	fake.CreateErr = assert.AnError
	tm := agentFrame(t, fake)
	fillPrompt(tm)
	require.Eventually(t, func() bool { return len(fake.Created()) == 1 }, 2*time.Second, 10*time.Millisecond)
	assert.Eventually(t, func() bool { return fake.Calls() >= 1 }, 2*time.Second, 10*time.Millisecond)
	assert.Contains(t, ansi.Strip(finishGoal(t, tm).render()), "Could not start lead in g1")
}

func fillPrompt(tm *teatest.TestModel) {
	for range 4 {
		tm.Send(tea.KeyPressMsg{Code: tea.KeyTab})
	}
	tm.Send(tuitest.Key('x'))
	tm.Send(tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl})
}

func TestACreateStartedWhileOneIsInFlightIsRefusedWithAToastNotDropped(t *testing.T) {
	fake := tuitest.NewFakeAgents()
	fake.Hold = make(chan struct{})
	tm := agentFrame(t, fake)
	fillPrompt(tm)
	teatest.WaitFor(t, tm.Output(), tuitest.Contains("Starting an agent"))
	tm.Send(tuitest.Key('w'))
	teatest.WaitFor(t, tm.Output(), tuitest.Contains("New agent"))
	fillPrompt(tm)
	teatest.WaitFor(t, tm.Output(), tuitest.Contains("Already starting an agent"))
	close(fake.Hold)
	require.Eventually(t, func() bool { return len(fake.Created()) == 1 }, 2*time.Second, 10*time.Millisecond)
	finishGoal(t, tm)
}

func TestTheWorkListIsReadAgainWhenTheAgentRuns(t *testing.T) {
	fake := tuitest.NewFakeAgents()
	work := tuitest.NewFakeWork(api.WorkListResponse{Items: []api.WorkItem{{ID: "g1", Type: "goal", Status: "open", Title: "A goal"}}})
	root := func(s *store.Stores, th *theme.Theme) common.Page {
		return goalpage.New("g1", s.Work, s.Artifacts, s.Agents, "h1", th)
	}
	tm := teatest.NewTestModel(t, New(Options{Root: root, Work: work, Agents: fake, NoColor: true}), teatest.WithInitialTermSize(100, 40))
	teatest.WaitFor(t, tm.Output(), tuitest.Contains("A goal"))
	before := len(work.Calls())
	tm.Send(agents.Created{Req: agents.Request{Goal: "g1", Name: "lead", Workspace: "g1"}})
	require.Eventually(t, func() bool { return len(work.Calls()) > before }, 2*time.Second, 10*time.Millisecond)
	finishGoal(t, tm)
}
