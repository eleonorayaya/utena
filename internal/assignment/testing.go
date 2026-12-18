package assignment

import (
	"context"
	"slices"
	"sync"
	"time"

	"github.com/eleonorayaya/utena/internal/model"
)

var _ Assignments = (*FakeStore)(nil)

type FakeStore struct {
	mu   sync.Mutex
	rows []model.Assignment
	now  time.Time
}

func NewFakeStore() *FakeStore { return &FakeStore{now: time.Unix(0, 0).UTC()} }

func (f *FakeStore) find(hostID, goal string) int {
	return slices.IndexFunc(f.rows, func(a model.Assignment) bool { return a.HostID == hostID && a.Goal == goal })
}

func (f *FakeStore) Assign(_ context.Context, a model.Assignment) error {
	f.mu.Lock()
	defer f.mu.Unlock()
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
	i := f.find(hostID, goal)
	if i < 0 {
		return model.Assignment{}, ErrNotFound
	}
	return f.rows[i], nil
}

func (f *FakeStore) SetProject(_ context.Context, hostID, goal, projectID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if i := f.find(hostID, goal); i >= 0 {
		f.rows[i].ProjectID = projectID
	}
	return nil
}

func (f *FakeStore) ByGoal(_ context.Context, goal string) (model.Assignment, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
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
	for i := range f.rows {
		if f.rows[i].Goal == goal {
			f.rows[i].ProjectID = projectID
		}
	}
	return nil
}
