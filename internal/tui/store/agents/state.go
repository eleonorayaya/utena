// Package agents is the store of agents: the list the server gave and the actions in flight. It has the shape
// of store/work and imports nothing else from internal/tui but store.
package agents

import (
	"maps"
	"time"
)

// Agent is one agent: its label (WORKSPACE.NAME) and what it is doing ("working", "blocked", "idle").
type Agent struct {
	Label string
	State string
}

// Pending is an action sent to the server that it has not answered yet.
type Pending struct {
	Action Action
	ReqID  uint64
	At     time.Time
}

// State is what pages read from the agents store. Its fields are unexported.
type State struct {
	applied uint64
	list    []Agent
	pending map[string]Pending
}

// Loaded reports whether the first list has arrived.
func (s State) Loaded() bool { return s.applied > 0 }

// List are the agents of the last snapshot.
func (s State) List() []Agent { return s.list }

// ByLabel is one agent of the last snapshot.
func ByLabel(s State, label string) (Agent, bool) {
	for _, a := range s.list {
		if a.Label == label {
			return a, true
		}
	}
	return Agent{}, false
}

// Blocked are the agents waiting for an answer.
func Blocked(s State) []Agent {
	var out []Agent
	for _, a := range s.list {
		if a.State == "blocked" {
			out = append(out, a)
		}
	}
	return out
}

// InFlight is the action waiting on the server for the agent.
func (s State) InFlight(label string) (Pending, bool) {
	p, ok := s.pending[label]
	return p, ok
}

func (s State) with() State {
	s.pending = maps.Clone(s.pending)
	return s
}
