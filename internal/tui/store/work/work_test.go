package work_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/tui/store"
	"github.com/eleonorayaya/utena/internal/tui/store/work"
	"github.com/eleonorayaya/utena/internal/tui/theme"
	"github.com/eleonorayaya/utena/internal/tui/tuitest"
)

// call is what a page does: it calls a method of the store. A test sends one to the program.
type call func(work.Store) (work.Store, tea.Cmd)

func approve(id string) call {
	return func(s work.Store) (work.Store, tea.Cmd) { return s.Approve(id, "") }
}

func refresh(s work.Store) (work.Store, tea.Cmd) { return s.Refresh() }

// storeHost runs the store as a program, so teatest runs its commands against the client and feeds the answers
// back. It draws one line of what a page could read.
func storeHost(c work.Client) *tuitest.Host {
	s := work.New(work.Options{Client: c, Now: func() time.Time { return now }})
	return &tuitest.Host{
		Theme: tuitest.PlainTheme(),
		Start: func() tea.Cmd { return s.Init() },
		OnMsg: func(msg tea.Msg) tea.Cmd {
			var cmd tea.Cmd
			if f, ok := msg.(call); ok {
				s, cmd = f(s)
				return cmd
			}
			s, cmd = s.Update(msg)
			return cmd
		},
		Draw: func(*theme.Theme) string {
			st := s.State()
			var flight []string
			for _, id := range []string{"ut-1", "ut-2", "ut-3"} {
				if verb, ok := st.InFlight(id); ok {
					flight = append(flight, verb+" "+id)
				}
			}
			return fmt.Sprintf("need=%d flight=%v", work.NeedYou(st), flight)
		},
	}
}

func TestApproveIsInFlightUntilTheServerAnswersAndTheCountDropsOnlyThenOnTheNextList(t *testing.T) {
	fake := &tuitest.FakeWork{Work: tuitest.Approvals(3), Hold: make(chan struct{})}
	h := storeHost(fake)
	tm := tuitest.Start(t, h, 100, 5)
	tuitest.WaitFrame(t, h, "need=3 flight=[]")
	tm.Send(approve("ut-1"))
	tuitest.WaitFrame(t, h, "need=3 flight=[approving ut-1]")
	close(fake.Hold)
	tuitest.WaitFrame(t, h, "need=2 flight=[]")
	assert.Equal(t, []string{"whoami", "list", "approve ut-1", "list"}, fake.Calls())
	require.NoError(t, tm.Quit())
}

func TestAFailedApproveLeavesTheTaskInTheList(t *testing.T) {
	fake := &tuitest.FakeWork{Work: tuitest.Approvals(2), ApproveErr: errors.New("boom")}
	h := storeHost(fake)
	tm := tuitest.Start(t, h, 100, 5)
	tuitest.WaitFrame(t, h, "need=2")
	tm.Send(approve("ut-1"))
	require.Eventually(t, func() bool { return slices.Contains(fake.Calls(), "approve ut-1") }, 5*time.Second, 5*time.Millisecond)
	tuitest.WaitFrame(t, h, "need=2 flight=[]")
	require.NoError(t, tm.Quit())
}

func TestASecondApproveOfTheSameTaskIsRefusedWhileOneIsInFlight(t *testing.T) {
	fake := &tuitest.FakeWork{Work: tuitest.Approvals(1), Hold: make(chan struct{})}
	h := storeHost(fake)
	tm := tuitest.Start(t, h, 100, 5)
	tuitest.WaitFrame(t, h, "need=1")
	tm.Send(approve("ut-1"))
	tuitest.WaitFrame(t, h, "flight=[approving ut-1]")
	tm.Send(approve("ut-1"))
	time.Sleep(50 * time.Millisecond)
	tuitest.WaitFrame(t, h, "flight=[approving ut-1]")
	close(fake.Hold)
	tuitest.WaitFrame(t, h, "need=0")
	assert.Equal(t, 1, countOf(fake.Calls(), "approve ut-1"))
	require.NoError(t, tm.Quit())
}

func TestTheRefusalOfASecondApproveIsAnApprovedWithErrBusyThatKeepsTheFirstInFlight(t *testing.T) {
	fake := &tuitest.FakeWork{Work: tuitest.Approvals(1), Hold: make(chan struct{})}
	defer close(fake.Hold)
	s := work.New(work.Options{Client: fake})
	s, _ = s.Approve("ut-1", "")
	s, cmd := s.Approve("ut-1", "")
	require.NotNil(t, cmd)
	a, ok := cmd().(work.Approved)
	require.True(t, ok)
	assert.Equal(t, "ut-1", a.ID)
	assert.ErrorIs(t, a.Err, work.ErrBusy)
	s, cmd = s.Update(a)
	assert.Nil(t, cmd)
	_, inFlight := s.State().InFlight("ut-1")
	assert.True(t, inFlight)
}

func countOf(calls []string, s string) int {
	n := 0
	for _, c := range calls {
		if c == s {
			n++
		}
	}
	return n
}

func TestARefreshThatFailsKeepsTheOldListAndTheNextOneReplacesIt(t *testing.T) {
	fake := &tuitest.FakeWork{Work: tuitest.Approvals(2)}
	h := storeHost(fake)
	tm := tuitest.Start(t, h, 100, 5)
	tuitest.WaitFrame(t, h, "need=2")
	fake.SetListErr(errors.New("down"))
	tm.Send(call(refresh))
	require.Eventually(t, func() bool { return countOf(fake.Calls(), "list") == 2 }, 5*time.Second, 5*time.Millisecond)
	tuitest.WaitFrame(t, h, "need=2")
	fake.SetListErr(nil)
	fake.SetList(tuitest.Approvals(1))
	tm.Send(work.Polled{})
	tuitest.WaitFrame(t, h, "need=1")
	require.NoError(t, tm.Quit())
}

// lateList answers its first List after Identified only when released, with the list as it was when called.
type lateList struct {
	*tuitest.FakeWork
	release chan struct{}
}

func (l *lateList) List(ctx context.Context) (api.WorkListResponse, error) {
	list, err := l.FakeWork.List(ctx)
	if countOf(l.Calls(), "list") == 2 {
		<-l.release
	}
	return list, err
}

// The race the refresh numbers are for: a refresh sent before an approve answers after the refresh the approve
// sent, with the approved task still in it.
func TestARefreshThatAnswersAfterANewerOneIsDropped(t *testing.T) {
	fake := &lateList{FakeWork: &tuitest.FakeWork{Work: tuitest.Approvals(2)}, release: make(chan struct{})}
	h := storeHost(fake)
	tm := tuitest.Start(t, h, 100, 5)
	tuitest.WaitFrame(t, h, "need=2")
	tm.Send(call(refresh))
	require.Eventually(t, func() bool { return countOf(fake.Calls(), "list") == 2 }, 5*time.Second, 5*time.Millisecond)
	tm.Send(approve("ut-1"))
	tuitest.WaitFrame(t, h, "need=1 flight=[]")
	close(fake.release)
	time.Sleep(100 * time.Millisecond)
	tuitest.WaitFrame(t, h, "need=1 flight=[]")
	require.NoError(t, tm.Quit())
}

func TestLoadReadsOneItemOnDemand(t *testing.T) {
	fake := &tuitest.FakeWork{}
	s := work.New(work.Options{Client: fake, Now: func() time.Time { return now }})
	s, cmd := s.Load("ut-1")
	assert.Equal(t, store.Loading, s.State().Detail("ut-1").Status)
	msg, ok := cmd().(work.Shown)
	require.True(t, ok)
	s, _ = s.Update(msg)
	assert.Equal(t, store.Failed, s.State().Detail("ut-1").Status, "the fake has no such item")
	assert.Error(t, s.State().Detail("ut-1").Err)
	assert.Equal(t, []string{"show ut-1"}, fake.Calls())
}

// The reducer: state and message in, state out; no tea program.

func TestAPollWhileAnActionIsInFlightReplacesTheListButNotTheFlag(t *testing.T) {
	fake := &tuitest.FakeWork{Work: tuitest.Approvals(2), Hold: make(chan struct{})}
	defer close(fake.Hold)
	s := work.New(work.Options{Client: fake})
	s, _ = s.Update(work.Identified{Principal: "owner"})
	s, _ = s.Update(work.Listed{List: tuitest.Approvals(2)})
	s, _ = s.Approve("ut-1", "")
	_, inFlight := s.State().InFlight("ut-1")
	require.True(t, inFlight)
	s, _ = s.Update(work.Listed{List: tuitest.Approvals(5)})
	_, inFlight = s.State().InFlight("ut-1")
	assert.True(t, inFlight)
	assert.Equal(t, 5, work.NeedYou(s.State()))
}

func TestAnAnswerForATaskNotInFlightChangesNothing(t *testing.T) {
	s := work.New(work.Options{Client: &tuitest.FakeWork{}})
	s, cmd := s.Update(work.Approved{ID: "ut-1"})
	assert.Nil(t, cmd, "no refresh")
	s, _ = s.Update(work.Approved{ID: "ut-1", Err: errors.New("x")})
	_, inFlight := s.State().InFlight("ut-1")
	assert.False(t, inFlight)
}

func TestTheStateAPageHoldsIsNotChangedByLaterUpdates(t *testing.T) {
	s := work.New(work.Options{Client: &tuitest.FakeWork{Hold: make(chan struct{})}})
	s, _ = s.Update(work.Identified{Principal: "owner"})
	before := s.State()
	s, _ = s.Update(work.Listed{List: tuitest.Approvals(2)})
	s, _ = s.Approve("ut-1", "")
	assert.False(t, before.Loaded())
	_, flying := before.InFlight("ut-1")
	assert.False(t, flying)
	mid := s.State()
	s, _ = s.Update(work.Listed{List: tuitest.Approvals(0)})
	assert.Equal(t, 2, work.NeedYou(mid))
	assert.Equal(t, 0, work.NeedYou(s.State()))
}

func TestAMessageOfAnotherStoreChangesNothing(t *testing.T) {
	s, cmd := work.New(work.Options{}).Update(tea.WindowSizeMsg{})
	assert.Nil(t, cmd)
	assert.False(t, s.State().Loaded())
}

func TestWithNoClientTheStoreOnlyAppliesWhatItIsGiven(t *testing.T) {
	s := work.New(work.Options{})
	assert.Nil(t, s.Init())
	_, cmd := s.Approve("x", "")
	assert.Nil(t, cmd)
	_, cmd = s.Update(work.Identified{Principal: "owner"})
	assert.Nil(t, cmd)
}

func TestInitAsksWhoIAmOnceAndTheAnswerStartsTheRefreshesAndThePoll(t *testing.T) {
	fake := &tuitest.FakeWork{Work: tuitest.Approvals(1), Principal: "person:ann"}
	s := work.New(work.Options{Client: fake, PollEvery: time.Millisecond})
	cmd := s.Init()
	require.NotNil(t, cmd)
	me, ok := cmd().(work.Identified)
	require.True(t, ok)
	assert.Equal(t, "person:ann", me.Principal)
	assert.Equal(t, []string{"whoami"}, fake.Calls(), "the list is not read before the principal is known")
	s, cmd = s.Update(me)
	assert.Equal(t, "person:ann", s.State().Me())
	msgs := collect(cmd())
	assert.True(t, slices.ContainsFunc(msgs, func(m tea.Msg) bool { _, ok := m.(work.Listed); return ok }))
	assert.True(t, slices.ContainsFunc(msgs, func(m tea.Msg) bool { _, ok := m.(work.Polled); return ok }))
	assert.Equal(t, []string{"whoami", "list"}, fake.Calls())
	_, cmd = s.Update(work.Polled{})
	collect(cmd())
	assert.Equal(t, []string{"whoami", "list", "list"}, fake.Calls(), "a poll is one list call; the principal is not asked again")
}

func TestAFailedWhoamiStillStartsTheRefreshesAndThePollNeverAsksAgain(t *testing.T) {
	fake := &tuitest.FakeWork{Work: tuitest.Approvals(1)}
	s := work.New(work.Options{Client: fake, PollEvery: time.Millisecond})
	s, cmd := s.Update(work.Identified{Err: errors.New("down")})
	collect(cmd())
	assert.Equal(t, "", s.State().Me())
	_, cmd = s.Update(work.Polled{})
	collect(cmd())
	assert.Equal(t, []string{"list", "list"}, fake.Calls(), "the principal is not asked again")
	assert.Equal(t, 0, work.NeedYou(s.State()), "nothing awaits an unknown caller")
}

func TestTheStoreKeepsItsOwnSyncStatus(t *testing.T) {
	clock := now
	s := work.New(work.Options{Now: func() time.Time { return clock }})
	assert.False(t, s.State().Offline())
	assert.True(t, s.State().Sync().LastOK.IsZero())
	s, _ = s.Update(work.Listed{})
	assert.Equal(t, now, s.State().Sync().LastOK)
	clock = now.Add(time.Minute)
	s, _ = s.Update(work.Listed{Err: errors.New("down")})
	assert.True(t, s.State().Offline())
	assert.Equal(t, now, s.State().Sync().LastOK, "the last good time stays")
	s, _ = s.Update(work.Listed{})
	assert.False(t, s.State().Offline(), "the next refresh that works clears the error")
}

// collect runs a batch command and returns what its commands produced.
func collect(msg tea.Msg) []tea.Msg {
	batch, ok := msg.(tea.BatchMsg)
	if !ok {
		return []tea.Msg{msg}
	}
	var out []tea.Msg
	for _, c := range batch {
		if c != nil {
			out = append(out, collect(c())...)
		}
	}
	return out
}
