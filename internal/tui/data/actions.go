package data

import (
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/eleonorayaya/utena/internal/api"
)

// Action is a change a page asks of the store. Actions are plain values, so a test can send one with no page.
type Action interface{ action() }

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

// Send is the command a page returns to ask the store for a change.
func Send(a Action) tea.Cmd { return func() tea.Msg { return a } }

// Result is a message that comes back from the server. The frame hands each one to the current page as a
// ChangedMsg after the store has applied it.
type Result interface{ result() }

// Snapshot is the answer to a refresh. ReqID orders snapshots: an older one than the one applied is dropped.
type Snapshot struct {
	ReqID uint64
	List  api.WorkListResponse
	At    time.Time
}

// MeKnown is the answer to the question of who the caller is, asked once at the start (again on a poll only
// while it is still unknown).
type MeKnown struct {
	Principal string
	Err       error
	At        time.Time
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
}

// ActionFailed is the server's answer to an action: refused or unreachable.
type ActionFailed struct {
	Action Action
	ReqID  uint64
	Err    error
}

func (MeKnown) result()       {}
func (Snapshot) result()      {}
func (RefreshFailed) result() {}
func (DetailLoaded) result()  {}
func (Applied) result()       {}
func (ActionFailed) result()  {}

// ChangedMsg tells the current page that a result changed the state, so it can react once: clamp a cursor,
// close a compose box, show an error.
type ChangedMsg struct{ Cause Result }

// PollMsg is the tick of the poll.
type PollMsg struct{}
