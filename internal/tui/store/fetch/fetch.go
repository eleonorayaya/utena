// Package fetch is the state every store keeps of its reads from the server: why the last one failed, and when the
// last good one arrived.
package fetch

import (
	"context"
	"errors"
	"net"
	"syscall"
	"time"
)

// State is the outcome of a store's reads. The zero value is a store that has not read yet.
type State struct {
	err error
	at  time.Time
}

// Fail records a failed read; the time of the last good read stays.
func (s State) Fail(err error) State {
	s.err = err
	return s
}

// OK records a good read now and clears the error.
func (s State) OK() State { return State{at: time.Now()} }

// Err is why the last read failed; nil once one works.
func (s State) Err() error { return s.err }

// At is when the last good read arrived; zero before the first.
func (s State) At() time.Time { return s.at }

// Offline reports whether the last failure was not reaching the server: a network error, a timeout, a failed
// lookup or a refused connection. A reply from the server, even an error, is not offline.
func (s State) Offline() bool {
	var ne net.Error
	return errors.As(s.err, &ne) || errors.Is(s.err, context.DeadlineExceeded) || errors.Is(s.err, syscall.ECONNREFUSED)
}
