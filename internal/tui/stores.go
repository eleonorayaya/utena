package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/eleonorayaya/utena/internal/tui/common"
	"github.com/eleonorayaya/utena/internal/tui/store/toasts"
	"github.com/eleonorayaya/utena/internal/tui/store/work"
)

// stores are the frame's stores, one per kind of data.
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

// update gives the message to every store; each applies what is its own and leaves the rest.
func (s stores) update(msg tea.Msg) (stores, tea.Cmd) {
	var cmd tea.Cmd
	s.work, cmd = s.work.Update(msg)
	s.toasts = s.toasts.Update(msg)
	return s, cmd
}

// context is what a page reads: the theme and time are the frame's; a page calls the work store's methods
// through c.Work and reads the toasts.
func (s *stores) context(c common.Context) common.Context {
	c.Work = &s.work
	c.Toasts = s.toasts.State()
	return c
}

// offline reports whether any store's last refresh failed. Each store keeps its own sync status; this is the one
// place that asks them all.
func (s stores) offline() bool { return s.work.State().Offline() }
