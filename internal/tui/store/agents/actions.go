package agents

import (
	"time"

	"github.com/eleonorayaya/utena/internal/tui/store"
)

// Msg is every message of this store.
type Msg interface{ agentsMsg() }

// Action is a change a page asks of the store.
type Action interface {
	Msg
	action()
}

// Refresh reads the agents again.
type Refresh struct{}

// Stop stops an agent. It can be started again, so it is not confirmed first.
type Stop struct{ Label string }

func (Refresh) action() {}
func (Stop) action()    {}

// Target is the agent an action is about; "" for an action about none.
func Target(a Action) string {
	if s, ok := a.(Stop); ok {
		return s.Label
	}
	return ""
}

// Verb is what an in-flight action is drawn as: "stopping".
func Verb(a Action) string {
	if _, ok := a.(Stop); ok {
		return "stopping"
	}
	return ""
}

// Snapshot is the answer to a refresh. ReqID orders snapshots: an older one than the one applied is dropped.
type Snapshot struct {
	ReqID uint64
	List  []Agent
	At    time.Time
}

// RefreshFailed is a refresh the server did not answer.
type RefreshFailed struct {
	ReqID uint64
	Err   error
	At    time.Time
}

// Applied is the server's answer to an action: done.
type Applied struct {
	Action Action
	ReqID  uint64
	At     time.Time
}

// Failed is the server's answer to an action: refused or unreachable, or refused here because the agent already
// has an action in flight (ErrBusy).
type Failed struct {
	Action Action
	ReqID  uint64
	Err    error
	At     time.Time
}

// PollMsg is the tick of this store's poll.
type PollMsg struct{}

func (Refresh) agentsMsg()       {}
func (Stop) agentsMsg()          {}
func (Snapshot) agentsMsg()      {}
func (RefreshFailed) agentsMsg() {}
func (Applied) agentsMsg()       {}
func (Failed) agentsMsg()        {}
func (PollMsg) agentsMsg()       {}

// Outcome reports the refresh to the status store.
func (m Snapshot) Outcome() store.Outcome {
	return store.Outcome{Source: "agents", At: m.At, Refresh: true}
}

// Outcome reports the failed refresh to the status store.
func (m RefreshFailed) Outcome() store.Outcome {
	return store.Outcome{Source: "agents", At: m.At, Err: m.Err, Refresh: true}
}

// Outcome reports the result for the notices store.
func (m Applied) Outcome() store.Outcome {
	return store.Outcome{Source: "agents", At: m.At, Text: "Stopped " + Target(m.Action)}
}

// Outcome reports the failure, with the action to try again, for the notices store.
func (m Failed) Outcome() store.Outcome {
	return store.Outcome{Source: "agents", At: m.At, Err: m.Err, Text: "Could not stop " + Target(m.Action), Retry: m.Action}
}
