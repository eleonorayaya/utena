// Package notices is the store of what to tell the person: a result ("Approved ut-1") or an error with the action
// to try again. It takes only the outcomes the other stores report and calls no server.
package notices

import (
	"slices"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/eleonorayaya/utena/internal/tui/store"
)

const max = 20

// Notice is one thing to tell.
type Notice struct {
	Text string
	// Err is why it failed; nil for a result.
	Err error
	// Retry is the action to send again after a failure.
	Retry tea.Msg
	At    time.Time
}

// State is what pages read: the last few notices, oldest first.
type State struct{ list []Notice }

// List are the notices to show.
func (s State) List() []Notice { return s.list }

// Last is the newest notice.
func (s State) Last() (Notice, bool) {
	if len(s.list) == 0 {
		return Notice{}, false
	}
	return s.list[len(s.list)-1], true
}

// Store holds the State.
type Store struct{ state State }

// New is an empty store.
func New() Store { return Store{} }

// State is what pages read.
func (s Store) State() State { return s.state }

// Update turns an outcome that has something to say into a notice; a refresh is quiet.
func (s Store) Update(ev store.Event) Store {
	o := ev.Outcome()
	if o.Refresh || o.Text == "" {
		return s
	}
	n := Notice{Text: o.Text, Err: o.Err, Retry: o.Retry, At: o.At}
	if o.Err != nil {
		n.Text += ": " + o.Err.Error()
	}
	list := append(slices.Clone(s.state.list), n)
	if len(list) > max {
		list = list[len(list)-max:]
	}
	s.state = State{list: list}
	return s
}

// Dismiss drops every notice; the frame calls it on the next key press.
func (s Store) Dismiss() Store { return Store{} }
