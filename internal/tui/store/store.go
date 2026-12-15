// Package store is what the stores of the TUI share: Remote, a value read from the server on demand. A store is
// one data type with everything about loading it: the data, whether it is loading, loaded or failed, when it was
// last refreshed, the last error, the actions in flight and its own server calls. Its API is plain methods that
// return the new store and the tea.Cmd that calls the server; each call answers with one message of its own, which
// the store's Update applies. The stores are store/work and store/toasts; none imports another. This package
// imports nothing else from internal/tui.
package store

import "time"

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
