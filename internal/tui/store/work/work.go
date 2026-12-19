// Package work is the store of work items: the list the server gave, whether it is loading, when it was last
// read, the last error, and its own calls to the server. It imports api and store/fetch, nothing else from internal/tui.
package work

import (
	"context"
	"maps"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/tui/store/fetch"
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

// Approved answers Approve: nil, or why the server refused, which the frame hands to the toasts store.
type Approved struct {
	ID  string
	Err error
}

// SendBackMsg asks the frame to send the item with this ID back, with a reason, through the store.
type SendBackMsg struct{ ID, Reason string }

// SentBack answers SendBack: nil, or why the server refused, which the frame hands to the toasts store.
type SentBack struct {
	ID  string
	Err error
}

// DoneMsg asks the frame to mark the item with this ID done through the store.
type DoneMsg struct{ ID string }

// Completed answers Done: nil, or why the server refused, which the frame hands to the toasts store.
type Completed struct {
	ID  string
	Err error
}

// Polled is the tick of the poll.
type Polled struct{}

// Store holds the work items. It is a value owned by the frame; its methods return the new store and the command
// that calls the server, and Update applies the answer.
type Store struct {
	client   Client
	me       string
	list     api.WorkListResponse
	loading  bool
	loaded   bool
	fetch    fetch.State
	sent     uint64          // refreshes sent
	applied  uint64          // the refresh whose answer is applied
	flying   map[string]bool // the items with an action in flight
	creating bool            // a create in flight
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
	s, ok := s.start(id)
	if !ok {
		return s, nil
	}
	c := s.client
	return s, func() tea.Msg { return Approved{ID: id, Err: c.Approve(context.Background(), id, text)} }
}

// SendBack sends the item back with a reason, in flight and refreshed as Approve is.
func (s Store) SendBack(id, reason string) (Store, tea.Cmd) {
	s, ok := s.start(id)
	if !ok {
		return s, nil
	}
	c := s.client
	return s, func() tea.Msg { return SentBack{ID: id, Err: c.SendBack(context.Background(), id, reason)} }
}

// Done marks the item done, in flight and refreshed as Approve is.
func (s Store) Done(id string) (Store, tea.Cmd) {
	s, ok := s.start(id)
	if !ok {
		return s, nil
	}
	c := s.client
	return s, func() tea.Msg { return Completed{ID: id, Err: c.Done(context.Background(), id)} }
}

// start marks the item in flight; false when there is no server or an action on it is already in flight.
func (s Store) start(id string) (Store, bool) {
	if s.flying[id] || s.client == nil {
		return s, false
	}
	s.flying = maps.Clone(s.flying)
	if s.flying == nil {
		s.flying = map[string]bool{}
	}
	s.flying[id] = true
	return s, true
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
		if msg.Err != nil {
			s.fetch = s.fetch.Fail(msg.Err)
		} else {
			s.list, s.loaded, s.fetch = msg.List, true, s.fetch.OK()
		}
	case Approved:
		return s.finish(msg.ID, msg.Err)
	case SentBack:
		return s.finish(msg.ID, msg.Err)
	case Completed:
		return s.finish(msg.ID, msg.Err)
	case Edited:
		return s.finish(msg.ID, msg.Err)
	case Created:
		s.creating = false
		if msg.Err == nil {
			return s.Refresh()
		}
		return s, nil
	}
	return s, nil
}

// finish ends the action on the item and reads the list again when it worked.
func (s Store) finish(id string, err error) (Store, tea.Cmd) {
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

// Fetch is how the reads of the list went: the last error and the last good time. The last list stays.
func (s Store) Fetch() fetch.State { return s.fetch }

// InFlight reports whether an action on the item is waiting on the server.
func (s Store) InFlight(id string) bool { return s.flying[id] }
