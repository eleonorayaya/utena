package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/eleonorayaya/utena/internal/tui/common"
	"github.com/eleonorayaya/utena/internal/tui/store"
	"github.com/eleonorayaya/utena/internal/tui/store/notices"
	"github.com/eleonorayaya/utena/internal/tui/store/status"
	"github.com/eleonorayaya/utena/internal/tui/store/work"
)

// stores are the frame's stores, one per kind of data. update is the whole routing table: a store's messages are
// its sealed Msg type, so a new store adds one case here.
type stores struct {
	work    work.Store
	status  status.Store
	notices notices.Store
}

func newStores(o Options) stores {
	return stores{
		work:    work.New(work.Options{Client: o.Work, Now: o.Now, Ctx: o.Ctx, PollEvery: o.PollEvery}),
		status:  status.New(),
		notices: notices.New(),
	}
}

// init starts every store: the work store asks who the caller is.
func (s stores) init() (stores, tea.Cmd) {
	var cmd tea.Cmd
	s.work, cmd = s.work.Init()
	return s, cmd
}

// update gives the message to the store it belongs to. A result (a message that reports an outcome) also goes to
// the status and notices stores, and the next key press dismisses the notices. owned reports whether the message
// was a store's.
func (s stores) update(msg tea.Msg) (_ stores, _ tea.Cmd, owned bool) {
	var cmd tea.Cmd
	switch msg := msg.(type) {
	case work.Msg:
		s.work, cmd = s.work.Update(msg)
		owned = true
	case tea.KeyPressMsg:
		s.notices = s.notices.Dismiss()
	}
	if ev, ok := msg.(store.Event); ok {
		s.status = s.status.Update(ev)
		s.notices = s.notices.Update(ev)
	}
	return s, cmd, owned
}

// context is what a page reads: the theme and time are the frame's; each store's state is a value.
func (s stores) context(c common.Context) common.Context {
	c.Work = s.work.State()
	c.Status, c.Notices = s.status.State(), s.notices.State()
	return c
}
