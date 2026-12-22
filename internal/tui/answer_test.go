package tui

import (
	"errors"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/tui/common"
	"github.com/eleonorayaya/utena/internal/tui/pages/agentpage"
	"github.com/eleonorayaya/utena/internal/tui/store"
	"github.com/eleonorayaya/utena/internal/tui/store/agents"
	"github.com/eleonorayaya/utena/internal/tui/theme"
	"github.com/eleonorayaya/utena/internal/tui/tuitest"
)

const claudeDialog = "Allow git push to github.com?\n\n ❯ 1. Yes\n   2. No\n"

var (
	working = agents.Agent{Server: "h", Workspace: "ws-a", Name: "lead", State: "working"}
	waiting = agents.Agent{Server: "h", Workspace: "ws-a", Name: "impl", State: "blocked", Question: "permission Allow git push?"}
)

func answerModel(fake *tuitest.FakeAgents) *Model {
	m := New(Options{
		Root: root(&testPage{}), Agents: fake, NoColor: true,
		Routes: map[string]func(string, *store.Stores, *theme.Theme) common.Page{
			"agent": func(id string, s *store.Stores, t *theme.Theme) common.Page {
				return agentpage.FromRoute(id, s.Agents, t)
			},
		},
	})
	sized(m, 120, 24)
	_, _ = m.Update(agents.Listed{Agents: []agents.Agent{working, waiting}})
	return m
}

func drain(m *Model, cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	// A command that waits (a toast's timer) is not a result to deliver.
	done := make(chan tea.Msg, 1)
	go func() { done <- cmd() }()
	var got tea.Msg
	select {
	case got = <-done:
	case <-time.After(300 * time.Millisecond):
		return
	}
	switch msg := got.(type) {
	case nil:
	case tea.BatchMsg:
		for _, c := range msg {
			drain(m, c)
		}
	default:
		_, next := m.Update(msg)
		drain(m, next)
	}
}

func openBlocked(t *testing.T, m *Model) {
	t.Helper()
	send(m, "g")
	send(m, "a")
	_, _ = m.Update(agents.Listed{Agents: []agents.Agent{working, waiting}})
	send(m, "j")
	drain(m, send(m, "enter"))
	require.Len(t, m.pages, 2)
}

func TestGAFocusesTheAgentsAndTheCursorMovesWithJAndK(t *testing.T) {
	m := answerModel(tuitest.NewFakeAgents())
	assert.False(t, m.pane.Focused())
	send(m, "g")
	send(m, "a")
	assert.True(t, m.pane.Focused())
	assert.Contains(t, all(m), "▍ ⠋ a.lead")
	send(m, "j")
	assert.Contains(t, all(m), "▍ ! a.impl")
	send(m, "k")
	assert.Contains(t, all(m), "▍ ⠋ a.lead")
	assert.Contains(t, lines(m)[len(lines(m))-1], "esc back")
}

func TestEnterOnAnAgentThatIsNotBlockedOpensItsPageAndReadsTheScreen(t *testing.T) {
	fake := tuitest.NewFakeAgents(working, waiting)
	fake.SetScreen("Editing pane.go")
	m := answerModel(fake)
	send(m, "g")
	send(m, "a")
	assert.Contains(t, lines(m)[len(lines(m))-1], "enter open")
	drain(m, send(m, "enter"))
	require.Len(t, m.pages, 2)
	assert.Contains(t, all(m), "ws-a.lead")
	assert.Contains(t, all(m), "Editing pane.go")
	assert.NotContains(t, all(m), "m  Message")
}

func TestEscAndTabGiveTheKeysBackToThePage(t *testing.T) {
	m := answerModel(tuitest.NewFakeAgents())
	send(m, "g")
	send(m, "a")
	send(m, "esc")
	assert.False(t, m.pane.Focused())
	send(m, "g")
	send(m, "a")
	send(m, "tab")
	assert.False(t, m.pane.Focused())
	send(m, "tab")
	assert.False(t, m.pane.Focused(), "reopening the pane does not focus it")
}

func TestPageKeysReachThePageWhileThePaneHasNoFocus(t *testing.T) {
	p := &testPage{}
	m := New(Options{Root: root(p), NoColor: true})
	sized(m, 120, 24)
	send(m, "j")
	assert.Equal(t, []string{"j"}, p.got)
}

func TestEnterOnABlockedAgentOpensItsPageAndReadsTheScreen(t *testing.T) {
	fake := tuitest.NewFakeAgents(working, waiting)
	fake.SetScreen(claudeDialog)
	m := answerModel(fake)
	openBlocked(t, m)
	assert.False(t, m.pane.Focused(), "the page takes the keys")
	assert.Equal(t, "ws-a.impl", m.title())
	assert.Contains(t, all(m), "1  Yes")
	assert.Contains(t, all(m), "2  No")
	assert.Contains(t, all(m), "permission Allow git push?")
	assert.Contains(t, lines(m)[len(lines(m))-1], "1-4 answer")
}

func TestANumberSendsTheAnswerShowsItInFlightAndReadsAgainWhenTheCallReturns(t *testing.T) {
	fake := tuitest.NewFakeAgents(working, waiting)
	fake.SetScreen(claudeDialog)
	fake.HoldSend = make(chan struct{})
	m := answerModel(fake)
	openBlocked(t, m)

	cmd := send(m, "1")
	require.NotNil(t, cmd)
	_, cmd = m.Update(cmd())
	require.NotNil(t, cmd)
	assert.Contains(t, all(m), "Sending")
	assert.NotContains(t, all(m), "1  Yes")
	assert.Contains(t, lines(m)[2], "! blocked", "no optimistic update: the agent still shows blocked")

	done := make(chan tea.Msg, 1)
	go func() { done <- cmd() }()
	require.Eventually(t, func() bool { return len(fake.Sent()) == 1 }, 5*time.Second, time.Millisecond)
	assert.Equal(t, []string{"ws-a.impl 1"}, fake.Sent())
	assert.Nil(t, send(m, "2"), "a second answer while one is in flight sends nothing")
	assert.Len(t, fake.Sent(), 1)

	fake.Set(nil, working, tuitest.WithState(waiting, "working"))
	fake.SetScreen("Opening pull request\n")
	close(fake.HoldSend)
	_, next := m.Update(<-done)
	drain(m, next)
	assert.Contains(t, all(m), "Opening pull request")
	assert.NotContains(t, all(m), "Sending")
	assert.Contains(t, lines(m)[2], "ws-a.impl")
	assert.NotContains(t, lines(m)[2], "! blocked")
}

func TestAFailedSendIsAToastAndTheAnswersComeBack(t *testing.T) {
	fake := tuitest.NewFakeAgents(working, waiting)
	fake.SetScreen(claudeDialog)
	fake.SendErr = errors.New("rex down")
	m := answerModel(fake)
	openBlocked(t, m)
	drain(m, send(m, "2"))
	assert.Contains(t, all(m), "Could not send the answer to ws-a.impl")
	assert.Contains(t, all(m), "2  No")
	assert.NotContains(t, all(m), "Sending")
}

func TestMSendsAFreeMessageWhenTheDialogHasNoNumbers(t *testing.T) {
	fake := tuitest.NewFakeAgents(working, waiting)
	fake.SetScreen("Continue? (y/n)\n")
	m := answerModel(fake)
	openBlocked(t, m)
	assert.NotContains(t, all(m), "1  ")
	send(m, "m")
	send(m, "y")
	drain(m, send(m, "enter"))
	assert.Equal(t, []string{"ws-a.impl y\n"}, fake.Sent())
}

func TestEscLeavesTheAgentPage(t *testing.T) {
	fake := tuitest.NewFakeAgents(working, waiting)
	m := answerModel(fake)
	openBlocked(t, m)
	drain(m, send(m, "esc"))
	assert.Len(t, m.pages, 1)
}

func TestAFocusedInputGetsEveryKeyEvenWhileThePaneHasTheCursor(t *testing.T) {
	m := answerModel(tuitest.NewFakeAgents())
	send(m, "g")
	send(m, "a")
	require.True(t, m.pane.Focused())
	p := &typing{}
	_, _ = m.Update(common.PushMsg{Page: p})
	for _, k := range []string{"j", "k", "esc", "g", "a"} {
		send(m, k)
	}
	assert.Equal(t, []string{"j", "k", "esc", "g", "a"}, p.got)
	assert.True(t, m.pane.Focused(), "the pane keeps the cursor for when the input closes")
}
