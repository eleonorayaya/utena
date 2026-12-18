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
	// CreateErr is what Create answers; the requests it was given are in Created.
	CreateErr error
	// Hold, when set, makes Create wait until it is closed.
	Hold    chan struct{}
	created []agents.Request
}

// NewFakeAgents answers List with l.
func NewFakeAgents(l ...agents.Agent) *FakeAgents { return &FakeAgents{list: l} }

// Set makes List answer l, with err when it is not nil.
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

// Created are the requests Create was given, in order.
func (f *FakeAgents) Created() []agents.Request {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.created)
}

func (f *FakeAgents) Create(_ context.Context, req agents.Request) error {
	f.mu.Lock()
	f.created = append(f.created, req)
	hold := f.Hold
	f.mu.Unlock()
	if hold != nil {
		<-hold
	}
	return f.CreateErr
}

func (f *FakeAgents) List(context.Context) ([]agents.Agent, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	return slices.Clone(f.list), f.err
}
