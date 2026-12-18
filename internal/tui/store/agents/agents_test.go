package agents_test

import (
	"errors"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/tui/store/agents"
	"github.com/eleonorayaya/utena/internal/tui/tuitest"
)

var (
	idle    = agents.Agent{Workspace: "ws-a", Name: "lead", Kind: "claude", State: "idle"}
	blocked = agents.Agent{Workspace: "ws-a", Name: "impl", Kind: "claude", State: "blocked", Question: "Proceed? y/n"}
)

func TestInitRefreshesOnceAndStartsThePoll(t *testing.T) {
	fake := tuitest.NewFakeAgents(idle, blocked)
	s, cmd := agents.New(fake).Init()
	assert.True(t, s.Loading())
	batch, ok := cmd().(tea.BatchMsg)
	require.True(t, ok)
	require.Len(t, batch, 2, "the list call and the tick; the tick is not waited for here")
	s, _ = s.Update(batch[0]())
	assert.False(t, s.Loading())
	assert.True(t, s.Loaded())
	assert.Equal(t, []agents.Agent{idle, blocked}, s.Items())
	assert.False(t, s.Refreshed().IsZero())

	_, cmd = s.Update(agents.Polled{})
	batch, ok = cmd().(tea.BatchMsg)
	require.True(t, ok)
	batch[0]()
	assert.Equal(t, 2, fake.Calls(), "a poll is one list call")
}

func TestAFailedRefreshKeepsTheListAndTheNextOneClearsTheError(t *testing.T) {
	fake := tuitest.NewFakeAgents(blocked)
	s, cmd := agents.New(fake).Refresh()
	s, _ = s.Update(cmd())
	at := s.Refreshed()

	fake.Set(errors.New("down"))
	s, cmd = s.Refresh()
	s, _ = s.Update(cmd())
	assert.EqualError(t, s.Err(), "down")
	assert.Equal(t, []agents.Agent{blocked}, s.Items(), "the last list stays")
	assert.Equal(t, at, s.Refreshed(), "the last good time stays")

	fake.Set(nil, idle)
	s, cmd = s.Refresh()
	s, _ = s.Update(cmd())
	assert.NoError(t, s.Err())
	assert.Equal(t, []agents.Agent{idle}, s.Items())
}

func TestAPartialListIsKeptWithTheErrorAndTheLastGoodTimeStays(t *testing.T) {
	fake := tuitest.NewFakeAgents(idle, blocked)
	s, cmd := agents.New(fake).Refresh()
	s, _ = s.Update(cmd())
	at := s.Refreshed()

	fake.Set(errors.New("ws-b: rex down"), idle)
	s, cmd = s.Refresh()
	s, _ = s.Update(cmd())
	assert.EqualError(t, s.Err(), "ws-b: rex down")
	assert.Equal(t, []agents.Agent{idle}, s.Items(), "the workspaces that answered are shown")
	assert.Equal(t, at, s.Refreshed())
}

func TestAnAnswerOlderThanTheOneAppliedIsDropped(t *testing.T) {
	fake := tuitest.NewFakeAgents(idle, blocked)
	s, first := agents.New(fake).Refresh()
	older := first()
	fake.Set(nil, idle)
	s, second := s.Refresh()
	s, _ = s.Update(second())
	assert.False(t, s.Loading())
	s, _ = s.Update(older)
	assert.Equal(t, []agents.Agent{idle}, s.Items())
}

func TestWithNoClientTheStoreCallsNothing(t *testing.T) {
	s, cmd := agents.New(nil).Init()
	assert.Nil(t, cmd)
	assert.False(t, s.Loading())
}

func TestAMessageOfAnotherKindChangesNothing(t *testing.T) {
	s, _ := agents.New(nil).Update(agents.Listed{Agents: []agents.Agent{idle}})
	s, cmd := s.Update(tea.WindowSizeMsg{Width: 80})
	assert.Nil(t, cmd)
	assert.Equal(t, []agents.Agent{idle}, s.Items())
}

func TestBlockedAreTheAgentsWaitingOnAnAnswer(t *testing.T) {
	s, _ := agents.New(nil).Update(agents.Listed{Agents: []agents.Agent{idle, blocked}})
	assert.Equal(t, []agents.Agent{blocked}, agents.Blocked(s))
}
