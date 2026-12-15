package work

import (
	"errors"

	tea "charm.land/bubbletea/v2"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/tui/store"
)

// ErrBusy is why an action on an item that already has one in flight is refused.
var ErrBusy = errors.New("another change to this item is still waiting for the server")

// Identified answers Init: who the caller is.
type Identified struct {
	Principal string
	Err       error
}

// Listed answers Refresh: the whole work list, or why it could not be read.
type Listed struct {
	List api.WorkListResponse
	Err  error
	seq  uint64
}

// Shown answers Load: one item with its tasks.
type Shown struct {
	ID   string
	Show api.WorkShowResponse
	Err  error
}

// Approved answers Approve: nil, or why the server (or ErrBusy, the store) refused.
type Approved struct {
	ID  string
	Err error
}

// Polled is the tick of the store's poll.
type Polled struct{}

// Init asks who the caller is, once; Identified starts the first refresh and the poll.
func (s Store) Init() tea.Cmd {
	if s.client == nil {
		return nil
	}
	c, ctx := s.client, s.ctx
	return func() tea.Msg {
		who, err := c.Whoami(ctx)
		return Identified{Principal: who, Err: err}
	}
}

// Refresh reads the work list again: one call.
func (s Store) Refresh() (Store, tea.Cmd) {
	if s.client == nil {
		return s, nil
	}
	s.sent++
	seq, c, ctx := s.sent, s.client, s.ctx
	return s, func() tea.Msg {
		list, err := c.List(ctx)
		return Listed{List: list, Err: err, seq: seq}
	}
}

// Load reads one item with its tasks.
func (s Store) Load(id string) (Store, tea.Cmd) {
	if s.client == nil {
		return s, nil
	}
	st := s.state.with()
	cur := st.details[id]
	cur.Status = store.Loading
	st.details[id] = cur
	s.state = st
	c, ctx := s.client, s.ctx
	return s, func() tea.Msg {
		show, err := c.Show(ctx, id)
		return Shown{ID: id, Show: show, Err: err}
	}
}

// Approve approves a task. The task is marked in flight as "approving" and otherwise stays as the server last had
// it; when the server answers, the mark goes and the list is read again. A second change to a task in flight is
// refused with ErrBusy.
func (s Store) Approve(id, text string) (Store, tea.Cmd) {
	if _, busy := s.state.pending[id]; busy {
		return s, func() tea.Msg { return Approved{ID: id, Err: ErrBusy} }
	}
	if s.client == nil {
		return s, nil
	}
	st := s.state.with()
	st.pending[id] = "approving"
	s.state = st
	c, ctx := s.client, s.ctx
	return s, func() tea.Msg { return Approved{ID: id, Err: c.Approve(ctx, id, text)} }
}
