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

// Store holds the toasts shown: the newest since the last key press, and the failures right before it, so that
// several actions of one key press that fail are all listed.
type Store struct{ shown []Toast }

// Update shows a Toast in place of the one shown, or after it when both are failures, and clears them on a key
// press.
func (s Store) Update(msg tea.Msg) (Store, tea.Cmd) {
	switch msg := msg.(type) {
	case Toast:
		if n := len(s.shown); msg.Err != nil && n > 0 && s.shown[n-1].Err != nil {
			s.shown = append(s.shown[:n:n], msg)
		} else {
			s.shown = []Toast{msg}
		}
	case tea.KeyPressMsg:
		s = Store{}
	}
	return s, nil
}

// Toast is the newest toast shown; false when there is none.
func (s Store) Toast() (Toast, bool) {
	if len(s.shown) == 0 {
		return Toast{}, false
	}
	return s.shown[len(s.shown)-1], true
}

// All are the toasts shown, oldest first.
func (s Store) All() []Toast { return s.shown }
