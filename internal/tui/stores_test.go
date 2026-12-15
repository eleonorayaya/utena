package tui

import (
	"errors"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/tui/common"
	"github.com/eleonorayaya/utena/internal/tui/store/toasts"
	"github.com/eleonorayaya/utena/internal/tui/store/work"
	"github.com/eleonorayaya/utena/internal/tui/tuitest"
)

func TestAWorkMessageReachesTheWorkStore(t *testing.T) {
	c := newContext()
	updateStores(c, work.Identified{Principal: "owner"})
	updateStores(c, work.Listed{List: tuitest.Approvals(2)})
	assert.Equal(t, 2, work.NeedYou(c.Work.State()))
	assert.Empty(t, c.Toasts.State().List(), "a refresh is quiet")
}

func TestAToastReachesTheToastsStore(t *testing.T) {
	c := newContext()
	updateStores(c, toasts.Toast{Text: "Could not approve ut-1", Err: errors.New("boom")})
	n, ok := c.Toasts.State().Last()
	require.True(t, ok)
	assert.Equal(t, "Could not approve ut-1: boom", n.Text)
	assert.False(t, c.Work.State().Loaded())
}

func TestOfflineIsReadFromTheStores(t *testing.T) {
	c := newContext()
	assert.False(t, offline(c))
	updateStores(c, work.Listed{Err: errors.New("down")})
	assert.True(t, offline(c))
	updateStores(c, work.Listed{})
	assert.False(t, offline(c), "the next refresh that works clears it")
}

func TestAMessageOfNoStoreChangesNoStore(t *testing.T) {
	c := newContext()
	assert.Nil(t, updateStores(c, tea.WindowSizeMsg{Width: 80, Height: 24}))
	assert.False(t, c.Work.State().Loaded())
	assert.Empty(t, c.Toasts.State().List())
}

func TestTheNextKeyPressDismissesTheToasts(t *testing.T) {
	c := newContext()
	updateStores(c, toasts.Toast{Text: "Approved ut-1"})
	require.Len(t, c.Toasts.State().List(), 1)
	updateStores(c, tuitest.Key('j'))
	assert.Empty(t, c.Toasts.State().List())
}

func newContext() *common.Context {
	return &common.Context{Work: work.New(work.Options{}), Toasts: toasts.New()}
}
