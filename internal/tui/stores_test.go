package tui

import (
	"errors"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/tui/store/work"
	"github.com/eleonorayaya/utena/internal/tui/tuitest"
)

var t0 = time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC)

func TestAWorkMessageReachesTheWorkStore(t *testing.T) {
	s := newStores(Options{})
	s, _, owned := s.update(work.MeKnown{Principal: "owner"})
	require.True(t, owned)
	s, _, owned = s.update(work.Snapshot{ReqID: 1, List: tuitest.Approvals(2), At: t0})
	require.True(t, owned)
	assert.Equal(t, 2, work.NeedYou(s.work.State()))
}

func TestAnOutcomeWorthTellingReachesTheToasts(t *testing.T) {
	s := newStores(Options{})
	s, _, _ = s.update(work.Snapshot{ReqID: 1, At: t0})
	assert.Empty(t, s.toasts.State().List(), "a refresh is quiet")
	s, _, _ = s.update(work.Failed{Action: work.Approve{ID: "ut-1"}, Err: errors.New("boom")})
	n, ok := s.toasts.State().Last()
	require.True(t, ok)
	assert.Equal(t, "Could not approve ut-1: boom", n.Text)
}

func TestOfflineIsReadFromTheStores(t *testing.T) {
	s := newStores(Options{})
	assert.False(t, s.offline())
	s, _, _ = s.update(work.RefreshFailed{ReqID: 1, Err: errors.New("down"), At: t0})
	assert.True(t, s.offline())
	s, _, _ = s.update(work.Snapshot{ReqID: 2, At: t0})
	assert.False(t, s.offline(), "the next refresh that works clears it")
}

func TestAMessageThatIsNoStoresIsNotOwned(t *testing.T) {
	s := newStores(Options{})
	_, cmd, owned := s.update(tea.WindowSizeMsg{Width: 80, Height: 24})
	assert.False(t, owned)
	assert.Nil(t, cmd)
}

func TestTheNextKeyPressDismissesTheToasts(t *testing.T) {
	s := newStores(Options{})
	s, _, _ = s.update(work.Applied{Action: work.Approve{ID: "ut-1"}, At: t0})
	require.Len(t, s.toasts.State().List(), 1)
	s, _, owned := s.update(tuitest.Key('j'))
	assert.False(t, owned, "the key still goes to the page")
	assert.Empty(t, s.toasts.State().List())
}

func TestTheContextHoldsEachStoresState(t *testing.T) {
	s := newStores(Options{})
	s, _, _ = s.update(work.MeKnown{Principal: "owner"})
	s, _, _ = s.update(work.Snapshot{ReqID: 1, List: tuitest.Approvals(3)})
	c := s.context(commonContext())
	assert.Equal(t, 3, work.NeedYou(c.Work))
}
