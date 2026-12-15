package work

import (
	"context"
	"errors"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/eleonorayaya/utena/internal/tui/store"
)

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

// Store holds the State. It is a value owned by the frame; Bubble Tea runs Update on one goroutine, so it needs
// no lock. Its methods (actions.go) return the new store and the command that calls the server; a command never
// changes the store, it returns a message for Update.
type Store struct {
	state   State
	client  Client
	now     func() time.Time
	ctx     context.Context
	every   time.Duration
	sent    uint64 // the number of refreshes sent
	backoff int
}

// New is an empty store.
func New(opts Options) Store {
	s := Store{client: opts.Client, now: opts.Now, ctx: opts.Ctx, every: opts.PollEvery, backoff: 1}
	if s.now == nil {
		s.now = time.Now
	}
	if s.ctx == nil {
		s.ctx = context.Background()
	}
	if s.every <= 0 {
		s.every = defaultPoll
	}
	return s
}

// State is what pages read.
func (s Store) State() State { return s.state }

// Update applies the answers of the store's calls; every other message leaves it as it is.
func (s Store) Update(msg tea.Msg) (Store, tea.Cmd) {
	switch msg := msg.(type) {
	case Identified:
		// Even a failed answer starts the refreshes; the caller stays unknown, so nothing awaits the person.
		if msg.Err == nil {
			s.state.me = msg.Principal
		}
		return s.poll()
	case Polled:
		return s.poll()
	case Listed:
		return s.listed(msg), nil
	case Shown:
		st := s.state.with()
		if msg.Err != nil {
			cur := st.details[msg.ID]
			cur.Status, cur.Err, cur.At = store.Failed, msg.Err, s.now()
			st.details[msg.ID] = cur
		} else {
			st.details[msg.ID] = store.Remote[Detail]{Status: store.Ready, Value: msg.Show, At: s.now()}
		}
		s.state = st
	case Approved:
		if _, ok := s.state.pending[msg.ID]; !ok || errors.Is(msg.Err, ErrBusy) {
			return s, nil
		}
		st := s.state.with()
		delete(st.pending, msg.ID)
		s.state = st
		if msg.Err == nil {
			return s.Refresh()
		}
	}
	return s, nil
}

// poll refreshes and sets the next tick, later after failures.
func (s Store) poll() (Store, tea.Cmd) {
	s, refresh := s.Refresh()
	if s.client == nil {
		return s, nil
	}
	return s, tea.Batch(refresh, tea.Tick(s.every*time.Duration(s.backoff), func(time.Time) tea.Msg { return Polled{} }))
}

// listed applies an answer to Refresh. An answer older than the one applied is dropped: a refresh sent before an
// approve can answer after the one the approve sent, with the task still in it.
func (s Store) listed(m Listed) Store {
	if m.seq < s.state.applied {
		return s
	}
	if m.Err != nil {
		s.state.sync.Err = m.Err
		s.backoff = min(s.backoff*2, maxBackoff)
		return s
	}
	s.state.applied, s.state.loaded, s.state.list = m.seq, true, m.List
	s.state.sync = Sync{LastOK: s.now()}
	s.backoff = 1
	return s
}
