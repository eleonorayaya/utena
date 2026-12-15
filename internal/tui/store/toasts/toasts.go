// Package toasts is the store of toasts: what to tell the person, a result ("Approved ut-1") or an error. It is a
// data type of its own and calls no server. A page or the frame dispatches a toast by returning a command that
// yields a Toast; the next key press dismisses them all.
package toasts

import (
	"slices"

	tea "charm.land/bubbletea/v2"
)

const max = 20

// Toast is one thing to tell, and the message that adds it.
type Toast struct {
	Text string
	// Err is why it failed; nil for a result. Its text is added to Text.
	Err error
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

// Update adds a Toast, and drops them all on a key press.
func (s Store) Update(msg tea.Msg) Store {
	switch msg := msg.(type) {
	case Toast:
		if msg.Err != nil {
			msg.Text += ": " + msg.Err.Error()
		}
		list := append(slices.Clone(s.state.list), msg)
		if len(list) > max {
			list = list[len(list)-max:]
		}
		s.state = State{list: list}
	case tea.KeyPressMsg:
		s.state = State{}
	}
	return s
}
