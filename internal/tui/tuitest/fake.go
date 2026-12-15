package tuitest

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"

	"github.com/eleonorayaya/utena/internal/api"
)

// FakeClient is a data.Client the test controls: it answers from fields, records every call, and can hold an
// answer until the test releases it.
type FakeClient struct {
	mu sync.Mutex
	// Work is what List answers; ListErr makes it fail. Principal is who Me answers; "owner" when empty.
	Work      api.WorkListResponse
	ListErr   error
	Principal string
	// Shows are the answers of Show by id.
	Shows map[string]api.WorkShowResponse
	// ApproveErr makes Approve fail. When nil, Approve takes the task off the approval list, as the server would.
	ApproveErr error
	// Hold, when set, blocks Approve until it is closed or receives.
	Hold  chan struct{}
	calls []string
}

// Calls are the calls made so far, in order: "me", "list", "show ID", "approve ID".
func (f *FakeClient) Calls() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.calls)
}

func (f *FakeClient) record(s string) {
	f.mu.Lock()
	f.calls = append(f.calls, s)
	f.mu.Unlock()
}

func (f *FakeClient) List(context.Context) (api.WorkListResponse, error) {
	f.record("list")
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.ListErr != nil {
		return api.WorkListResponse{}, f.ListErr
	}
	out := f.Work
	out.Items = slices.Clone(out.Items)
	return out, nil
}

func (f *FakeClient) Me(context.Context) (string, error) {
	f.record("me")
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.Principal != "" {
		return f.Principal, nil
	}
	return "owner", nil
}

func (f *FakeClient) Show(_ context.Context, id string) (api.WorkShowResponse, error) {
	f.record("show " + id)
	f.mu.Lock()
	defer f.mu.Unlock()
	s, ok := f.Shows[id]
	if !ok {
		return s, errors.New("no such item")
	}
	return s, nil
}

func (f *FakeClient) Approve(_ context.Context, id, _ string) error {
	f.record("approve " + id)
	if f.Hold != nil {
		<-f.Hold
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.ApproveErr != nil {
		return f.ApproveErr
	}
	items := slices.Clone(f.Work.Items)
	for i := range items {
		if items[i].ID == id {
			items[i].Status = "closed"
		}
	}
	f.Work.Items = items
	return nil
}

// SetListErr makes List fail, or work again with nil.
func (f *FakeClient) SetListErr(err error) {
	f.mu.Lock()
	f.ListErr = err
	f.mu.Unlock()
}

// SetList replaces what List answers.
func (f *FakeClient) SetList(l api.WorkListResponse) {
	f.mu.Lock()
	f.Work = l
	f.mu.Unlock()
}

// Approvals is a work list with n tasks waiting for the person's approval (approver owner), ut-1 to ut-n.
func Approvals(n int) api.WorkListResponse {
	var l api.WorkListResponse
	for i := 1; i <= n; i++ {
		it := api.WorkItem{ID: fmt.Sprintf("ut-%d", i), Type: "task", Status: "in_progress", Title: fmt.Sprintf("Task %d", i), Done: true, Approver: "owner"}
		l.Items = append(l.Items, it)
	}
	return l
}
