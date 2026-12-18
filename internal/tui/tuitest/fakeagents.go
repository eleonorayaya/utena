package tuitest

import (
	"context"
	"slices"
	"sync"

	"github.com/eleonorayaya/utena/internal/tui/store/agents"
)

// FakeAgents is an agents.Client the test controls: it answers from what Set gave it and counts the calls.
type FakeAgents struct {
	mu    sync.Mutex
	list  []agents.Agent
	err   error
	calls int
}

// NewFakeAgents answers List with l.
func NewFakeAgents(l ...agents.Agent) *FakeAgents { return &FakeAgents{list: l} }

// Set makes List answer l, or fail with err when it is not nil.
func (f *FakeAgents) Set(err error, l ...agents.Agent) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.list, f.err = l, err
}

// Calls is how many times List was called.
func (f *FakeAgents) Calls() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls
}

func (f *FakeAgents) List(context.Context) ([]agents.Agent, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	return slices.Clone(f.list), f.err
}
