package tui

import (
	"errors"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/tui/store/agents"
	"github.com/eleonorayaya/utena/internal/tui/store/work"
	"github.com/eleonorayaya/utena/internal/tui/tuitest"
)

var t0 = time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC)

func TestAWorkMessageReachesOnlyTheWorkStore(t *testing.T) {
	s := newStores(Options{})
	s, _, owned := s.update(work.MeKnown{Principal: "owner"})
	require.True(t, owned)
	s, _, owned = s.update(work.Snapshot{ReqID: 1, List: tuitest.Approvals(2), At: t0})
	require.True(t, owned)
	assert.Equal(t, 2, work.NeedYou(s.work.State()))
	assert.False(t, s.agents.State().Loaded())
}

func TestAnAgentsMessageReachesOnlyTheAgentsStore(t *testing.T) {
	s := newStores(Options{})
	s, _, owned := s.update(agents.Snapshot{ReqID: 1, List: []agents.Agent{{Label: "ws.a", State: "blocked"}}, At: t0})
	require.True(t, owned)
	assert.Len(t, s.agents.State().List(), 1)
	assert.False(t, s.work.State().Loaded())
}

func TestAResultAlsoReachesStatusAndNotices(t *testing.T) {
	s := newStores(Options{})
	s, _, _ = s.update(work.Snapshot{ReqID: 1, At: t0})
	assert.Equal(t, t0, s.status.State().Source("work").LastOK)
	s, _, _ = s.update(agents.RefreshFailed{ReqID: 1, Err: errors.New("down"), At: t0})
	assert.True(t, s.status.State().Offline())
	s, _, _ = s.update(work.Failed{Action: work.Approve{ID: "ut-1"}, Err: errors.New("boom")})
	n, ok := s.notices.State().Last()
	require.True(t, ok)
	assert.Equal(t, "Could not approve ut-1: boom", n.Text)
}

func TestAMessageThatIsNoStoresIsNotOwned(t *testing.T) {
	s := newStores(Options{})
	_, cmd, owned := s.update(tea.WindowSizeMsg{Width: 80, Height: 24})
	assert.False(t, owned)
	assert.Nil(t, cmd)
}

func TestTheNextKeyPressDismissesTheNotices(t *testing.T) {
	s := newStores(Options{})
	s, _, _ = s.update(work.Applied{Action: work.Approve{ID: "ut-1"}, At: t0})
	require.Len(t, s.notices.State().List(), 1)
	s, _, owned := s.update(tuitest.Key('j'))
	assert.False(t, owned, "the key still goes to the page")
	assert.Empty(t, s.notices.State().List())
}

func TestTheContextHoldsEachStoresState(t *testing.T) {
	s := newStores(Options{})
	s, _, _ = s.update(work.MeKnown{Principal: "owner"})
	s, _, _ = s.update(work.Snapshot{ReqID: 1, List: tuitest.Approvals(3)})
	c := s.context(commonContext())
	assert.Equal(t, 3, work.NeedYou(c.Work))
	assert.False(t, c.Agents.Loaded())
}
