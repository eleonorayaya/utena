// Package toasts is the store of toasts: what to tell the person, a result ("Approved ut-1") or an error with the
// action to try again. It is a data type of its own, filled from the outcomes the other stores report, and calls
// no server.
package toasts

import (
	"slices"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/eleonorayaya/utena/internal/tui/store"
)

const max = 20

// Toast is one thing to tell.
type Toast struct {
	Text string
	// Err is why it failed; nil for a result.
	Err error
	// Retry is the action to send again after a failure.
	Retry tea.Msg
	At    time.Time
}

// State is what pages read: the last few toasts, oldest first.
type State struct{ list []Toast }

// List are the toasts to show.
func (s State) List() []Toast { return s.list }

// Last is the newest toast.
func (s State) Last() (Toast, bool) {
	if len(s.list) == 0 {
		return Toast{}, false
	}
	return s.list[len(s.list)-1], true
}

// Store holds the State.
type Store struct{ state State }

// New is an empty store.
func New() Store { return Store{} }

// State is what pages read.
func (s Store) State() State { return s.state }

// Update turns an outcome that has something to say into a toast.
func (s Store) Update(ev store.Event) Store {
	o := ev.Outcome()
	if o.Text == "" {
		return s
	}
	n := Toast{Text: o.Text, Err: o.Err, Retry: o.Retry, At: o.At}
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

// Dismiss drops every toast; the frame calls it on the next key press.
func (s Store) Dismiss() Store { return Store{} }
