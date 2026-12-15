package work

import (
	"context"
	"errors"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/eleonorayaya/utena/internal/tui/store"
)

// ErrBusy is why an action on an item that already has one in flight is refused.
var ErrBusy = errors.New("another change to this item is still waiting for the server")

const (
	defaultPoll = 15 * time.Second
	maxBackoff  = 8
)

// Options connect the store to the server and the clock. A nil Client makes a store that only applies the
// messages it is given.
type Options struct {
	Client Client
	Now    func() time.Time
	Ctx    context.Context
	// PollEvery is the time between refreshes; 15 seconds when zero.
	PollEvery time.Duration
}

// Store holds the State and applies this store's messages to it. It is a value owned by the frame; Bubble Tea
// runs Update on one goroutine, so it needs no lock. Server calls are commands: a command never changes the
// Store, it returns a message.
type Store struct {
	state   State
	opts    Options
	req     uint64
	backoff int
}

// New is an empty store.
func New(opts Options) Store {
	if opts.Now == nil {
		opts.Now = time.Now
	}
	if opts.Ctx == nil {
		opts.Ctx = context.Background()
	}
	if opts.PollEvery <= 0 {
		opts.PollEvery = defaultPoll
	}
	return Store{opts: opts, backoff: 1}
}

// State is what pages read.
func (s Store) State() State { return s.state }

// Init asks who the caller is; the answer starts the first refresh and the poll, so the one call comes first.
func (s Store) Init() (Store, tea.Cmd) { return s, s.askMe() }

func (s Store) askMe() tea.Cmd {
	if s.opts.Client == nil {
		return nil
	}
	c, ctx, now := s.opts.Client, s.opts.Ctx, s.opts.Now
	return func() tea.Msg {
		who, err := c.Me(ctx)
		return MeKnown{Principal: who, Err: err, At: now()}
	}
}

func (s Store) tick() tea.Cmd {
	if s.opts.Client == nil {
		return nil
	}
	return tea.Tick(s.opts.PollEvery*time.Duration(s.backoff), func(time.Time) tea.Msg { return PollMsg{} })
}

func (s Store) refresh() (Store, tea.Cmd) {
	if s.opts.Client == nil {
		return s, nil
	}
	s.req++
	id, c, ctx, now := s.req, s.opts.Client, s.opts.Ctx, s.opts.Now
	return s, func() tea.Msg {
		list, err := c.List(ctx)
		if err != nil {
			return RefreshFailed{ReqID: id, Err: err, At: now()}
		}
		return Snapshot{ReqID: id, List: list, At: now()}
	}
}

// Update applies one of this store's messages.
func (s Store) Update(msg tea.Msg) (Store, tea.Cmd) {
	switch msg := msg.(type) {
	case Refresh:
		return s.refresh()
	case MeKnown:
		return s.meKnown(msg)
	case PollMsg:
		s, refresh := s.refresh()
		if s.state.me == "" {
			return s, tea.Batch(s.askMe(), refresh, s.tick())
		}
		return s, tea.Batch(refresh, s.tick())
	case Snapshot:
		return s.snapshot(msg), nil
	case RefreshFailed:
		return s.refreshFailed(msg), nil
	case Load:
		return s.load(msg)
	case DetailLoaded:
		return s.detailLoaded(msg), nil
	case Approve:
		return s.approve(msg)
	case Applied:
		return s.applied(msg)
	case Failed:
		return s.failed(msg), nil
	}
	return s, nil
}

// meKnown records who the caller is. The first answer, even a failed one, starts the refreshes and the poll; a
// later answer (a poll asks again while the principal is unknown) only records it.
func (s Store) meKnown(m MeKnown) (Store, tea.Cmd) {
	if m.Err == nil {
		st := s.state.with()
		st.me = m.Principal
		s.state = st
	}
	if s.req > 0 {
		return s, nil
	}
	s, refresh := s.refresh()
	return s, tea.Batch(refresh, s.tick())
}

func (s Store) snapshot(m Snapshot) Store {
	if m.ReqID < s.state.applied {
		return s
	}
	st := s.state.with()
	st.applied, st.list = m.ReqID, m.List
	s.state, s.backoff = st, 1
	return s
}

func (s Store) refreshFailed(m RefreshFailed) Store {
	if m.ReqID >= s.state.applied {
		s.backoff = min(s.backoff*2, maxBackoff)
	}
	return s
}

func (s Store) load(m Load) (Store, tea.Cmd) {
	if s.opts.Client == nil {
		return s, nil
	}
	st := s.state.with()
	if st.details == nil {
		st.details = map[string]store.Remote[Detail]{}
	}
	cur := st.details[m.ID]
	cur.Status = store.Loading
	st.details[m.ID] = cur
	s.state = st
	c, ctx, now := s.opts.Client, s.opts.Ctx, s.opts.Now
	return s, func() tea.Msg {
		show, err := c.Show(ctx, m.ID)
		return DetailLoaded{ID: m.ID, Show: show, Err: err, At: now()}
	}
}

func (s Store) detailLoaded(m DetailLoaded) Store {
	st := s.state.with()
	if st.details == nil {
		st.details = map[string]store.Remote[Detail]{}
	}
	if m.Err != nil {
		cur := st.details[m.ID]
		cur.Status, cur.Err, cur.At = store.Failed, m.Err, m.At
		st.details[m.ID] = cur
	} else {
		st.details[m.ID] = store.Remote[Detail]{Status: store.Ready, Value: m.Show, At: m.At}
	}
	s.state = st
	return s
}

// approve marks the task in flight and calls the server. Nothing else changes: the task stays where the server
// last put it. A second action on the same task is refused with a Failed.
func (s Store) approve(a Approve) (Store, tea.Cmd) {
	if _, busy := s.state.pending[a.ID]; busy {
		return s, store.Emit(Failed{Action: a, Err: ErrBusy, At: s.opts.Now()})
	}
	if s.opts.Client == nil {
		return s, nil
	}
	s.req++
	id, c, ctx, now := s.req, s.opts.Client, s.opts.Ctx, s.opts.Now
	st := s.state.with()
	if st.pending == nil {
		st.pending = map[string]Pending{}
	}
	st.pending[a.ID] = Pending{Action: a, ReqID: id, At: now()}
	s.state = st
	return s, func() tea.Msg {
		if err := c.Approve(ctx, a.ID, a.Text); err != nil {
			return Failed{Action: a, ReqID: id, Err: err, At: now()}
		}
		return Applied{Action: a, ReqID: id, At: now()}
	}
}

// applied drops the in-flight mark and reads the list again: the row leaves, and the count drops, when the
// refreshed snapshot arrives, not before.
func (s Store) applied(m Applied) (Store, tea.Cmd) {
	id := Target(m.Action)
	if p, ok := s.state.pending[id]; !ok || p.ReqID != m.ReqID {
		return s, nil
	}
	st := s.state.with()
	delete(st.pending, id)
	s.state = st
	return s.refresh()
}

func (s Store) failed(m Failed) Store {
	id := Target(m.Action)
	if p, ok := s.state.pending[id]; !ok || p.ReqID != m.ReqID {
		return s
	}
	st := s.state.with()
	delete(st.pending, id)
	s.state = st
	return s
}
