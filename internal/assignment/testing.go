package assignment

import (
	"context"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/apperror"
	"github.com/eleonorayaya/utena/internal/model"
)

var _ Assignments = (*FakeStore)(nil)

type FakeStore struct {
	mu    sync.Mutex
	rows  []model.Assignment
	now   time.Time
	calls []string
	fail  error
}

func NewFakeStore() *FakeStore { return &FakeStore{now: time.Unix(0, 0).UTC()} }

func (f *FakeStore) Fail(err error) { f.mu.Lock(); f.fail = err; f.mu.Unlock() }

func (f *FakeStore) Len() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.rows)
}

func (f *FakeStore) Calls() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.calls...)
}

func (f *FakeStore) enter(call string) error {
	f.calls = append(f.calls, call)
	return f.fail
}

func (f *FakeStore) find(hostID, goal string) int {
	return slices.IndexFunc(f.rows, func(a model.Assignment) bool { return a.HostID == hostID && a.Goal == goal })
}

func (f *FakeStore) Assign(_ context.Context, a model.Assignment) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.enter("assign"); err != nil {
		return err
	}
	i := f.find(a.HostID, a.Goal)
	if i < 0 {
		f.now = f.now.Add(time.Second)
		if a.ID == "" {
			a.ID = model.NewID()
		}
		a.CreatedAt, a.UpdatedAt = f.now, f.now
		f.rows = append(f.rows, a)
		return nil
	}
	if f.rows[i].WorkspaceID != a.WorkspaceID {
		return &HeldError{WorkspaceID: f.rows[i].WorkspaceID}
	}
	f.rows[i].ProjectID = a.ProjectID
	return nil
}

func (f *FakeStore) Delete(_ context.Context, workspaceID, hostID, goal string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.enter("delete"); err != nil {
		return err
	}
	i := f.find(hostID, goal)
	if i < 0 || f.rows[i].WorkspaceID != workspaceID {
		return ErrNotFound
	}
	f.rows = slices.Delete(f.rows, i, i+1)
	return nil
}

func (f *FakeStore) ByWorkspace(_ context.Context, workspaceID string) ([]model.Assignment, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.enter("byworkspace"); err != nil {
		return nil, err
	}
	var out []model.Assignment
	for _, a := range f.rows {
		if a.WorkspaceID == workspaceID {
			out = append(out, a)
		}
	}
	return out, nil
}

func (f *FakeStore) Holder(_ context.Context, hostID, goal string) (model.Assignment, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.enter("holder"); err != nil {
		return model.Assignment{}, err
	}
	i := f.find(hostID, goal)
	if i < 0 {
		return model.Assignment{}, ErrNotFound
	}
	return f.rows[i], nil
}

func (f *FakeStore) SetProject(_ context.Context, hostID, goal, projectID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.enter("setproject"); err != nil {
		return err
	}
	if i := f.find(hostID, goal); i >= 0 {
		f.rows[i].ProjectID = projectID
	}
	return nil
}

func (f *FakeStore) ByGoal(_ context.Context, goal string) (model.Assignment, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.enter("bygoal"); err != nil {
		return model.Assignment{}, err
	}
	for _, a := range f.rows {
		if a.Goal == goal {
			return a, nil
		}
	}
	return model.Assignment{}, ErrNotFound
}

func (f *FakeStore) SetProjectOfGoal(_ context.Context, goal, projectID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.enter("setprojectofgoal"); err != nil {
		return err
	}
	for i := range f.rows {
		if f.rows[i].Goal == goal {
			f.rows[i].ProjectID = projectID
		}
	}
	return nil
}

var (
	_ Projects = (*FakeProjects)(nil)
	_ People   = (*FakePeople)(nil)
)

type FakeProjects struct {
	mu    sync.Mutex
	rows  []model.Project
	calls []string
	fail  error
}

func NewFakeProjects() *FakeProjects { return &FakeProjects{} }

func (f *FakeProjects) Add(p model.Project) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if p.ID == "" {
		p.ID = model.NewID()
	}
	f.rows = append(f.rows, p)
}

func (f *FakeProjects) Fail(err error) { f.mu.Lock(); f.fail = err; f.mu.Unlock() }

func (f *FakeProjects) Calls() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.calls...)
}

func (f *FakeProjects) enter(call string) error {
	f.calls = append(f.calls, call)
	return f.fail
}

func (f *FakeProjects) Named(_ context.Context, name string) (model.Project, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.enter("named"); err != nil {
		return model.Project{}, err
	}
	if err := api.ValidateProjectName(name); err != nil {
		return model.Project{}, apperror.Wrap(apperror.Invalid, err.Error(), err)
	}
	for _, p := range f.rows {
		if p.Name == name {
			return p, nil
		}
	}
	return model.Project{}, apperror.New(apperror.NotFound, fmt.Sprintf("project %s is not known", name))
}

func (f *FakeProjects) ByIDs(_ context.Context, ids []string) (map[string]model.Project, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.enter("byids"); err != nil {
		return nil, err
	}
	out := map[string]model.Project{}
	for _, p := range f.rows {
		if slices.Contains(ids, p.ID) {
			out[p.ID] = p
		}
	}
	return out, nil
}

func (f *FakeProjects) Find(_ context.Context, h model.Host, name string) (model.Project, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.enter("find"); err != nil {
		return model.Project{}, err
	}
	if err := api.ValidateProjectName(name); err != nil {
		return model.Project{}, apperror.Wrap(apperror.Invalid, err.Error(), err)
	}
	for _, p := range f.rows {
		if p.HostID == h.ID && p.Name == name {
			return p, nil
		}
	}
	return model.Project{}, apperror.New(apperror.NotFound, fmt.Sprintf("project %s is not known on host %s", name, h.Name))
}

type FakePeople struct {
	mu    sync.Mutex
	names map[string]bool
	calls []string
	fail  error
}

func NewFakePeople() *FakePeople { return &FakePeople{names: map[string]bool{}} }

func (f *FakePeople) Fail(err error) { f.mu.Lock(); f.fail = err; f.mu.Unlock() }

func (f *FakePeople) Calls() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.calls...)
}

func (f *FakePeople) enter(call string) error {
	f.calls = append(f.calls, call)
	return f.fail
}

func (f *FakePeople) Seen(_ context.Context, name, _ string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.enter("seen"); err != nil {
		return err
	}
	f.names[name] = true
	return nil
}

func (f *FakePeople) Known(_ context.Context, name string) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.enter("known"); err != nil {
		return false, err
	}
	return f.names[name], nil
}
