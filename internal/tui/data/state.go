// Package data is the one place the TUI's shared state lives and the one place that talks to the server. State
// is an immutable value that pages read through accessors and selectors; it changes only when the Store applies a
// message, and a change to the server's data only when the server has answered. It imports api, and nothing
// else from internal/tui.
package data

import (
	"maps"
	"time"

	"github.com/eleonorayaya/utena/internal/api"
)

// Status is where a Remote value is: not asked for, on its way, here, or failed.
type Status int

const (
	Unloaded Status = iota
	Loading
	Ready
	Failed
)

// Remote is a value read from the server on demand.
type Remote[T any] struct {
	Status Status
	Value  T
	Err    error
	At     time.Time
}

// Detail is one item with its tasks and what it waits on.
type Detail = api.WorkShowResponse

// Pending is an action sent to the server that it has not answered yet.
type Pending struct {
	Action Action
	ReqID  uint64
	At     time.Time
}

// Sync is how the last refreshes went.
type Sync struct {
	// LastOK is when a refresh last succeeded; zero before the first.
	LastOK time.Time
	// Err is why the last refresh failed; nil once one succeeds.
	Err error
}

// Notice is a result the person should see: "Approved ut-x", or an error with the action to retry.
type Notice struct {
	Text  string
	Err   error
	Retry Action
	At    time.Time
}

const maxNotices = 20

// State is what every page and the header read. Its fields are unexported: only the Store changes it.
type State struct {
	me      string // the caller's principal, read once at the start
	applied uint64 // the request id of the newest snapshot applied
	server  api.WorkListResponse
	pending map[string]Pending
	details map[string]Remote[Detail]
	sync    Sync
	notices []Notice
}

// Me is the caller's own principal as items name it; "" until it is known.
func (s State) Me() string { return s.me }

// Loaded reports whether the first snapshot has arrived.
func (s State) Loaded() bool { return s.applied > 0 }

// Items are the work items of the last snapshot: open and closed.
func (s State) Items() []api.WorkItem { return s.server.Items }

// Item is one work item of the last snapshot.
func (s State) Item(id string) (api.WorkItem, bool) {
	for _, it := range s.server.Items {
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

// Sync is how the last refreshes went.
func (s State) Sync() Sync { return s.sync }

// Offline reports whether the last refresh failed.
func (s State) Offline() bool { return s.sync.Err != nil }

// Detail is the item read with Load; Unloaded when it was not asked for.
func (s State) Detail(id string) Remote[Detail] { return s.details[id] }

// Notices are the results to show, oldest first.
func (s State) Notices() []Notice { return s.notices }

// with returns a copy that can be changed without touching s.
func (s State) with() State {
	s.pending = maps.Clone(s.pending)
	s.details = maps.Clone(s.details)
	s.notices = append([]Notice(nil), s.notices...)
	return s
}

func (s State) notice(n Notice) State {
	s.notices = append(s.notices, n)
	if len(s.notices) > maxNotices {
		s.notices = s.notices[len(s.notices)-maxNotices:]
	}
	return s
}
