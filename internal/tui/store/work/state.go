// Package work is the store of work items: the list the server gave, the detail of an item read on demand, and
// the actions in flight. Its State is an immutable value that pages read through accessors and selectors; it
// changes only when the Store applies a message, and the list only when the server has answered. It imports api
// and store, nothing else from internal/tui.
package work

import (
	"maps"
	"time"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/tui/store"
)

// Detail is one item with its tasks and what it waits on.
type Detail = api.WorkShowResponse

// Pending is an action sent to the server that it has not answered yet.
type Pending struct {
	Action Action
	ReqID  uint64
	At     time.Time
}

// Sync is how the refreshes of the list went.
type Sync struct {
	// LastOK is when a refresh last worked; zero before the first.
	LastOK time.Time
	// Err is why the last refresh failed; nil once one works.
	Err error
}

// State is what every page and the header read from the work store. Its fields are unexported.
type State struct {
	me      string // the caller's principal, read once at the start
	applied uint64 // the request id of the newest snapshot applied
	sync    Sync
	list    api.WorkListResponse
	pending map[string]Pending
	details map[string]store.Remote[Detail]
}

// Me is the caller's own principal as items name it; "" until it is known.
func (s State) Me() string { return s.me }

// Loaded reports whether the first snapshot has arrived.
func (s State) Loaded() bool { return s.applied > 0 }

// Sync is how the refreshes of the list went.
func (s State) Sync() Sync { return s.sync }

// Offline reports whether the last refresh failed.
func (s State) Offline() bool { return s.sync.Err != nil }

// Items are the work items of the last snapshot: open and closed.
func (s State) Items() []api.WorkItem { return s.list.Items }

// Item is one work item of the last snapshot.
func (s State) Item(id string) (api.WorkItem, bool) {
	for _, it := range s.list.Items {
		if it.ID == id {
			return it, true
		}
	}
	return api.WorkItem{}, false
}

// InFlight is the action waiting on the server for the item. The item itself is not changed: it is drawn
// dimmed with its verb until the server answers.
func (s State) InFlight(id string) (Pending, bool) {
	p, ok := s.pending[id]
	return p, ok
}

// Detail is the item read with Load; Unloaded when it was not asked for.
func (s State) Detail(id string) store.Remote[Detail] { return s.details[id] }

// with returns a copy that can be changed without touching s.
func (s State) with() State {
	s.pending = maps.Clone(s.pending)
	s.details = maps.Clone(s.details)
	return s
}
