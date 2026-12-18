package grant

import (
	"context"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/eleonorayaya/utena/internal/model"
)

var _ Grants = (*FakeStore)(nil)

type FakeStore struct {
	mu       sync.Mutex
	rows     []model.Grant
	projects []string
	now      time.Time
	calls    []string
	fail     error
}

func NewFakeStore() *FakeStore { return &FakeStore{now: time.Unix(0, 0).UTC()} }

func (f *FakeStore) Fail(err error) { f.mu.Lock(); f.fail = err; f.mu.Unlock() }

func (f *FakeStore) Calls() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.calls...)
}

func (f *FakeStore) AddProject(name string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !slices.Contains(f.projects, name) {
		f.projects = append(f.projects, name)
	}
}

func (f *FakeStore) enter(call string) error {
	f.calls = append(f.calls, call)
	return f.fail
}

func (f *FakeStore) addRoot(g model.Grant) bool {
	g.Parent = nil
	if slices.ContainsFunc(f.rows, func(r model.Grant) bool {
		return r.Parent == nil && r.Principal == g.Principal && r.Resource == g.Resource && r.Scope == g.Scope && r.Action == g.Action
	}) {
		return false
	}
	if g.ID == "" {
		g.ID = model.NewID()
	}
	if g.CreatedAt.IsZero() {
		f.now = f.now.Add(time.Second)
		g.CreatedAt = f.now
	}
	f.rows = append(f.rows, g)
	return true
}

func (f *FakeStore) AddRoot(_ context.Context, g model.Grant) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.enter("addroot"); err != nil {
		return false, err
	}
	return f.addRoot(g), nil
}

func (f *FakeStore) WorkCreated(_ context.Context, creator, id, approver string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.enter("workcreated"); err != nil {
		return err
	}
	for _, g := range workCreatedRights(creator, id, approver).rows {
		f.addRoot(g)
	}
	return nil
}

func (f *FakeStore) SetWorker(_ context.Context, w Worker) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.enter("setworker"); err != nil {
		return err
	}
	drop := func(scope, action string, keep ...string) {
		f.rows = slices.DeleteFunc(f.rows, func(g model.Grant) bool {
			if g.Resource != resourceWork || g.Scope != scope || g.Action != action || g.Source != model.GrantEvent {
				return false
			}
			for _, k := range keep {
				if grantable(k) && g.Principal == k {
					return false
				}
			}
			return true
		})
	}
	drop(w.ID, "work", w.Assignee)
	if w.Goal {
		drop(w.ID+".*", "work", w.Assignee)
		drop(w.ID+".*", "create", w.Assignee, w.Creator)
	}
	for _, g := range workerRows(w) {
		f.addRoot(g)
	}
	return nil
}

func (f *FakeStore) HandedOver(_ context.Context) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.enter("handedover"); err != nil {
		return "", err
	}
	var people []string
	for _, g := range f.rows {
		if g.Source == model.GrantPerson {
			people = append(people, g.Principal)
		}
	}
	if len(people) == 0 {
		return "", nil
	}
	return slices.Min(people), nil
}

func (f *FakeStore) Projects(_ context.Context) ([]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.enter("projects"); err != nil {
		return nil, err
	}
	return slices.Sorted(slices.Values(f.projects)), nil
}

func (f *FakeStore) Holds(_ context.Context, principal, resource, action string, t Target) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.enter("holds"); err != nil {
		return false, err
	}
	scopes := t.scopes()
	return slices.ContainsFunc(f.rows, func(g model.Grant) bool {
		return g.Principal == principal && g.Resource == resource && g.Action == action && slices.Contains(scopes, g.Scope)
	}), nil
}

func (f *FakeStore) StarScopes(_ context.Context, principal, resource, action string) ([]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.enter("starscopes"); err != nil {
		return nil, err
	}
	var out []string
	for _, g := range f.rows {
		if g.Principal == principal && g.Resource == resource && g.Action == action && strings.HasSuffix(g.Scope, starSuffix) {
			out = append(out, g.Scope)
		}
	}
	return out, nil
}
