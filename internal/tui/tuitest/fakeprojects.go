package tuitest

import "context"

// FakeProjects answers List with the names it was made with.
type FakeProjects struct{ names []string }

// NewFakeProjects is a server with projects of the names.
func NewFakeProjects(names ...string) *FakeProjects { return &FakeProjects{names: names} }

func (f *FakeProjects) List(context.Context) ([]string, error) { return f.names, nil }
