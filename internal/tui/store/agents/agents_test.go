package agents_test

import (
	"context"
	"errors"
	"testing"
	"time"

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

func TestStartRefreshesOnceAndStartsThePoll(t *testing.T) {
	fake := tuitest.NewFakeAgents(idle, blocked)
	s, cmd := agents.New(fake).Start()
	batch, ok := cmd().(tea.BatchMsg)
	require.True(t, ok)
	require.Len(t, batch, 2, "the list call and the tick; the tick is not waited for here")
	s, _ = s.Update(batch[0]())
	assert.Equal(t, []agents.Agent{idle, blocked}, s.Items())
	assert.NoError(t, s.Fetch().Err())
	assert.False(t, s.Fetch().At().IsZero())

	_, cmd = s.Update(agents.Polled{Gen: 1})
	batch, ok = cmd().(tea.BatchMsg)
	require.True(t, ok)
	batch[0]()
	assert.Equal(t, 2, fake.Calls(), "a poll is one list call")
}

func TestAFailedRefreshKeepsTheListAndTheLastGoodTimeAndTheNextOneClearsTheError(t *testing.T) {
	fake := tuitest.NewFakeAgents(blocked)
	s, cmd := agents.New(fake).Refresh()
	s, _ = s.Update(cmd())
	at := s.Fetch().At()

	fake.Set(errors.New("down"))
	s, cmd = s.Refresh()
	s, _ = s.Update(cmd())
	assert.EqualError(t, s.Fetch().Err(), "down")
	assert.Equal(t, []agents.Agent{blocked}, s.Items(), "the last list stays")
	assert.Equal(t, at, s.Fetch().At(), "the last good time stays")

	fake.Set(nil, idle)
	s, cmd = s.Refresh()
	s, _ = s.Update(cmd())
	assert.NoError(t, s.Fetch().Err())
	assert.Equal(t, []agents.Agent{idle}, s.Items())
}

func TestAPartialListIsKeptWithTheErrorAndTheLastGoodTimeStays(t *testing.T) {
	fake := tuitest.NewFakeAgents(idle, blocked)
	s, cmd := agents.New(fake).Refresh()
	s, _ = s.Update(cmd())
	at := s.Fetch().At()

	fake.Set(errors.New("ws-b: rex down"), idle)
	s, cmd = s.Refresh()
	s, _ = s.Update(cmd())
	assert.EqualError(t, s.Fetch().Err(), "ws-b: rex down")
	assert.Equal(t, []agents.Agent{idle}, s.Items(), "the workspaces that answered are shown")
	assert.Equal(t, at, s.Fetch().At())
}

func TestWithNoClientTheStoreCallsNothing(t *testing.T) {
	_, cmd := agents.New(nil).Start()
	assert.Nil(t, cmd)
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

func TestASecondCreateIsRefusedWhileOneIsInFlightAndTheAnswerFreesItAndReadsAgain(t *testing.T) {
	fake := tuitest.NewFakeAgents()
	req := agents.Request{Goal: "g1", Host: "h", Workspace: "g1", Kind: "claude", Name: "lead", Prompt: "go"}
	s, cmd := agents.New(fake).Create(req)
	require.NotNil(t, cmd)
	_, again := s.Create(req)
	assert.Nil(t, again, "no second call while one is in flight")

	created, ok := cmd().(agents.Created)
	require.True(t, ok)
	assert.Equal(t, agents.Created{Req: req}, created)
	assert.Equal(t, []agents.Request{req}, fake.Created())
	s, refresh := s.Update(created)
	assert.NotNil(t, refresh, "the list is read again")
	_, next := s.Create(req)
	assert.NotNil(t, next)
}

func TestAFailedCreateAnswersWithTheError(t *testing.T) {
	fake := tuitest.NewFakeAgents()
	fake.CreateErr = errors.New("refused")
	_, cmd := agents.New(fake).Create(agents.Request{Name: "lead"})
	created, ok := cmd().(agents.Created)
	require.True(t, ok)
	assert.EqualError(t, created.Err, "refused")
}

func TestAPollAfterStopOrOfAnEarlierRunDoesNothing(t *testing.T) {
	s, _ := agents.New(tuitest.NewFakeAgents(idle)).Start()
	s, cmd := s.Update(agents.Polled{Gen: 0})
	assert.Nil(t, cmd, "a tick of an earlier run is dropped")
	s = s.Stop()
	_, cmd = s.Update(agents.Polled{Gen: 1})
	assert.Nil(t, cmd, "a stopped store does not poll")
}

func TestARefreshDuringAReadAsksForNothing(t *testing.T) {
	s, cmd := agents.New(tuitest.NewFakeAgents(idle)).Refresh()
	require.NotNil(t, cmd)
	s, cmd = s.Refresh()
	assert.Nil(t, cmd, "the first read has not answered")
	s, _ = s.Update(agents.Listed{Agents: []agents.Agent{idle}})
	_, cmd = s.Refresh()
	assert.NotNil(t, cmd)
}

func TestAReadHasADeadline(t *testing.T) {
	var deadline bool
	_, cmd := agents.New(listFunc(func(ctx context.Context) ([]agents.Agent, error) {
		_, deadline = ctx.Deadline()
		return nil, nil
	})).Refresh()
	require.NotNil(t, cmd)
	cmd()
	assert.True(t, deadline)
}

type listFunc func(context.Context) ([]agents.Agent, error)

func (f listFunc) List(ctx context.Context) ([]agents.Agent, error) { return f(ctx) }

func (f listFunc) Create(context.Context, agents.Request) error { return nil }

func (f listFunc) Screen(context.Context, agents.Agent) (string, error) { return "", nil }

func (f listFunc) Send(context.Context, agents.Agent, string) error { return nil }

func TestReadKeepsTheScreenOfTheAgentAndItsError(t *testing.T) {
	fake := tuitest.NewFakeAgents(blocked)
	fake.SetScreen("Proceed? y/n")
	s, cmd := agents.New(fake).Read(blocked)
	assert.False(t, s.ScreenOf(blocked).Read)
	s, _ = s.Update(cmd())
	assert.Equal(t, agents.Screen{Text: "Proceed? y/n", Read: true}, s.ScreenOf(blocked))
	assert.False(t, s.ScreenOf(idle).Read)

	fake.ScreenErr = errors.New("rex down")
	s, cmd = s.Read(blocked)
	s, _ = s.Update(cmd())
	assert.EqualError(t, s.ScreenOf(blocked).Err, "rex down")
}

func TestASendIsInFlightUntilTheClientAnswersAndChangesNoState(t *testing.T) {
	fake := tuitest.NewFakeAgents(blocked)
	fake.HoldSend = make(chan struct{})
	s, _ := agents.New(fake).Refresh()
	s, _ = s.Update(agents.Listed{Agents: []agents.Agent{blocked}})
	s, cmd := s.Send(blocked, "1")
	require.NotNil(t, cmd)
	assert.True(t, s.Sending(blocked))
	assert.False(t, s.Sending(idle))
	assert.Equal(t, []agents.Agent{blocked}, s.Items(), "no optimistic update")

	_, again := s.Send(blocked, "2")
	assert.Nil(t, again, "one send at a time for an agent")

	done := make(chan tea.Msg, 1)
	go func() { done <- cmd() }()
	require.Eventually(t, func() bool { return len(fake.Sent()) == 1 }, 5*time.Second, time.Millisecond)
	close(fake.HoldSend)
	msg := <-done
	assert.Equal(t, agents.Answered{Agent: blocked, Text: "1"}, msg)
	assert.Equal(t, []string{"ws-a.impl 1"}, fake.Sent())
	assert.True(t, s.Sending(blocked), "until the answer is applied")

	s, cmd = s.Update(msg)
	assert.False(t, s.Sending(blocked))
	batch, ok := cmd().(tea.BatchMsg)
	require.True(t, ok)
	assert.Len(t, batch, 2, "the agents and the screen are read again")
}

func TestAFailedSendIsReportedAndReadsNothingAgain(t *testing.T) {
	fake := tuitest.NewFakeAgents(blocked)
	fake.SendErr = errors.New("typed but not submitted")
	s, cmd := agents.New(fake).Send(blocked, "m")
	msg := cmd()
	answered, ok := msg.(agents.Answered)
	require.True(t, ok)
	assert.EqualError(t, answered.Err, "typed but not submitted")
	assert.Equal(t, "Could not send the answer to ws-a.impl", answered.Message())
	s, cmd = s.Update(msg)
	assert.Nil(t, cmd)
	assert.False(t, s.Sending(blocked))
}

func TestFindReturnsTheAgentOfTheLastList(t *testing.T) {
	s, _ := agents.New(nil).Update(agents.Listed{Agents: []agents.Agent{idle, blocked}})
	got, ok := s.Find("ws-a", "impl")
	assert.True(t, ok)
	assert.Equal(t, blocked, got)
	_, ok = s.Find("ws-a", "none")
	assert.False(t, ok)
}
