// Package store is what every store of the TUI shares: Remote values, the command that emits an action, the Result
// marker, and the Outcome a store reports of an answer so that the toasts store can tell the person. A store is
// one data type with everything about loading it: the data, whether it is loading, loaded or failed, when it was
// last refreshed, the last error, the actions in flight and its own server calls. The stores are store/work and
// store/toasts; none imports another. This package imports nothing else from internal/tui.
package store

import (
	"time"

	tea "charm.land/bubbletea/v2"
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

// Emit is the command a page returns to hand an action to the store that owns it.
func Emit(msg tea.Msg) tea.Cmd { return func() tea.Msg { return msg } }

// Outcome is what an answer of the server means for the person, for the toasts store: when it came, whether it
// worked and what to say.
type Outcome struct {
	At  time.Time
	Err error
	// Text says what happened, "Approved ut-1"; for a failure what failed, "Could not approve ut-1".
	Text string
	// Retry is the action to send again after a failure.
	Retry tea.Msg
}

// Event is a message of a store that reports an outcome worth telling: its Applied or Failed.
type Event interface{ Outcome() Outcome }

// Result is a message that comes back from the server: a snapshot, a detail, the answer to an action. The frame
// gives each one to the current page after the store has applied it.
type Result interface{ Result() }
