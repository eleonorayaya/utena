// Package projects is the store of the project names the server knows, with its loading state and last error. It
// imports api and store/fetch, nothing else from internal/tui.
package projects

import (
	"context"
	"errors"

	tea "charm.land/bubbletea/v2"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/tui/store/fetch"
)

// ListMsg asks the frame to read the projects through the store.
type ListMsg struct{}

// Listed answers List.
type Listed struct {
	Names []string
	Err   error
}

// Client is what the store needs from the server. NewClient is the real one; tests use tuitest.FakeProjects.
type Client interface {
	// List reads the names of the projects.
	List(ctx context.Context) ([]string, error)
}

type server struct {
	c    *api.Client
	host string
}

// NewClient is the Client for the projects of a host on the utena server.
func NewClient(c *api.Client, host string) Client { return server{c, host} }

func (s server) List(ctx context.Context) ([]string, error) {
	if s.host == "" {
		return nil, errors.New("no host for the projects: run utena config set host NAME")
	}
	list, err := s.c.ListProjects(ctx, s.host)
	names := make([]string, len(list))
	for i, p := range list {
		names[i] = p.Name
	}
	return names, err
}

// Store holds the names. It is a value owned by whoever builds the pages; List returns the new store and the
// command that calls the server, and Update applies the answer.
type Store struct {
	client  Client
	names   []string
	loading bool
	loaded  bool
	fetch   fetch.State
}

// New is an empty store that calls the server through c; with a nil c it only applies the messages it is given.
func New(c Client) Store { return Store{client: c} }

// List reads the projects again.
func (s Store) List() (Store, tea.Cmd) {
	if s.client == nil {
		return s, nil
	}
	s.loading = true
	c := s.client
	return s, func() tea.Msg {
		names, err := c.List(context.Background())
		return Listed{Names: names, Err: err}
	}
}

// Update applies the answer to the store's call and ignores every other message.
func (s Store) Update(msg tea.Msg) (Store, tea.Cmd) {
	if l, ok := msg.(Listed); ok {
		s.loading, s.loaded = false, true
		if l.Err != nil {
			s.fetch = s.fetch.Fail(l.Err)
		} else {
			s.names, s.fetch = l.Names, s.fetch.OK()
		}
	}
	return s, nil
}

// Names are the project names, as last read.
func (s Store) Names() []string { return s.names }

// Loading is whether a read is waiting on the server.
func (s Store) Loading() bool { return s.loading }

// Loaded is whether a read has been answered.
func (s Store) Loaded() bool { return s.loaded }

// Fetch is how the reads went: the last error and the last good time.
func (s Store) Fetch() fetch.State { return s.fetch }
