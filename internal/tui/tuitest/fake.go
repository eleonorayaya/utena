package tuitest

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/tui/store/work"
)

// FakeWork is a work.Client the test controls: it answers from its fields and records every call.
type FakeWork struct {
	mu   sync.Mutex
	list api.WorkListResponse
	err  error
	// Principal is who Whoami answers; "owner" when empty.
	Principal string
	// ApproveErr makes Approve fail; when nil, Approve closes the item in the list, as the server would.
	ApproveErr error
	// SendBackErr makes SendBack fail.
	SendBackErr error
	// DoneErr makes Done fail; when nil, Done closes the item in the list.
	DoneErr error
	// EditErr makes Edit fail; when nil, Edit changes the item in the list.
	EditErr error
	// NewErr makes New fail; when nil, New adds a task ut-new with the title to the list.
	NewErr error
	// Hidden are items Show finds and List does not.
	Hidden []api.WorkItem
	calls  []string
}

// NewFakeWork answers List with l.
func NewFakeWork(l api.WorkListResponse) *FakeWork { return &FakeWork{list: l} }

// Calls are the calls made so far, in order: "whoami", "list", "approve ID", "sendback ID REASON", "done ID", "edit ID title=T description=D acceptance=A" (only the fields set), "new TITLE PARENT" (PARENT empty when the item has none).
func (f *FakeWork) Calls() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.calls)
}

func (f *FakeWork) List(context.Context) (api.WorkListResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, "list")
	return f.list, f.err
}

func (f *FakeWork) Show(_ context.Context, id string) (api.WorkItem, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, "show "+id)
	if i := slices.IndexFunc(f.Hidden, func(it api.WorkItem) bool { return it.ID == id }); i >= 0 {
		return f.Hidden[i], nil
	}
	return api.WorkItem{}, errors.New("not found")
}

// ListNow is the list List answers, without recording a call.
func (f *FakeWork) ListNow() api.WorkListResponse {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.list
}

func (f *FakeWork) Whoami(context.Context) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, "whoami")
	if f.Principal == "" {
		return "owner", nil
	}
	return f.Principal, nil
}

func (f *FakeWork) New(_ context.Context, req api.NewWorkRequest) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, "new "+req.Title+" "+req.Parent)
	if f.NewErr != nil {
		return "", f.NewErr
	}
	f.list.Items = append(slices.Clone(f.list.Items), api.WorkItem{ID: "ut-new", Type: "task", Title: req.Title, Status: "open", Parent: req.Parent})
	return "ut-new", nil
}

func (f *FakeWork) Edit(_ context.Context, e work.EditMsg) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	call := "edit " + e.ID
	for _, p := range []struct {
		name string
		v    *string
	}{{"title", e.Title}, {"description", e.Description}, {"acceptance", e.Acceptance}} {
		if p.v != nil {
			call += " " + p.name + "=" + *p.v
		}
	}
	f.calls = append(f.calls, call)
	if f.EditErr != nil {
		return f.EditErr
	}
	items := slices.Clone(f.list.Items)
	for i := range items {
		if items[i].ID != e.ID {
			continue
		}
		if e.Title != nil {
			items[i].Title = *e.Title
		}
		if e.Description != nil {
			items[i].Description = *e.Description
		}
		if e.Acceptance != nil {
			items[i].Acceptance = *e.Acceptance
		}
	}
	f.list.Items = items
	return nil
}

func (f *FakeWork) Approve(_ context.Context, id, _ string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, "approve "+id)
	if f.ApproveErr != nil {
		return f.ApproveErr
	}
	items := slices.Clone(f.list.Items)
	for i := range items {
		if items[i].ID == id {
			items[i].Status = "closed"
		}
	}
	f.list.Items = items
	return nil
}

func (f *FakeWork) SendBack(_ context.Context, id, reason string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, "sendback "+id+" "+reason)
	return f.SendBackErr
}

func (f *FakeWork) Done(_ context.Context, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, "done "+id)
	if f.DoneErr != nil {
		return f.DoneErr
	}
	items := slices.Clone(f.list.Items)
	for i := range items {
		if items[i].ID == id {
			items[i].Status = "closed"
		}
	}
	f.list.Items = items
	return nil
}

// Set makes List answer l, or fail with err when it is not nil.
func (f *FakeWork) Set(l api.WorkListResponse, err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.list, f.err = l, err
}

// Approvals is a work list with n tasks awaiting the approval of owner, ut-1 to ut-n.
func Approvals(n int) api.WorkListResponse {
	var l api.WorkListResponse
	for i := 1; i <= n; i++ {
		l.Items = append(l.Items, api.WorkItem{ID: fmt.Sprintf("ut-%d", i), Type: "task", Status: "in_progress", Done: true, Approver: "owner"})
	}
	return l
}
