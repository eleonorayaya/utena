// Package toasts is the store of toasts: what to tell the person, a result ("Approved ut-1") or an error. It is a
// data type of its own and calls no server. A component or a page dispatches a toast by returning a command that
// yields a Toast; the next key press clears them.
package toasts

import tea "charm.land/bubbletea/v2"

// Toast is one thing to tell, and the message that adds it to the store.
type Toast struct {
	Text string
	// Err is why something failed; nil for a result.
	Err error
}

// Store holds the toasts since the last key press, oldest first.
type Store struct{ list []Toast }

// Update adds a Toast and clears the store on a key press.
func (s Store) Update(msg tea.Msg) (Store, tea.Cmd) {
	switch msg := msg.(type) {
	case Toast:
		s.list = append(s.list[:len(s.list):len(s.list)], msg)
	case tea.KeyPressMsg:
		s.list = nil
	}
	return s, nil
}

// Last is the newest toast; false when there is none.
func (s Store) Last() (Toast, bool) {
	if len(s.list) == 0 {
		return Toast{}, false
	}
	return s.list[len(s.list)-1], true
}
