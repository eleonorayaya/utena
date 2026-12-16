// Package work is the store of work items: the list the server gave, whether it is loading, when it was last
// read, the last error, and its own calls to the server. It imports api, nothing from internal/tui.
package work

import (
	"context"
	"maps"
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

// ApproveMsg asks the frame to approve the item with this ID through the store.
type ApproveMsg struct{ ID string }

// SendBackMsg asks the frame to send the item with this ID back with this reason through the store.
type SendBackMsg struct{ ID, Reason string }

// Approved answers Approve: nil, or why the server refused, which the frame hands to the toasts store.
type Approved struct {
	ID  string
	Err error
}

// SentBack answers SendBack: nil, or why the server refused, which the frame hands to the toasts store.
type SentBack struct {
	ID  string
	Err error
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
	sent    uint64          // refreshes sent
	applied uint64          // the refresh whose answer is applied
	flying  map[string]bool // the items with an action in flight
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

// Approve approves the item with an optional text. The item is in flight until the server answers; then the list
// is read again. While an action on the item is in flight, Approve does nothing.
func (s Store) Approve(id, text string) (Store, tea.Cmd) {
	c := s.client
	return s.act(id, func() tea.Msg { return Approved{ID: id, Err: c.Approve(context.Background(), id, text)} })
}

// SendBack sends the item back with a reason, in flight and read again as Approve is.
func (s Store) SendBack(id, reason string) (Store, tea.Cmd) {
	c := s.client
	return s.act(id, func() tea.Msg { return SentBack{ID: id, Err: c.SendBack(context.Background(), id, reason)} })
}

// act marks the item in flight and runs call, unless an action on it is already in flight.
func (s Store) act(id string, call tea.Cmd) (Store, tea.Cmd) {
	if s.flying[id] || s.client == nil {
		return s, nil
	}
	s.flying = maps.Clone(s.flying)
	if s.flying == nil {
		s.flying = map[string]bool{}
	}
	s.flying[id] = true
	return s, call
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
	case Approved:
		return s.acted(msg.ID, msg.Err)
	case SentBack:
		return s.acted(msg.ID, msg.Err)
	}
	return s, nil
}

// acted ends the item's flight; when the server accepted, the list is read again.
func (s Store) acted(id string, err error) (Store, tea.Cmd) {
	s.flying = maps.Clone(s.flying)
	delete(s.flying, id)
	if err == nil {
		return s.Refresh()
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

// Items are the work items of the last list, in the order the server gave them.
func (s Store) Items() []api.WorkItem { return s.list.Items }

// Loading reports whether a refresh is waiting on the server.
func (s Store) Loading() bool { return s.loading }

// Loaded reports whether a list has arrived.
func (s Store) Loaded() bool { return s.loaded }

// Refreshed is when the list was last read; zero before the first.
func (s Store) Refreshed() time.Time { return s.at }

// Err is why the last refresh failed; nil once one works. The last list stays.
func (s Store) Err() error { return s.err }

// InFlight reports whether an action on the item is waiting on the server.
func (s Store) InFlight(id string) bool { return s.flying[id] }
