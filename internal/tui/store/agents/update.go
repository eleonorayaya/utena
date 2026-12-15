package agents

import (
	"context"
	"errors"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/eleonorayaya/utena/internal/tui/store"
)

// ErrBusy is why an action on an agent that already has one in flight is refused.
var ErrBusy = errors.New("another change to this agent is still waiting for the server")

const (
	defaultPoll = 15 * time.Second
	maxBackoff  = 8
)

// Client is what the store needs from the server: one call lists the agents.
type Client interface {
	List(ctx context.Context) ([]Agent, error)
	Stop(ctx context.Context, label string) error
}

// Options connect the store to the server and the clock. A nil Client makes a store that only applies the
// messages it is given.
type Options struct {
	Client    Client
	Now       func() time.Time
	Ctx       context.Context
	PollEvery time.Duration
}

// Store holds the State and applies this store's messages to it.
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

// Init reads the agents and starts the poll.
func (s Store) Init() (Store, tea.Cmd) {
	s, refresh := s.refresh()
	return s, tea.Batch(refresh, s.tick())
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
	case PollMsg:
		s, refresh := s.refresh()
		return s, tea.Batch(refresh, s.tick())
	case Snapshot:
		if msg.ReqID < s.state.applied {
			return s, nil
		}
		st := s.state.with()
		st.applied, st.list = msg.ReqID, msg.List
		s.state, s.backoff = st, 1
		return s, nil
	case RefreshFailed:
		if msg.ReqID >= s.state.applied {
			s.backoff = min(s.backoff*2, maxBackoff)
		}
		return s, nil
	case Stop:
		return s.stop(msg)
	case Applied:
		label := Target(msg.Action)
		if p, ok := s.state.pending[label]; !ok || p.ReqID != msg.ReqID {
			return s, nil
		}
		st := s.state.with()
		delete(st.pending, label)
		s.state = st
		return s.refresh()
	case Failed:
		label := Target(msg.Action)
		if p, ok := s.state.pending[label]; ok && p.ReqID == msg.ReqID {
			st := s.state.with()
			delete(st.pending, label)
			s.state = st
		}
		return s, nil
	}
	return s, nil
}

// stop marks the agent in flight and calls the server; the list changes only when the server has answered.
func (s Store) stop(a Stop) (Store, tea.Cmd) {
	if _, busy := s.state.pending[a.Label]; busy {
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
	st.pending[a.Label] = Pending{Action: a, ReqID: id, At: now()}
	s.state = st
	return s, func() tea.Msg {
		if err := c.Stop(ctx, a.Label); err != nil {
			return Failed{Action: a, ReqID: id, Err: err, At: now()}
		}
		return Applied{Action: a, ReqID: id, At: now()}
	}
}
