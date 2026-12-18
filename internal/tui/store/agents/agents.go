// Package agents is the store of agents: the list of every running workspace's agents with their state and what a
// blocked one asks, and how its reads went. It imports store/fetch and its own client, nothing else from
// internal/tui.
package agents

import (
	"context"
	"errors"
	"maps"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/eleonorayaya/utena/internal/tui/store/fetch"
	"github.com/eleonorayaya/utena/internal/workspace"
)

// PollEvery is the time between refreshes while the store is polling; ReadTimeout bounds one read.
const (
	PollEvery   = 5 * time.Second
	ReadTimeout = 15 * time.Second
)

// Listed answers Refresh: the agents that could be read, and why the rest could not.
type Listed struct {
	Agents []Agent
	Err    error
}

// Polled is the tick of the poll; Gen is the run of the poll it belongs to.
type Polled struct{ Gen int }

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

// Message is the line for the toasts store: that the agent runs without the goal, when the server refused the
// assignment, then that the agent may be starting, when its pane started but was not ready, else that it did not start.
func (c Created) Message() string {
	var refused *workspace.AssignRefused
	if errors.As(c.Err, &refused) {
		return c.Req.Name + " runs in " + c.Req.Workspace + " but " + c.Req.Goal + " was not assigned to it"
	}
	var left *workspace.LeftRunning
	if errors.As(c.Err, &left) {
		return c.Req.Name + " may be starting in " + c.Req.Workspace
	}
	return "Could not start " + c.Req.Name + " in " + c.Req.Workspace
}

// ReadMsg asks the frame to read what the agent's pane shows through the store.
type ReadMsg struct{ Agent Agent }

// AnswerMsg asks the frame to send the agent a text, an answer to what it asks, through the store.
type AnswerMsg struct {
	Agent Agent
	Text  string
}

// Screen is the last read of an agent's pane: what it showed, or why it could not be read. Read is false before the
// first answer.
type Screen struct {
	Text string
	Err  error
	Read bool
}

// ScreenRead answers a read of the agent's pane.
type ScreenRead struct {
	Agent Agent
	Screen
}

// Answered answers Send: the agent and text, and why it failed, nil when the agent took it. The frame hands a
// failure to the toasts store.
type Answered struct {
	Agent Agent
	Text  string
	Err   error
}

// Message is the line for the toasts store.
func (a Answered) Message() string {
	return "Could not send the answer to " + a.Agent.Workspace + "." + a.Agent.Name
}

func key(a Agent) string { return a.Workspace + "." + a.Name }

// Store holds the agents. It is a value owned by the frame; Refresh returns the new store and the command that
// calls the client, and Update applies the answer.
type Store struct {
	client   Client
	list     []Agent
	fetch    fetch.State
	creating bool
	goal     string // the goal of the create in flight
	polling  bool
	gen      int
	flying   bool
	screens  map[string]Screen
	sending  map[string]bool
}

// New is an empty store that reads through c; with a nil c it only applies the messages it is given.
func New(c Client) Store { return Store{client: c} }

// Start begins the refreshes: one now, then one every PollEvery until Stop. Starting again ends the earlier run.
func (s Store) Start() (Store, tea.Cmd) {
	if s.client == nil {
		return s, nil
	}
	s.polling = true
	s.gen++
	return s.poll()
}

// Stop ends the refreshes; a read already under way still lands.
func (s Store) Stop() Store {
	s.polling = false
	return s
}

// Refresh reads the agents again: one call of the client, unless a read is still under way.
func (s Store) Refresh() (Store, tea.Cmd) {
	if s.client == nil || s.flying {
		return s, nil
	}
	s.flying = true
	c := s.client
	return s, func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), ReadTimeout)
		defer cancel()
		list, err := c.List(ctx)
		return Listed{Agents: list, Err: err}
	}
}

// Create creates the workspace and the agent. It is in flight until the client answers; then the list is read
// again. While one is in flight, Create does nothing.
func (s Store) Create(req Request) (Store, tea.Cmd) {
	if s.creating || s.client == nil {
		return s, nil
	}
	s.creating, s.goal = true, req.Goal
	c := s.client
	return s, func() tea.Msg { return Created{Req: req, Err: c.Create(context.Background(), req)} }
}

// Read reads what the agent's pane shows: one call of the client.
func (s Store) Read(a Agent) (Store, tea.Cmd) {
	if s.client == nil {
		return s, nil
	}
	c := s.client
	return s, func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), ReadTimeout)
		defer cancel()
		text, err := c.Screen(ctx, a)
		return ScreenRead{Agent: a, Screen: Screen{Text: text, Err: err, Read: true}}
	}
}

// Send types text into the agent's pane. It is in flight until the client answers; then the list and the screen
// are read again. While one is in flight for the agent, Send does nothing.
func (s Store) Send(a Agent, text string) (Store, tea.Cmd) {
	if s.client == nil || s.sending[key(a)] {
		return s, nil
	}
	s.sending = with(s.sending, key(a), true)
	c := s.client
	return s, func() tea.Msg { return Answered{Agent: a, Text: text, Err: c.Send(context.Background(), a, text)} }
}

func with[V any](m map[string]V, k string, v V) map[string]V {
	out := make(map[string]V, len(m)+1)
	maps.Copy(out, m)
	out[k] = v
	return out
}

// Update applies the answers to the store's calls and ignores every other message. A failed read that still
// returned agents keeps them, with the error.
func (s Store) Update(msg tea.Msg) (Store, tea.Cmd) {
	switch msg := msg.(type) {
	case Polled:
		if !s.polling || msg.Gen != s.gen {
			return s, nil
		}
		return s.poll()
	case Created:
		s.creating = false
		return s.Refresh()
	case ScreenRead:
		s.screens = with(s.screens, key(msg.Agent), msg.Screen)
	case Answered:
		s.sending = with(s.sending, key(msg.Agent), false)
		if msg.Err != nil {
			return s, nil
		}
		s, refresh := s.Refresh()
		s, read := s.Read(msg.Agent)
		return s, tea.Batch(refresh, read)
	case Listed:
		s.flying = false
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
	gen := s.gen
	return s, tea.Batch(refresh, tea.Tick(PollEvery, func(time.Time) tea.Msg { return Polled{Gen: gen} }))
}

// Creating reports whether a Create is waiting on the client.
func (s Store) Creating() bool { return s.creating }

// Sending reports whether a Send to the agent is waiting on the client.
func (s Store) Sending(a Agent) bool { return s.sending[key(a)] }

// ScreenOf is the last read of the agent's pane.
func (s Store) ScreenOf(a Agent) Screen { return s.screens[key(a)] }

// Find is the agent of the last list with this workspace and name.
func (s Store) Find(ws, name string) (Agent, bool) {
	for _, a := range s.list {
		if a.Workspace == ws && a.Name == name {
			return a, true
		}
	}
	return Agent{}, false
}

// Starting reports whether a Create for the goal is waiting on the client.
func (s Store) Starting(goal string) bool { return s.creating && s.goal == goal }

// Items are the agents of the last list, in the order the client gave them.
func (s Store) Items() []Agent { return s.list }

// Fetch is how the reads went: the last error and the last good time.
func (s Store) Fetch() fetch.State { return s.fetch }
