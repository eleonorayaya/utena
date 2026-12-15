// Package status is the store of how the refreshes went: per source, when one last worked and why the last one
// failed. It takes only the outcomes the other stores report and calls no server.
package status

import (
	"maps"
	"time"

	"github.com/eleonorayaya/utena/internal/tui/store"
)

// Source is how one source of data is doing.
type Source struct {
	// LastOK is when a refresh last worked; zero before the first.
	LastOK time.Time
	// Err is why the last refresh failed; nil once one works.
	Err error
}

// State is what pages read.
type State struct{ sources map[string]Source }

// Source is how the named source ("work", "agents") is doing.
func (s State) Source(name string) Source { return s.sources[name] }

// Offline reports whether the last refresh of any source failed.
func (s State) Offline() bool {
	for _, src := range s.sources {
		if src.Err != nil {
			return true
		}
	}
	return false
}

// LastOK is the oldest time at which the sources last worked: the person is looking at data at least this
// fresh; zero while any source has not worked yet.
func (s State) LastOK() time.Time {
	var oldest time.Time
	for _, src := range s.sources {
		if src.LastOK.IsZero() {
			return time.Time{}
		}
		if oldest.IsZero() || src.LastOK.Before(oldest) {
			oldest = src.LastOK
		}
	}
	return oldest
}

// Store holds the State.
type Store struct{ state State }

// New is an empty store.
func New() Store { return Store{} }

// State is what pages read.
func (s Store) State() State { return s.state }

// Update records the outcome of a refresh; every other outcome is ignored.
func (s Store) Update(ev store.Event) Store {
	o := ev.Outcome()
	if !o.Refresh {
		return s
	}
	sources := maps.Clone(s.state.sources)
	if sources == nil {
		sources = map[string]Source{}
	}
	src := sources[o.Source]
	if o.Err != nil {
		src.Err = o.Err
	} else {
		src.LastOK, src.Err = o.At, nil
	}
	sources[o.Source] = src
	s.state = State{sources: sources}
	return s
}
