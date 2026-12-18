package fetch

import (
	"context"
	"errors"
	"net"
	"syscall"
	"time"
)

type State struct {
	err error
	at  time.Time
}

func (s State) Fail(err error) State {
	s.err = err
	return s
}

func (s State) OK() State { return State{at: time.Now()} }

func (s State) Err() error { return s.err }

func (s State) At() time.Time { return s.at }

func (s State) Offline() bool {
	var ne net.Error
	return errors.As(s.err, &ne) || errors.Is(s.err, context.DeadlineExceeded) || errors.Is(s.err, syscall.ECONNREFUSED)
}
