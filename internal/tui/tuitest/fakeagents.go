package tuitest

import (
	"context"
	"slices"
	"sync"

	"github.com/eleonorayaya/utena/internal/tui/store/agents"
)

type FakeAgents struct {
	mu    sync.Mutex
	list  []agents.Agent
	err   error
	calls int
}

func NewFakeAgents(l ...agents.Agent) *FakeAgents { return &FakeAgents{list: l} }

func (f *FakeAgents) Set(err error, l ...agents.Agent) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.list, f.err = l, err
}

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
