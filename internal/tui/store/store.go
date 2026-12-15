// Package store is what every store of the TUI shares: Remote values, the command that emits an action, and the
// Outcome a store reports of a server answer so that the status and notices stores can record it without
// reading any other store. The stores themselves are store/work, store/agents, store/status and store/notices;
// each owns one kind of data, and none imports another. This package imports nothing else from internal/tui.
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

// Outcome is what a server answer means for the person: when it came, whether it worked and, for a result
// worth telling, what to say. A refresh is quiet (Refresh): status records it, notices ignores it.
type Outcome struct {
	// Source names the store: "work", "agents".
	Source string
	At     time.Time
	Err    error
	// Text says what happened, "Approved ut-1"; for a failure what failed, "Could not approve ut-1".
	Text string
	// Retry is the action to send again after a failure.
	Retry tea.Msg
	// Refresh marks the outcome of a refresh.
	Refresh bool
}

// Event is a message of a store that reports an outcome: its Snapshot, RefreshFailed, Applied or Failed.
type Event interface{ Outcome() Outcome }
