// Package toasts is the store of toasts: what to tell the person, a result ("Approved ut-1") or an error. It is a
// data type of its own and calls no server. A component or a page dispatches a toast by returning a command that
// yields a Toast; the next key press clears it.
package toasts

import tea "charm.land/bubbletea/v2"

// Toast is one thing to tell, and the message that shows it.
type Toast struct {
	Text string
	// Err is why something failed; nil for a result.
	Err error
}

// Store holds the toast shown, if any: the newest since the last key press.
type Store struct {
	toast Toast
	shown bool
}

// Update shows a Toast in place of the one shown, and clears it on a key press.
func (s Store) Update(msg tea.Msg) (Store, tea.Cmd) {
	switch msg := msg.(type) {
	case Toast:
		s.toast, s.shown = msg, true
	case tea.KeyPressMsg:
		s = Store{}
	}
	return s, nil
}

// Toast is the toast shown; false when there is none.
func (s Store) Toast() (Toast, bool) { return s.toast, s.shown }
