// Package work is the store of work items: the list the server gave, whether it is loading, when it was last
// read, the last error, and its own calls to the server. It imports api, nothing from internal/tui.
package work

import (
	"context"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/eleonorayaya/utena/internal/api"
)

// PollEvery is the time between refreshes.
const PollEvery = 15 * time.Second

// Identified answers Init: who the caller is.
type Identified struct {
	Principal string
	Err       error
}

// Listed answers Refresh: the work list, or why it could not be read.
type Listed struct {
	List api.WorkListResponse
	Err  error
	seq  uint64
}

// Polled is the tick of the poll.
type Polled struct{}

// Store holds the work items. It is a value owned by the frame; its methods return the new store and the command
// that calls the server, and Update applies the answer.
type Store struct {
	client  Client
	me      string
	list    api.WorkListResponse
	loading bool
	loaded  bool
	at      time.Time
	err     error
	sent    uint64 // refreshes sent
	applied uint64 // the refresh whose answer is applied
}

// New is an empty store that calls the server through c; with a nil c it only applies the messages it is given.
func New(c Client) Store { return Store{client: c} }

// Init asks who the caller is, once; Identified starts the refreshes.
func (s Store) Init() tea.Cmd {
	if s.client == nil {
		return nil
	}
	c := s.client
	return func() tea.Msg {
		who, err := c.Whoami(context.Background())
		return Identified{Principal: who, Err: err}
	}
}

// Refresh reads the work list again: one call.
func (s Store) Refresh() (Store, tea.Cmd) {
	if s.client == nil {
		return s, nil
	}
	s.sent++
	s.loading = true
	seq, c := s.sent, s.client
	return s, func() tea.Msg {
		list, err := c.List(context.Background())
		return Listed{List: list, Err: err, seq: seq}
	}
}

// Update applies the answers to the store's calls and ignores every other message.
func (s Store) Update(msg tea.Msg) (Store, tea.Cmd) {
	switch msg := msg.(type) {
	case Identified:
		// A failed answer still starts the refreshes; the caller stays unknown, so nothing awaits the person.
		if msg.Err == nil {
			s.me = msg.Principal
		}
		return s.poll()
	case Polled:
		return s.poll()
	case Listed:
		// A refresh sent before another can answer after it: the older answer is dropped.
		if msg.seq < s.applied {
			return s, nil
		}
		s.applied = msg.seq
		s.loading = msg.seq < s.sent
		s.err = msg.Err
		if msg.Err == nil {
			s.list, s.loaded, s.at = msg.List, true, time.Now()
		}
	}
	return s, nil
}

func (s Store) poll() (Store, tea.Cmd) {
	s, refresh := s.Refresh()
	if refresh == nil {
		return s, nil
	}
	return s, tea.Batch(refresh, tea.Tick(PollEvery, func(time.Time) tea.Msg { return Polled{} }))
}

// Me is the caller's principal; "" until it is known.
func (s Store) Me() string { return s.me }

// Items are the work items of the last list: open and closed.
func (s Store) Items() []api.WorkItem { return s.list.Items }

// Loading reports whether a refresh is waiting on the server.
func (s Store) Loading() bool { return s.loading }

// Loaded reports whether a list has arrived.
func (s Store) Loaded() bool { return s.loaded }

// Refreshed is when the list was last read; zero before the first.
func (s Store) Refreshed() time.Time { return s.at }

// Err is why the last refresh failed; nil once one works. The last list stays.
func (s Store) Err() error { return s.err }
