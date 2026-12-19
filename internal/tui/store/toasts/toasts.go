// Package toasts is the store of toasts: what failed and why. It is a data type of its own and calls no server.
// A component or a page dispatches a toast by returning a command that yields a Toast; the frame runs Expiry for
// each new one, and they clear themselves when the newest one's time is up.
package toasts

import (
	"time"

	tea "charm.land/bubbletea/v2"
)

// Lifetime is how long a toast stays.
const Lifetime = 4 * time.Second

// Toast is one thing to tell, and the message that shows it.
type Toast struct {
	Text string
	// Err is why something failed.
	Err error
}

// Expired ends the toasts as of the one numbered seq, unless a newer one has come.
type Expired struct{ seq int }

// Store holds the toasts shown: the newest, and the failures right before it, so that several actions that fail
// together are all listed.
type Store struct {
	shown []Toast
	seq   int
}

// Update shows a Toast in place of the ones shown, or after them when both are failures, and clears them when the
// Expired of the newest arrives.
func (s Store) Update(msg tea.Msg) (Store, tea.Cmd) {
	switch msg := msg.(type) {
	case Toast:
		if n := len(s.shown); msg.Err != nil && n > 0 && s.shown[n-1].Err != nil {
			s.shown = append(s.shown[:n:n], msg)
		} else {
			s.shown = []Toast{msg}
		}
		s.seq++
	case Expired:
		if msg.seq == s.seq {
			s.shown = nil
		}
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

// Seq counts the toasts shown so far; the frame asks for Expiry when it changes.
func (s Store) Seq() int { return s.seq }

// Expiry is the command that yields Expired for the newest toast, after Lifetime.
func (s Store) Expiry() tea.Cmd {
	e := Expired{seq: s.seq}
	return tea.Tick(Lifetime, func(time.Time) tea.Msg { return e })
}
