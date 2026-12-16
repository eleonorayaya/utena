package work_test

import (
	"errors"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/tui/store/work"
	"github.com/eleonorayaya/utena/internal/tui/tuitest"
)

func TestInitAsksWhoIAmOnceAndTheAnswerStartsTheRefreshesAndThePoll(t *testing.T) {
	fake := tuitest.NewFakeWork(tuitest.Approvals(2))
	fake.Principal = "person:ann"
	s := work.New(fake)
	me, ok := s.Init()().(work.Identified)
	require.True(t, ok)
	assert.Equal(t, "person:ann", me.Principal)
	assert.Equal(t, []string{"whoami"}, fake.Calls(), "the list is not read before the caller is known")

	s, cmd := s.Update(me)
	assert.True(t, s.Loading())
	// the batch is the list call and the tick; the tick is not waited for here
	batch, ok := cmd().(tea.BatchMsg)
	require.True(t, ok)
	require.Len(t, batch, 2)
	s, _ = s.Update(batch[0]())
	assert.False(t, s.Loading())
	assert.True(t, s.Loaded())

	_, cmd = s.Update(work.Polled{})
	batch, ok = cmd().(tea.BatchMsg)
	require.True(t, ok)
	batch[0]()
	assert.Equal(t, []string{"whoami", "list", "list"}, fake.Calls(), "a poll is one list call; who I am is not asked again")
}

func TestAFailedWhoamiStillStartsTheRefreshes(t *testing.T) {
	fake := tuitest.NewFakeWork(tuitest.Approvals(1))
	s, cmd := work.New(fake).Update(work.Identified{Err: errors.New("down")})
	batch, ok := cmd().(tea.BatchMsg)
	require.True(t, ok)
	s, _ = s.Update(batch[0]())
	assert.Equal(t, []string{"list"}, fake.Calls())
	assert.Equal(t, 0, work.NeedYou(s), "nothing awaits an unknown caller")
}

func TestAFailedRefreshKeepsTheListAndTheNextOneClearsTheError(t *testing.T) {
	fake := tuitest.NewFakeWork(tuitest.Approvals(0))
	fake.Set(tuitest.Approvals(0), errors.New("down"))
	s, _ := work.New(fake).Update(work.Identified{Principal: "owner"})
	s, cmd := s.Refresh()
	s, _ = s.Update(cmd())
	assert.Error(t, s.Err())
	assert.False(t, s.Loaded())

	fake.Set(tuitest.Approvals(2), nil)
	s, cmd = s.Refresh()
	s, _ = s.Update(cmd())
	assert.NoError(t, s.Err())
	assert.Equal(t, 2, work.NeedYou(s))
	ok := s.Refreshed()
	require.False(t, ok.IsZero())

	fake.Set(tuitest.Approvals(0), errors.New("down again"))
	s, cmd = s.Refresh()
	s, _ = s.Update(cmd())
	assert.Error(t, s.Err())
	assert.Equal(t, 2, work.NeedYou(s), "the last list stays")
	assert.Equal(t, ok, s.Refreshed(), "the last good time stays")
}

// A refresh sent before another can answer after it, with an older list: it is dropped.
func TestAnAnswerOlderThanTheOneAppliedIsDropped(t *testing.T) {
	fake := tuitest.NewFakeWork(tuitest.Approvals(3))
	s, _ := work.New(fake).Update(work.Identified{Principal: "owner"})
	s, first := s.Refresh()
	older := first()
	fake.Set(tuitest.Approvals(1), nil)
	s, second := s.Refresh()
	s, _ = s.Update(second())
	assert.False(t, s.Loading())
	s, _ = s.Update(older)
	assert.Equal(t, 1, work.NeedYou(s))
}

func TestWithNoClientTheStoreCallsNothing(t *testing.T) {
	s := work.New(nil)
	assert.Nil(t, s.Init())
	s, cmd := s.Refresh()
	assert.Nil(t, cmd)
	_, cmd = s.Update(work.Identified{Principal: "owner"})
	assert.Nil(t, cmd)
	assert.False(t, s.Loading())
}

func TestAMessageOfAnotherKindChangesNothing(t *testing.T) {
	s, cmd := listed("owner", tuitest.Approvals(1)).Update(tea.WindowSizeMsg{Width: 80})
	assert.Nil(t, cmd)
	assert.Equal(t, 1, work.NeedYou(s))
}

func TestApproveIsInFlightUntilTheServerAnswersAndThenTheListIsReadAgain(t *testing.T) {
	fake := tuitest.NewFakeWork(tuitest.Approvals(2))
	s, _ := work.New(fake).Update(work.Identified{Principal: "owner"})
	s, _ = s.Update(work.Listed{List: tuitest.Approvals(2)})

	s, cmd := s.Approve("ut-1", "looks good")
	assert.True(t, s.InFlight("ut-1"))
	assert.Equal(t, 2, work.NeedYou(s), "no optimistic update")

	s, cmd = s.Update(cmd())
	assert.False(t, s.InFlight("ut-1"))
	s, _ = s.Update(cmd())
	assert.NoError(t, s.Err())
	assert.Equal(t, 1, work.NeedYou(s))
	assert.Equal(t, []string{"approve ut-1", "list"}, fake.Calls())
}

func TestSendBackIsInFlightUntilTheServerAnswersAndThenTheListIsReadAgain(t *testing.T) {
	fake := tuitest.NewFakeWork(tuitest.Approvals(2))
	s, _ := work.New(fake).Update(work.Identified{Principal: "owner"})
	s, _ = s.Update(work.Listed{List: tuitest.Approvals(2)})

	s, cmd := s.SendBack("ut-1", "tests fail")
	assert.True(t, s.InFlight("ut-1"))
	s, cmd = s.Update(cmd())
	assert.False(t, s.InFlight("ut-1"))
	s, _ = s.Update(cmd())
	assert.Equal(t, 1, work.NeedYou(s))
	assert.Equal(t, []string{"send-back ut-1 tests fail", "list"}, fake.Calls())
}

func TestAFailedApproveReachesTheCallerAndLeavesTheRefreshErrorAlone(t *testing.T) {
	fake := tuitest.NewFakeWork(tuitest.Approvals(1))
	fake.ApproveErr = errors.New("refused")
	s, _ := work.New(fake).Update(work.Identified{Principal: "owner"})
	s, _ = s.Update(work.Listed{List: tuitest.Approvals(1)})

	s, cmd := s.Approve("ut-1", "")
	msg, ok := cmd().(work.Approved)
	require.True(t, ok)
	assert.EqualError(t, msg.Err, "refused")
	s, cmd = s.Update(msg)
	assert.Nil(t, cmd, "the list is not read again")
	assert.False(t, s.InFlight("ut-1"))
	assert.NoError(t, s.Err(), "the refresh error is not touched")
	assert.Equal(t, 1, work.NeedYou(s))
	assert.Equal(t, []string{"approve ut-1"}, fake.Calls())
}

func TestASecondApproveIsRefusedWhileOneIsInFlight(t *testing.T) {
	fake := tuitest.NewFakeWork(tuitest.Approvals(1))
	s, first := work.New(fake).Approve("ut-1", "")
	s, second := s.Approve("ut-1", "")
	assert.Nil(t, second, "no second call")
	s, _ = s.Update(first())
	_, again := s.Approve("ut-1", "")
	assert.NotNil(t, again, "allowed once the first has answered")
	assert.Equal(t, []string{"approve ut-1"}, fake.Calls())
}
