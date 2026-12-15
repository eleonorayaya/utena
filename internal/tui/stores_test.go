package tui

import (
	"errors"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/tui/store/toasts"
	"github.com/eleonorayaya/utena/internal/tui/store/work"
	"github.com/eleonorayaya/utena/internal/tui/tuitest"
)

func TestAWorkMessageReachesTheWorkStore(t *testing.T) {
	s := newStores(Options{})
	s, _ = s.update(work.Identified{Principal: "owner"})
	s, _ = s.update(work.Listed{List: tuitest.Approvals(2)})
	assert.Equal(t, 2, work.NeedYou(s.work.State()))
	assert.Empty(t, s.toasts.State().List(), "a refresh is quiet")
}

func TestAToastReachesTheToastsStore(t *testing.T) {
	s := newStores(Options{})
	s, _ = s.update(toasts.Toast{Text: "Could not approve ut-1", Err: errors.New("boom")})
	n, ok := s.toasts.State().Last()
	require.True(t, ok)
	assert.Equal(t, "Could not approve ut-1: boom", n.Text)
	assert.False(t, s.work.State().Loaded())
}

func TestOfflineIsReadFromTheStores(t *testing.T) {
	s := newStores(Options{})
	assert.False(t, s.offline())
	s, _ = s.update(work.Listed{Err: errors.New("down")})
	assert.True(t, s.offline())
	s, _ = s.update(work.Listed{})
	assert.False(t, s.offline(), "the next refresh that works clears it")
}

func TestAMessageOfNoStoreChangesNoStore(t *testing.T) {
	s := newStores(Options{})
	s, cmd := s.update(tea.WindowSizeMsg{Width: 80, Height: 24})
	assert.Nil(t, cmd)
	assert.False(t, s.work.State().Loaded())
	assert.Empty(t, s.toasts.State().List())
}

func TestTheNextKeyPressDismissesTheToasts(t *testing.T) {
	s := newStores(Options{})
	s, _ = s.update(toasts.Toast{Text: "Approved ut-1"})
	require.Len(t, s.toasts.State().List(), 1)
	s, _ = s.update(tuitest.Key('j'))
	assert.Empty(t, s.toasts.State().List())
}

func TestTheContextHoldsTheStores(t *testing.T) {
	s := newStores(Options{})
	s, _ = s.update(work.Identified{Principal: "owner"})
	s, _ = s.update(work.Listed{List: tuitest.Approvals(3)})
	c := s.context(commonContext())
	assert.Equal(t, 3, work.NeedYou(c.Work.State()))
}
