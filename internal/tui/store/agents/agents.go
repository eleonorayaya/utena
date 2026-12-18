// Package agents is the store of agents: the list of every running workspace's agents with their state and what a
// blocked one asks, and how its reads went. It imports store/fetch and its own client, nothing else from
// internal/tui.
package agents

import (
	"context"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/eleonorayaya/utena/internal/tui/store/fetch"
)

// PollEvery is the time between refreshes.
const PollEvery = 5 * time.Second

// Listed answers Refresh: the agents that could be read, and why the rest could not.
type Listed struct {
	Agents []Agent
	Err    error
}

// Polled is the tick of the poll.
type Polled struct{}

// Request is a new agent for a goal: the workspace is created on Host, the agent of Kind and Name started in it
// with Prompt, and Goal assigned to the agent.
type Request struct {
	Goal, Host, Workspace, Kind, Name, Prompt string
}

// CreateMsg asks the frame to create the agent through the store.
type CreateMsg struct{ Req Request }

// Created answers Create: the request and why it failed, nil when the agent runs and holds the goal. The frame
// hands a failure to the toasts store.
type Created struct {
	Req Request
	Err error
}

// Store holds the agents. It is a value owned by the frame; Refresh returns the new store and the command that
// calls the client, and Update applies the answer.
type Store struct {
	client   Client
	list     []Agent
	fetch    fetch.State
	creating bool
}

// New is an empty store that reads through c; with a nil c it only applies the messages it is given.
func New(c Client) Store { return Store{client: c} }

// Init starts the refreshes: one now, then one every PollEvery.
func (s Store) Init() (Store, tea.Cmd) { return s.poll() }

// Refresh reads the agents again: one call of the client.
func (s Store) Refresh() (Store, tea.Cmd) {
	if s.client == nil {
		return s, nil
	}
	c := s.client
	return s, func() tea.Msg {
		list, err := c.List(context.Background())
		return Listed{Agents: list, Err: err}
	}
}

// Create creates the workspace and the agent. It is in flight until the client answers; then the list is read
// again. While one is in flight, Create does nothing.
func (s Store) Create(req Request) (Store, tea.Cmd) {
	if s.creating || s.client == nil {
		return s, nil
	}
	s.creating = true
	c := s.client
	return s, func() tea.Msg { return Created{Req: req, Err: c.Create(context.Background(), req)} }
}

// Update applies the answers to the store's calls and ignores every other message. A failed read that still
// returned agents keeps them, with the error.
func (s Store) Update(msg tea.Msg) (Store, tea.Cmd) {
	switch msg := msg.(type) {
	case Polled:
		return s.poll()
	case Created:
		s.creating = false
		return s.Refresh()
	case Listed:
		if msg.Err != nil {
			s.fetch = s.fetch.Fail(msg.Err)
		} else {
			s.fetch = s.fetch.OK()
		}
		if msg.Err == nil || msg.Agents != nil {
			s.list = msg.Agents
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

// Fetch is how the reads went: the last error and the last good time.
func (s Store) Fetch() fetch.State { return s.fetch }
