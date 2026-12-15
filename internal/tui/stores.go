package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/eleonorayaya/utena/internal/tui/common"
	"github.com/eleonorayaya/utena/internal/tui/store"
	"github.com/eleonorayaya/utena/internal/tui/store/toasts"
	"github.com/eleonorayaya/utena/internal/tui/store/work"
)

// stores are the frame's stores, one per kind of data. update is the whole routing table: a store's messages are
// its sealed Msg type, so a new store adds one case here.
type stores struct {
	work   work.Store
	toasts toasts.Store
}

func newStores(o Options) stores {
	return stores{
		work:   work.New(work.Options{Client: o.Work, Now: o.Now, Ctx: o.Ctx, PollEvery: o.PollEvery}),
		toasts: toasts.New(),
	}
}

// init starts every store: the work store asks who the caller is.
func (s stores) init() (stores, tea.Cmd) {
	var cmd tea.Cmd
	s.work, cmd = s.work.Init()
	return s, cmd
}

// update gives the message to the store it belongs to. An outcome worth telling (an Applied, a Failed) also goes
// to the toasts store, and the next key press dismisses the toasts. owned reports whether the message
// was a store's.
func (s stores) update(msg tea.Msg) (_ stores, _ tea.Cmd, owned bool) {
	var cmd tea.Cmd
	switch msg := msg.(type) {
	case work.Msg:
		s.work, cmd = s.work.Update(msg)
		owned = true
	case tea.KeyPressMsg:
		s.toasts = s.toasts.Dismiss()
	}
	if ev, ok := msg.(store.Event); ok {
		s.toasts = s.toasts.Update(ev)
	}
	return s, cmd, owned
}

// context is what a page reads: the theme and time are the frame's; each store's state is a value.
func (s stores) context(c common.Context) common.Context {
	c.Work = s.work.State()
	c.Toasts = s.toasts.State()
	return c
}

// offline reports whether any store's last refresh failed. Each store keeps its own sync status; this is the one
// place that asks them all.
func (s stores) offline() bool { return s.work.State().Offline() }
