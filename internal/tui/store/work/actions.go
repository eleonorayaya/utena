package work

import (
	"time"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/tui/store"
)

// Msg is every message of this store. The frame routes a message to the store whose Msg it implements.
type Msg interface{ workMsg() }

// Action is a change a page asks of the store. Actions are plain values, so a test can send one with no page.
type Action interface {
	Msg
	action()
}

// Refresh reads the work list again.
type Refresh struct{}

// Load reads one item with its tasks.
type Load struct{ ID string }

// Approve approves a task. The task stays as the server last had it, drawn as in flight, until the server
// answers; then the list is read again.
type Approve struct {
	ID   string
	Text string
}

func (Refresh) action() {}
func (Load) action()    {}
func (Approve) action() {}

// Verb is what an in-flight action is drawn as: "approving".
func Verb(a Action) string {
	if _, ok := a.(Approve); ok {
		return "approving"
	}
	return ""
}

// Target is the item an action is about; "" for an action about none.
func Target(a Action) string {
	switch a := a.(type) {
	case Approve:
		return a.ID
	case Load:
		return a.ID
	}
	return ""
}

// MeKnown is the answer to the question of who the caller is, asked once at the start (again on a poll only
// while it is still unknown).
type MeKnown struct {
	Principal string
	Err       error
	At        time.Time
}

// Snapshot is the answer to a refresh. ReqID orders snapshots: an older one than the one applied is dropped.
type Snapshot struct {
	ReqID uint64
	List  api.WorkListResponse
	At    time.Time
}

// RefreshFailed is a refresh the server did not answer.
type RefreshFailed struct {
	ReqID uint64
	Err   error
	At    time.Time
}

// DetailLoaded is the answer to a Load.
type DetailLoaded struct {
	ID   string
	Show api.WorkShowResponse
	Err  error
	At   time.Time
}

// Applied is the server's answer to an action: done.
type Applied struct {
	Action Action
	ReqID  uint64
	At     time.Time
}

// Failed is the server's answer to an action: refused or unreachable, or refused here because the item already
// has an action in flight (ErrBusy).
type Failed struct {
	Action Action
	ReqID  uint64
	Err    error
	At     time.Time
}

// PollMsg is the tick of this store's poll.
type PollMsg struct{}

func (Refresh) workMsg()       {}
func (Load) workMsg()          {}
func (Approve) workMsg()       {}
func (MeKnown) workMsg()       {}
func (Snapshot) workMsg()      {}
func (RefreshFailed) workMsg() {}
func (DetailLoaded) workMsg()  {}
func (Applied) workMsg()       {}
func (Failed) workMsg()        {}
func (PollMsg) workMsg()       {}

// Outcome reports the refresh to the status store.
func (m Snapshot) Outcome() store.Outcome {
	return store.Outcome{Source: "work", At: m.At, Refresh: true}
}

// Outcome reports the failed refresh to the status store.
func (m RefreshFailed) Outcome() store.Outcome {
	return store.Outcome{Source: "work", At: m.At, Err: m.Err, Refresh: true}
}

// Outcome reports the result for the notices store.
func (m Applied) Outcome() store.Outcome {
	return store.Outcome{Source: "work", At: m.At, Text: "Approved " + Target(m.Action)}
}

// Outcome reports the failure, with the action to try again, for the notices store.
func (m Failed) Outcome() store.Outcome {
	return store.Outcome{Source: "work", At: m.At, Err: m.Err, Text: "Could not approve " + Target(m.Action), Retry: m.Action}
}
