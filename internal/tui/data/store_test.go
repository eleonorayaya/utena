package data_test

import (
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/exp/teatest/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/tui/data"
	"github.com/eleonorayaya/utena/internal/tui/theme"
	"github.com/eleonorayaya/utena/internal/tui/tuitest"
)

// storeHost runs a store as a program, so teatest runs its commands against the fake client and feeds the
// answers back. It draws one line of what a page could read.
func storeHost(fake *tuitest.FakeClient) *tuitest.Host {
	s := data.NewStore(data.Options{Client: fake, Now: func() time.Time { return now }})
	return &tuitest.Host{
		Theme: tuitest.Themes()["light"],
		Start: func() tea.Cmd {
			var cmd tea.Cmd
			s, cmd = s.Init()
			return cmd
		},
		OnMsg: func(msg tea.Msg) tea.Cmd {
			var cmd tea.Cmd
			s, cmd, _ = s.Update(msg)
			return cmd
		},
		Draw: func(*theme.Theme) string {
			st := s.State()
			var flight []string
			for _, id := range []string{"ut-1", "ut-2", "ut-3"} {
				if p, ok := st.InFlight(id); ok {
					flight = append(flight, data.Verb(p.Action)+" "+id)
				}
			}
			var notes []string
			for _, n := range st.Notices() {
				notes = append(notes, n.Text)
			}
			return fmt.Sprintf("need=%d flight=%v notices=%v offline=%v", data.NeedYou(st), flight, notes, st.Offline())
		},
	}
}

func TestApproveIsInFlightUntilTheServerAnswersAndTheCountDropsOnlyThenOnTheNextSnapshot(t *testing.T) {
	fake := &tuitest.FakeClient{Work: tuitest.Approvals(3), Hold: make(chan struct{})}
	h := storeHost(fake)
	tm := teatest.NewTestModel(t, h, teatest.WithInitialTermSize(100, 5))
	tuitest.WaitFrame(t, h, "need=3 flight=[] notices=[]")
	tm.Send(data.Approve{ID: "ut-1"})
	tuitest.WaitFrame(t, h, "need=3 flight=[approving ut-1]")
	close(fake.Hold)
	tuitest.WaitFrame(t, h, "need=2 flight=[] notices=[Approved ut-1]")
	assert.Equal(t, []string{"me", "list", "approve ut-1", "list"}, fake.Calls())
	require.NoError(t, tm.Quit())
}

func TestAFailedApproveLeavesTheTaskAndNotesWhy(t *testing.T) {
	fake := &tuitest.FakeClient{Work: tuitest.Approvals(2), ApproveErr: errors.New("boom")}
	h := storeHost(fake)
	tm := teatest.NewTestModel(t, h, teatest.WithInitialTermSize(100, 5))
	tuitest.WaitFrame(t, h, "need=2")
	tm.Send(data.Approve{ID: "ut-1"})
	tuitest.WaitFrame(t, h, "need=2 flight=[] notices=[Could not approve ut-1: boom]")
	require.NoError(t, tm.Quit())
}

func TestASecondApproveOfTheSameTaskIsRefusedWhileOneIsInFlight(t *testing.T) {
	fake := &tuitest.FakeClient{Work: tuitest.Approvals(1), Hold: make(chan struct{})}
	h := storeHost(fake)
	tm := teatest.NewTestModel(t, h, teatest.WithInitialTermSize(120, 5))
	tuitest.WaitFrame(t, h, "need=1")
	tm.Send(data.Approve{ID: "ut-1"})
	tm.Send(data.Approve{ID: "ut-1"})
	tuitest.WaitFrame(t, h, "Not approved: another change")
	close(fake.Hold)
	tuitest.WaitFrame(t, h, "need=0")
	assert.Equal(t, 1, countOf(fake.Calls(), "approve ut-1"))
	require.NoError(t, tm.Quit())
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

func TestAFailedRefreshKeepsTheOldStateAndTheNextOneClearsTheOfflineMark(t *testing.T) {
	fake := &tuitest.FakeClient{Work: tuitest.Approvals(2)}
	h := storeHost(fake)
	tm := teatest.NewTestModel(t, h, teatest.WithInitialTermSize(100, 5))
	tuitest.WaitFrame(t, h, "need=2 flight=[] notices=[] offline=false")
	fake.SetListErr(errors.New("down"))
	tm.Send(data.Refresh{})
	tuitest.WaitFrame(t, h, "need=2 flight=[] notices=[] offline=true")
	fake.SetListErr(nil)
	tm.Send(data.PollMsg{})
	tuitest.WaitFrame(t, h, "offline=false")
	require.NoError(t, tm.Quit())
}

func TestLoadReadsOneItemOnDemand(t *testing.T) {
	fake := &tuitest.FakeClient{}
	s := data.NewStore(data.Options{Client: fake, Now: func() time.Time { return now }})
	s, cmd, handled := s.Update(data.Load{ID: "ut-1"})
	require.True(t, handled)
	assert.Equal(t, data.Loading, s.State().Detail("ut-1").Status)
	msg, ok := cmd().(data.DetailLoaded)
	require.True(t, ok)
	s, _, _ = s.Update(msg)
	assert.Equal(t, data.Failed, s.State().Detail("ut-1").Status, "the fake has no such item")
	assert.Error(t, s.State().Detail("ut-1").Err)
	assert.Equal(t, []string{"show ut-1"}, fake.Calls())
}

// The reducer: state and message in, state out; no tea program.

func TestAStaleSnapshotIsDropped(t *testing.T) {
	s := data.NewStore(data.Options{})
	s, _, _ = s.Update(data.MeKnown{Principal: "owner"})
	s, _, _ = s.Update(data.Snapshot{ReqID: 5, List: tuitest.Approvals(3)})
	s, _, handled := s.Update(data.Snapshot{ReqID: 4, List: tuitest.Approvals(1)})
	assert.True(t, handled)
	assert.Equal(t, 3, data.NeedYou(s.State()))
	s, _, _ = s.Update(data.RefreshFailed{ReqID: 3, Err: errors.New("old")})
	assert.False(t, s.State().Offline(), "an older failure does not mark it offline")
}

func TestAPollWhileAnActionIsInFlightReplacesTheDataButNotTheFlag(t *testing.T) {
	fake := &tuitest.FakeClient{Work: tuitest.Approvals(2), Hold: make(chan struct{})}
	s := data.NewStore(data.Options{Client: fake})
	s, _, _ = s.Update(data.MeKnown{Principal: "owner"})
	s, _, _ = s.Update(data.Snapshot{ReqID: 1, List: tuitest.Approvals(2)})
	s, _, _ = s.Update(data.Approve{ID: "ut-1"})
	_, inFlight := s.State().InFlight("ut-1")
	require.True(t, inFlight)
	s, _, _ = s.Update(data.Snapshot{ReqID: 3, List: tuitest.Approvals(5)})
	_, inFlight = s.State().InFlight("ut-1")
	assert.True(t, inFlight)
	assert.Equal(t, 5, data.NeedYou(s.State()))
	close(fake.Hold)
}

func TestAnAnswerForADroppedRequestIsIgnored(t *testing.T) {
	s := data.NewStore(data.Options{Client: &tuitest.FakeClient{}})
	s, _, _ = s.Update(data.Applied{Action: data.Approve{ID: "ut-1"}, ReqID: 9})
	assert.Empty(t, s.State().Notices())
	s, _, _ = s.Update(data.ActionFailed{Action: data.Approve{ID: "ut-1"}, ReqID: 9, Err: errors.New("x")})
	assert.Empty(t, s.State().Notices())
}

func TestTheStatePagesHoldIsNotChangedByLaterUpdates(t *testing.T) {
	s := data.NewStore(data.Options{Client: &tuitest.FakeClient{Hold: make(chan struct{})}})
	s, _, _ = s.Update(data.MeKnown{Principal: "owner"})
	before := s.State()
	s, _, _ = s.Update(data.Snapshot{ReqID: 1, List: tuitest.Approvals(2)})
	s, _, _ = s.Update(data.Approve{ID: "ut-1"})
	assert.False(t, before.Loaded())
	_, flying := before.InFlight("ut-1")
	assert.False(t, flying)
	mid := s.State()
	s, _, _ = s.Update(data.Snapshot{ReqID: 2, List: tuitest.Approvals(0)})
	assert.Equal(t, 2, data.NeedYou(mid))
	assert.Equal(t, 0, data.NeedYou(s.State()))
}

func TestAMessageThatIsNotTheStoresIsNotHandled(t *testing.T) {
	_, _, handled := data.NewStore(data.Options{}).Update(tea.WindowSizeMsg{})
	assert.False(t, handled)
}

func TestWithNoClientTheStoreOnlyAppliesWhatItIsGiven(t *testing.T) {
	s := data.NewStore(data.Options{})
	s, cmd := s.Init()
	assert.Nil(t, cmd)
	_, cmd, _ = s.Update(data.Approve{ID: "x"})
	assert.Nil(t, cmd)
}

func TestInitAsksWhoIAmOnceAndTheAnswerStartsTheRefreshesAndThePoll(t *testing.T) {
	fake := &tuitest.FakeClient{Work: tuitest.Approvals(1), Principal: "person:ann"}
	s := data.NewStore(data.Options{Client: fake, PollEvery: time.Millisecond})
	s, cmd := s.Init()
	require.NotNil(t, cmd)
	me, ok := cmd().(data.MeKnown)
	require.True(t, ok)
	assert.Equal(t, "person:ann", me.Principal)
	assert.Equal(t, []string{"me"}, fake.Calls(), "the list is not read before the principal is known")
	s, cmd, _ = s.Update(me)
	assert.Equal(t, "person:ann", s.State().Me())
	msgs := collect(cmd())
	assert.True(t, slices.ContainsFunc(msgs, func(m tea.Msg) bool { _, ok := m.(data.Snapshot); return ok }))
	assert.True(t, slices.ContainsFunc(msgs, func(m tea.Msg) bool { _, ok := m.(data.PollMsg); return ok }))
	assert.Equal(t, []string{"me", "list"}, fake.Calls())
	_, cmd, _ = s.Update(data.PollMsg{})
	collect(cmd())
	assert.Equal(t, []string{"me", "list", "list"}, fake.Calls(), "a poll is one list call; the principal is not asked again")
}

func TestAPollAsksWhoIAmAgainOnlyWhileItIsUnknown(t *testing.T) {
	fake := &tuitest.FakeClient{Work: tuitest.Approvals(1)}
	s := data.NewStore(data.Options{Client: fake, PollEvery: time.Millisecond})
	s, cmd, _ := s.Update(data.MeKnown{Err: errors.New("down")})
	assert.True(t, s.State().Offline())
	collect(cmd())
	_, cmd, _ = s.Update(data.PollMsg{})
	collect(cmd())
	assert.Equal(t, []string{"list", "me", "list"}, fake.Calls()[:3])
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
