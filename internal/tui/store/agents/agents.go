// Package agents is the store of agents: the list of every running workspace's agents with their state and what a
// blocked one asks, whether it is loading, when it was last read, the last error, and its own calls.
package agents

import (
	"context"
	"time"

	tea "charm.land/bubbletea/v2"
)

// PollEvery is the time between refreshes.
const PollEvery = 5 * time.Second

// Listed answers Refresh: the agents, or why they could not be read.
type Listed struct {
	Agents []Agent
	Err    error
	seq    uint64
}

// Polled is the tick of the poll.
type Polled struct{}

// Store holds the agents. It is a value owned by the frame; its methods return the new store and the command that
// calls the server, and Update applies the answer.
type Store struct {
	client  Client
	list    []Agent
	loading bool
	loaded  bool
	at      time.Time
	err     error
	sent    uint64
	applied uint64
}

// New is an empty store that calls c; with a nil c it only applies the messages it is given.
func New(c Client) Store { return Store{client: c} }

// Init starts the refreshes: one now, then one every PollEvery.
func (s Store) Init() (Store, tea.Cmd) { return s.poll() }

// Refresh reads the agents again: one call.
func (s Store) Refresh() (Store, tea.Cmd) {
	if s.client == nil {
		return s, nil
	}
	s.sent++
	s.loading = true
	seq, c := s.sent, s.client
	return s, func() tea.Msg {
		list, err := c.List(context.Background())
		return Listed{Agents: list, Err: err, seq: seq}
	}
}

// Update applies the answers to the store's calls and ignores every other message.
func (s Store) Update(msg tea.Msg) (Store, tea.Cmd) {
	switch msg := msg.(type) {
	case Polled:
		return s.poll()
	case Listed:
		if msg.seq < s.applied {
			return s, nil
		}
		s.applied = msg.seq
		s.loading = msg.seq < s.sent
		s.err = msg.Err
		if msg.Err == nil {
			s.list, s.loaded, s.at = msg.Agents, true, time.Now()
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

// Items are the agents of the last list, in the order the client gave them.
func (s Store) Items() []Agent { return s.list }

// Loading reports whether a refresh is waiting on the server.
func (s Store) Loading() bool { return s.loading }

// Loaded reports whether a list has arrived.
func (s Store) Loaded() bool { return s.loaded }

// Refreshed is when the list was last read; zero before the first.
func (s Store) Refreshed() time.Time { return s.at }

// Err is why the last refresh failed; nil once one works. The last list stays.
func (s Store) Err() error { return s.err }
