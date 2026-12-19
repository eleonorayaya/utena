package comments_test

import (
	"errors"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/tui/store/comments"
	"github.com/eleonorayaya/utena/internal/tui/tuitest"
)

var v1 = comments.Ref{Item: "t1", Name: "plan.md", Version: 1}

func TestListLoadsTheThreadsOfTheVersion(t *testing.T) {
	f := tuitest.NewFakeComments(api.Comment{Number: 1, Artifact: "plan.md", Version: 1, LineFrom: 1, LineTo: 1, Body: "hm"})
	s, cmd := comments.New(f).List(v1)
	s, _ = s.Update(cmd())
	e := s.Of(v1)
	require.Len(t, e.Data, 1)
	assert.Equal(t, []string{"list t1 plan.md 1"}, f.Calls())
}

func TestAWrittenEditedOrDeletedDraftMakesTheStoreReadTheVersionAgain(t *testing.T) {
	f := tuitest.NewFakeComments()
	s := comments.New(f)
	for _, do := range []func() (comments.Store, tea.Cmd){
		func() (comments.Store, tea.Cmd) { return s.Add(v1, 2, 3, "one") },
		func() (comments.Store, tea.Cmd) { return s.Edit(v1, 1, "two") },
		func() (comments.Store, tea.Cmd) { return s.Delete(v1, 1) },
	} {
		var cmd tea.Cmd
		s, cmd = do()
		s, cmd = s.Update(cmd())
		require.NotNil(t, cmd)
		s, _ = s.Update(cmd())
	}
	assert.Equal(t, []string{
		"add t1 plan.md 1 2-3 one", "list t1 plan.md 1",
		"edit t1 1 two", "list t1 plan.md 1",
		"delete t1 1", "list t1 plan.md 1",
	}, f.Calls())
	assert.Empty(t, s.Of(v1).Data)
}

func TestARepliedOrResolvedThreadMakesTheStoreReadTheVersionAgain(t *testing.T) {
	f := tuitest.NewFakeComments(api.Comment{Number: 1, Artifact: "plan.md", Version: 1, LineFrom: 1, LineTo: 1, Sent: true, CurVersion: 1})
	s := comments.New(f)
	for _, do := range []func() (comments.Store, tea.Cmd){
		func() (comments.Store, tea.Cmd) { return s.Reply(v1, 1, "done") },
		func() (comments.Store, tea.Cmd) { return s.Resolve(v1, 1) },
	} {
		var cmd tea.Cmd
		s, cmd = do()
		assert.True(t, s.InFlight(v1))
		s, cmd = s.Update(cmd())
		assert.False(t, s.InFlight(v1))
		require.NotNil(t, cmd)
		s, _ = s.Update(cmd())
	}
	assert.Equal(t, []string{"reply t1 1 done", "list t1 plan.md 1", "resolve t1 1", "list t1 plan.md 1"}, f.Calls())
	require.Len(t, s.Of(v1).Data, 1)
	assert.Equal(t, "done", s.Of(v1).Data[0].Replies[0].Body)
	assert.NotNil(t, s.Of(v1).Data[0].Resolved)
}

func TestAFailedReplyOrResolveEndsItsWaitAndReadsNothing(t *testing.T) {
	f := tuitest.NewFakeComments()
	f.Fail = errors.New("nope")
	s, cmd := comments.New(f).Resolve(v1, 1)
	s, cmd = s.Update(cmd())
	assert.Nil(t, cmd)
	assert.False(t, s.InFlight(v1))
}

func TestAFailedReadIsInTheFetchStateAndRetryReadsOnlyTheVersionsThatFailed(t *testing.T) {
	f := tuitest.NewFakeComments()
	f.FailList = errors.New("down")
	s, cmd := comments.New(f).List(v1)
	s, _ = s.Update(cmd())
	assert.EqualError(t, s.Of(v1).Err, "down")
	assert.EqualError(t, s.Fetch().Err(), "down")

	f.FailList = nil
	s, cmd = s.Retry()
	require.NotNil(t, cmd)
	s, _ = s.Update(cmd())
	assert.NoError(t, s.Of(v1).Err)
	assert.NoError(t, s.Fetch().Err())
	assert.False(t, s.Fetch().At().IsZero())
	assert.Equal(t, []string{"list t1 plan.md 1", "list t1 plan.md 1"}, f.Calls())
}

func TestADraftIsInFlightUntilTheServerAnswers(t *testing.T) {
	for name, do := range map[string]func(comments.Store) (comments.Store, tea.Cmd){
		"add":    func(s comments.Store) (comments.Store, tea.Cmd) { return s.Add(v1, 1, 1, "x") },
		"edit":   func(s comments.Store) (comments.Store, tea.Cmd) { return s.Edit(v1, 1, "x") },
		"delete": func(s comments.Store) (comments.Store, tea.Cmd) { return s.Delete(v1, 1) },
	} {
		t.Run(name, func(t *testing.T) {
			s, cmd := do(comments.New(tuitest.NewFakeComments(api.Comment{Number: 1, Artifact: "plan.md", Version: 1})))
			assert.True(t, s.InFlight(v1))
			assert.False(t, s.InFlight(comments.Ref{Item: "t1", Name: "plan.md", Version: 2}))
			s, _ = s.Update(cmd())
			assert.False(t, s.InFlight(v1))
		})
	}
}

func TestAFailedDraftEndsItsWaitToo(t *testing.T) {
	f := tuitest.NewFakeComments()
	f.Fail = errors.New("no")
	s, cmd := comments.New(f).Add(v1, 1, 1, "x")
	assert.True(t, s.InFlight(v1))
	s, _ = s.Update(cmd())
	assert.False(t, s.InFlight(v1))
	assert.NoError(t, s.Fetch().Err(), "a failed draft is a toast, not a failed read")
}

func TestAFailedDraftIsNotFollowedByARead(t *testing.T) {
	f := tuitest.NewFakeComments()
	f.Fail = errors.New("no")
	s, cmd := comments.New(f).Add(v1, 1, 1, "x")
	_, again := s.Update(cmd())
	assert.Nil(t, again)
	assert.Equal(t, []string{"add t1 plan.md 1 1-1 x"}, f.Calls())
}

func TestSendSendsTheReviewOnceAndReadsTheItemsVersionsAgain(t *testing.T) {
	f := tuitest.NewFakeComments(api.Comment{Number: 1, Artifact: "plan.md", Version: 1, LineFrom: 1, LineTo: 1, Body: "hm"})
	s, cmd := comments.New(f).List(v1)
	s, _ = s.Update(cmd())
	s, cmd = s.Send("t1", "fix it", true)
	require.NotNil(t, cmd)
	assert.True(t, s.Sending("t1"))
	_, again := s.Send("t1", "fix it", true)
	assert.Nil(t, again, "a review already on its way is not sent twice")

	s, cmd = s.Update(cmd())
	assert.False(t, s.Sending("t1"))
	require.NotNil(t, cmd)
	s, _ = s.Update(cmd())
	assert.True(t, s.Of(v1).Data[0].Sent)
	assert.Equal(t, []string{"list t1 plan.md 1", "send t1 true fix it", "list t1 plan.md 1"}, f.Calls())
}

func TestAFailedSendIsNotReadAgain(t *testing.T) {
	f := tuitest.NewFakeComments()
	f.Fail = errors.New("no")
	s, cmd := comments.New(f).Send("t1", "", false)
	s, cmd = s.Update(cmd())
	assert.Nil(t, cmd)
	assert.False(t, s.Sending("t1"))
}
