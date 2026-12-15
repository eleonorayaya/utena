package work_test

import (
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/tui/store"
	"github.com/eleonorayaya/utena/internal/tui/store/work"
	"github.com/eleonorayaya/utena/internal/tui/theme"
	"github.com/eleonorayaya/utena/internal/tui/tuitest"
)

// storeHost runs the store as a program, so teatest runs its commands against the fake client and feeds the
// answers back. It draws one line of what a page could read.
func storeHost(fake *tuitest.FakeWork) *tuitest.Host {
	s := work.New(work.Options{Client: fake, Now: func() time.Time { return now }})
	return &tuitest.Host{
		Theme: tuitest.PlainTheme(),
		Start: func() tea.Cmd {
			var cmd tea.Cmd
			s, cmd = s.Init()
			return cmd
		},
		OnMsg: func(msg tea.Msg) tea.Cmd {
			var cmd tea.Cmd
			if _, ok := msg.(work.Msg); ok {
				s, cmd = s.Update(msg)
			}
			return cmd
		},
		Draw: func(*theme.Theme) string {
			st := s.State()
			var flight []string
			for _, id := range []string{"ut-1", "ut-2", "ut-3"} {
				if p, ok := st.InFlight(id); ok {
					flight = append(flight, work.Verb(p.Action)+" "+id)
				}
			}
			return fmt.Sprintf("need=%d flight=%v", work.NeedYou(st), flight)
		},
	}
}

func TestApproveIsInFlightUntilTheServerAnswersAndTheCountDropsOnlyThenOnTheNextSnapshot(t *testing.T) {
	fake := &tuitest.FakeWork{Work: tuitest.Approvals(3), Hold: make(chan struct{})}
	h := storeHost(fake)
	tm := tuitest.Start(t, h, 100, 5)
	tuitest.WaitFrame(t, h, "need=3 flight=[]")
	tm.Send(work.Approve{ID: "ut-1"})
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
	tm.Send(work.Approve{ID: "ut-1"})
	require.Eventually(t, func() bool { return slices.Contains(fake.Calls(), "approve ut-1") }, 5*time.Second, 5*time.Millisecond)
	tuitest.WaitFrame(t, h, "need=2 flight=[]")
	require.NoError(t, tm.Quit())
}

func TestASecondApproveOfTheSameTaskIsRefusedWhileOneIsInFlight(t *testing.T) {
	fake := &tuitest.FakeWork{Work: tuitest.Approvals(1), Hold: make(chan struct{})}
	h := storeHost(fake)
	tm := tuitest.Start(t, h, 100, 5)
	tuitest.WaitFrame(t, h, "need=1")
	tm.Send(work.Approve{ID: "ut-1"})
	tuitest.WaitFrame(t, h, "flight=[approving ut-1]")
	tm.Send(work.Approve{ID: "ut-1"})
	time.Sleep(50 * time.Millisecond)
	close(fake.Hold)
	tuitest.WaitFrame(t, h, "need=0")
	assert.Equal(t, 1, countOf(fake.Calls(), "approve ut-1"))
	require.NoError(t, tm.Quit())
}

func TestTheRefusalOfASecondApproveIsAFailedWithErrBusy(t *testing.T) {
	fake := &tuitest.FakeWork{Work: tuitest.Approvals(1), Hold: make(chan struct{})}
	defer close(fake.Hold)
	s := work.New(work.Options{Client: fake})
	s, _ = s.Update(work.Approve{ID: "ut-1"})
	_, cmd := s.Update(work.Approve{ID: "ut-1"})
	require.NotNil(t, cmd)
	f, ok := cmd().(work.Failed)
	require.True(t, ok)
	assert.ErrorIs(t, f.Err, work.ErrBusy)
	assert.Equal(t, "Could not approve ut-1", f.Outcome().Text)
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
	tm.Send(work.Refresh{})
	require.Eventually(t, func() bool { return countOf(fake.Calls(), "list") == 2 }, 5*time.Second, 5*time.Millisecond)
	tuitest.WaitFrame(t, h, "need=2")
	fake.SetListErr(nil)
	fake.SetList(tuitest.Approvals(1))
	tm.Send(work.PollMsg{})
	tuitest.WaitFrame(t, h, "need=1")
	require.NoError(t, tm.Quit())
}

func TestLoadReadsOneItemOnDemand(t *testing.T) {
	fake := &tuitest.FakeWork{}
	s := work.New(work.Options{Client: fake, Now: func() time.Time { return now }})
	s, cmd := s.Update(work.Load{ID: "ut-1"})
	assert.Equal(t, store.Loading, s.State().Detail("ut-1").Status)
	msg, ok := cmd().(work.DetailLoaded)
	require.True(t, ok)
	s, _ = s.Update(msg)
	assert.Equal(t, store.Failed, s.State().Detail("ut-1").Status, "the fake has no such item")
	assert.Error(t, s.State().Detail("ut-1").Err)
	assert.Equal(t, []string{"show ut-1"}, fake.Calls())
}

// The reducer: state and message in, state out; no tea program.

func TestAStaleSnapshotIsDropped(t *testing.T) {
	s := work.New(work.Options{})
	s, _ = s.Update(work.MeKnown{Principal: "owner"})
	s, _ = s.Update(work.Snapshot{ReqID: 5, List: tuitest.Approvals(3)})
	s, _ = s.Update(work.Snapshot{ReqID: 4, List: tuitest.Approvals(1)})
	assert.Equal(t, 3, work.NeedYou(s.State()))
}

func TestAPollWhileAnActionIsInFlightReplacesTheListButNotTheFlag(t *testing.T) {
	fake := &tuitest.FakeWork{Work: tuitest.Approvals(2), Hold: make(chan struct{})}
	defer close(fake.Hold)
	s := work.New(work.Options{Client: fake})
	s, _ = s.Update(work.MeKnown{Principal: "owner"})
	s, _ = s.Update(work.Snapshot{ReqID: 1, List: tuitest.Approvals(2)})
	s, _ = s.Update(work.Approve{ID: "ut-1"})
	_, inFlight := s.State().InFlight("ut-1")
	require.True(t, inFlight)
	s, _ = s.Update(work.Snapshot{ReqID: 3, List: tuitest.Approvals(5)})
	_, inFlight = s.State().InFlight("ut-1")
	assert.True(t, inFlight)
	assert.Equal(t, 5, work.NeedYou(s.State()))
}

func TestAnAnswerForADroppedRequestChangesNothing(t *testing.T) {
	s := work.New(work.Options{Client: &tuitest.FakeWork{}})
	s, cmd := s.Update(work.Applied{Action: work.Approve{ID: "ut-1"}, ReqID: 9})
	assert.Nil(t, cmd, "no refresh")
	s, _ = s.Update(work.Failed{Action: work.Approve{ID: "ut-1"}, ReqID: 9, Err: errors.New("x")})
	_, inFlight := s.State().InFlight("ut-1")
	assert.False(t, inFlight)
}

func TestTheStateAPageHoldsIsNotChangedByLaterUpdates(t *testing.T) {
	s := work.New(work.Options{Client: &tuitest.FakeWork{Hold: make(chan struct{})}})
	s, _ = s.Update(work.MeKnown{Principal: "owner"})
	before := s.State()
	s, _ = s.Update(work.Snapshot{ReqID: 1, List: tuitest.Approvals(2)})
	s, _ = s.Update(work.Approve{ID: "ut-1"})
	assert.False(t, before.Loaded())
	_, flying := before.InFlight("ut-1")
	assert.False(t, flying)
	mid := s.State()
	s, _ = s.Update(work.Snapshot{ReqID: 2, List: tuitest.Approvals(0)})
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
	s, cmd := s.Init()
	assert.Nil(t, cmd)
	_, cmd = s.Update(work.Approve{ID: "x"})
	assert.Nil(t, cmd)
}

func TestInitAsksWhoIAmOnceAndTheAnswerStartsTheRefreshesAndThePoll(t *testing.T) {
	fake := &tuitest.FakeWork{Work: tuitest.Approvals(1), Principal: "person:ann"}
	s := work.New(work.Options{Client: fake, PollEvery: time.Millisecond})
	s, cmd := s.Init()
	require.NotNil(t, cmd)
	me, ok := cmd().(work.MeKnown)
	require.True(t, ok)
	assert.Equal(t, "person:ann", me.Principal)
	assert.Equal(t, []string{"whoami"}, fake.Calls(), "the list is not read before the principal is known")
	s, cmd = s.Update(me)
	assert.Equal(t, "person:ann", s.State().Me())
	msgs := collect(cmd())
	assert.True(t, slices.ContainsFunc(msgs, func(m tea.Msg) bool { _, ok := m.(work.Snapshot); return ok }))
	assert.True(t, slices.ContainsFunc(msgs, func(m tea.Msg) bool { _, ok := m.(work.PollMsg); return ok }))
	assert.Equal(t, []string{"whoami", "list"}, fake.Calls())
	_, cmd = s.Update(work.PollMsg{})
	collect(cmd())
	assert.Equal(t, []string{"whoami", "list", "list"}, fake.Calls(), "a poll is one list call; the principal is not asked again")
}

func TestAFailedWhoamiStillStartsTheRefreshesAndThePollNeverAsksAgain(t *testing.T) {
	fake := &tuitest.FakeWork{Work: tuitest.Approvals(1)}
	s := work.New(work.Options{Client: fake, PollEvery: time.Millisecond})
	s, cmd := s.Update(work.MeKnown{Err: errors.New("down")})
	collect(cmd())
	assert.Equal(t, "", s.State().Me())
	_, cmd = s.Update(work.PollMsg{})
	collect(cmd())
	assert.Equal(t, []string{"list", "list"}, fake.Calls(), "the principal is not asked again")
	assert.Equal(t, 0, work.NeedYou(s.State()), "nothing awaits an unknown caller")
}

func TestAnAppliedAndAFailedReportTheirOutcome(t *testing.T) {
	boom := errors.New("down")
	assert.Equal(t, "Approved ut-1", work.Applied{Action: work.Approve{ID: "ut-1"}, At: now}.Outcome().Text)
	f := work.Failed{Action: work.Approve{ID: "ut-1"}, Err: boom, At: now}.Outcome()
	assert.Equal(t, "Could not approve ut-1", f.Text)
	assert.Equal(t, work.Approve{ID: "ut-1"}, f.Retry)
	assert.Equal(t, boom, f.Err)
}

func TestTheStoreKeepsItsOwnSyncStatus(t *testing.T) {
	s := work.New(work.Options{})
	assert.False(t, s.State().Offline())
	assert.True(t, s.State().Sync().LastOK.IsZero())
	s, _ = s.Update(work.Snapshot{ReqID: 1, At: now})
	assert.Equal(t, now, s.State().Sync().LastOK)
	s, _ = s.Update(work.RefreshFailed{ReqID: 2, Err: errors.New("down"), At: now.Add(time.Minute)})
	assert.True(t, s.State().Offline())
	assert.Equal(t, now, s.State().Sync().LastOK, "the last good time stays")
	s, _ = s.Update(work.Snapshot{ReqID: 3, At: now.Add(2 * time.Minute)})
	assert.False(t, s.State().Offline(), "the next refresh that works clears the error")
}

func TestAnOlderFailureDoesNotMarkItOffline(t *testing.T) {
	s := work.New(work.Options{})
	s, _ = s.Update(work.Snapshot{ReqID: 5, At: now})
	s, _ = s.Update(work.RefreshFailed{ReqID: 3, Err: errors.New("old")})
	assert.False(t, s.State().Offline())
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
