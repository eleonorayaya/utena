// Package artifacts is the store of the attachments of work items: for each item the latest version of every
// artifact, for each artifact its versions, and the bytes of the versions that were read, each with its
// loading state and last error, and its own calls to the server. It imports api and store/fetch, nothing else from internal/tui.
package artifacts

import (
	"context"
	"maps"

	tea "charm.land/bubbletea/v2"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/tui/store/fetch"
)

// Listed answers List.
type Listed struct {
	Item      string
	Artifacts []api.Artifact
	Err       error
}

// VersionsListed answers Versions.
type VersionsListed struct {
	Item, Name string
	Versions   []api.Artifact
	Err        error
}

// BodyRead answers Read.
type BodyRead struct {
	Item, Name string
	Version    int
	Body       []byte
	Err        error
}

// ListMsg asks the frame to read the artifacts of an item through the store.
type ListMsg struct{ Item string }

// VersionsMsg asks the frame to read the versions of one artifact through the store.
type VersionsMsg struct{ Item, Name string }

// ReadMsg asks the frame to read one version through the store.
type ReadMsg struct {
	Item, Name string
	Version    int
}

type ref struct {
	item, name string
	version    int
}

// Entry is what the store holds for one call: its answer, whether it is waiting on the server, whether an
// answer has arrived, and why it failed.
type Entry[T any] struct {
	Data    T
	Loading bool
	Loaded  bool
	Err     error
}

// Store holds the artifacts. It is a value owned by whoever builds the pages; its methods return the new store
// and the command that calls the server, and Update applies the answer.
type Store struct {
	client   Client
	lists    map[string]Entry[[]api.Artifact]
	versions map[ref]Entry[[]api.Artifact]
	bodies   map[ref]Entry[[]byte]
	fetch    fetch.State
}

// New is an empty store that calls the server through c; with a nil c it only applies the messages it is given.
func New(c Client) Store { return Store{client: c} }

// List reads the artifacts of the item.
func (s Store) List(item string) (Store, tea.Cmd) {
	s.lists = set(s.lists, item, Entry[[]api.Artifact]{Data: s.lists[item].Data, Loading: true})
	c := s.client
	return s, call(c, func() tea.Msg {
		a, err := c.List(context.Background(), item)
		return Listed{Item: item, Artifacts: a, Err: err}
	})
}

// Versions reads the versions of one artifact.
func (s Store) Versions(item, name string) (Store, tea.Cmd) {
	k := ref{item: item, name: name}
	s.versions = set(s.versions, k, Entry[[]api.Artifact]{Data: s.versions[k].Data, Loading: true})
	c := s.client
	return s, call(c, func() tea.Msg {
		v, err := c.Versions(context.Background(), item, name)
		return VersionsListed{Item: item, Name: name, Versions: v, Err: err}
	})
}

// Read reads one version; one already read is not read again.
func (s Store) Read(item, name string, version int) (Store, tea.Cmd) {
	k := ref{item, name, version}
	if e, ok := s.bodies[k]; ok && (e.Loading || e.Err == nil) {
		return s, nil
	}
	s.bodies = set(s.bodies, k, Entry[[]byte]{Loading: true})
	c := s.client
	return s, call(c, func() tea.Msg {
		b, err := c.Read(context.Background(), item, name, version)
		return BodyRead{Item: item, Name: name, Version: version, Body: b, Err: err}
	})
}

// Update applies the answers to the store's calls and ignores every other message.
func (s Store) Update(msg tea.Msg) (Store, tea.Cmd) {
	switch msg := msg.(type) {
	case Listed:
		s.lists = set(s.lists, msg.Item, Entry[[]api.Artifact]{Data: msg.Artifacts, Loaded: true, Err: msg.Err})
		return s.settle(msg.Err), nil
	case VersionsListed:
		s.versions = set(s.versions, ref{item: msg.Item, name: msg.Name}, Entry[[]api.Artifact]{Data: msg.Versions, Loaded: true, Err: msg.Err})
		return s.settle(msg.Err), nil
	case BodyRead:
		s.bodies = set(s.bodies, ref{msg.Item, msg.Name, msg.Version}, Entry[[]byte]{Data: msg.Body, Loaded: true, Err: msg.Err})
		return s.settle(msg.Err), nil
	}
	return s, nil
}

// settle records an answer in the fetch state. A good answer clears the error only when no other call is still
// failed.
func (s Store) settle(err error) Store {
	if err != nil {
		s.fetch = s.fetch.Fail(err)
		return s
	}
	for _, e := range s.lists {
		if e.Err != nil {
			return s
		}
	}
	for _, e := range s.versions {
		if e.Err != nil {
			return s
		}
	}
	for _, e := range s.bodies {
		if e.Err != nil {
			return s
		}
	}
	s.fetch = s.fetch.OK()
	return s
}

// Retry asks again for every call that failed, and only those.
func (s Store) Retry() (Store, tea.Cmd) {
	var cmds []tea.Cmd
	var cmd tea.Cmd
	for item, e := range s.lists {
		if e.Err != nil {
			s, cmd = s.List(item)
			cmds = append(cmds, cmd)
		}
	}
	for k, e := range s.versions {
		if e.Err != nil {
			s, cmd = s.Versions(k.item, k.name)
			cmds = append(cmds, cmd)
		}
	}
	for k, e := range s.bodies {
		if e.Err != nil {
			s, cmd = s.Read(k.item, k.name, k.version)
			cmds = append(cmds, cmd)
		}
	}
	return s, tea.Batch(cmds...)
}

// Fetch is how the reads went: the last error and the last good time.
func (s Store) Fetch() fetch.State { return s.fetch }

// Artifacts is the latest version of every artifact of the item.
func (s Store) Artifacts(item string) Entry[[]api.Artifact] { return s.lists[item] }

// VersionsOf is every version of the artifact, oldest first.
func (s Store) VersionsOf(item, name string) Entry[[]api.Artifact] {
	return s.versions[ref{item: item, name: name}]
}

// Body is the bytes of one version.
func (s Store) Body(item, name string, version int) Entry[[]byte] {
	return s.bodies[ref{item, name, version}]
}

func call(c Client, f func() tea.Msg) tea.Cmd {
	if c == nil {
		return nil
	}
	return f
}

func set[K comparable, V any](m map[K]V, k K, v V) map[K]V {
	m = maps.Clone(m)
	if m == nil {
		m = map[K]V{}
	}
	m[k] = v
	return m
}
