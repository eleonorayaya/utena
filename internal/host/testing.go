package host

import (
	"context"
	"slices"
	"sync"
	"time"

	"github.com/eleonorayaya/utena/internal/model"
)

var _ Hosts = (*FakeStore)(nil)

type FakeStore struct {
	mu    sync.Mutex
	rows  []model.Host
	now   time.Time
	calls []string
	fail  error
}

func NewFakeStore() *FakeStore { return &FakeStore{now: time.Unix(0, 0).UTC()} }

func (f *FakeStore) Fail(err error) { f.mu.Lock(); f.fail = err; f.mu.Unlock() }

func (f *FakeStore) Calls() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.calls...)
}

func (f *FakeStore) enter(call string) error {
	f.calls = append(f.calls, call)
	return f.fail
}

func (f *FakeStore) find(name string) int {
	return slices.IndexFunc(f.rows, func(h model.Host) bool { return h.Name == name })
}

func (f *FakeStore) Create(_ context.Context, h *model.Host) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.enter("create"); err != nil {
		return err
	}
	if f.find(h.Name) >= 0 {
		return ErrExists
	}
	if h.ID == "" {
		h.ID = model.NewID()
	}
	f.now = f.now.Add(time.Second)
	h.CreatedAt, h.UpdatedAt = f.now, f.now
	f.rows = append(f.rows, *h)
	return nil
}

func (f *FakeStore) Get(_ context.Context, name string) (model.Host, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.enter("get"); err != nil {
		return model.Host{}, err
	}
	i := f.find(name)
	if i < 0 {
		return model.Host{}, ErrNotFound
	}
	return f.rows[i], nil
}

func (f *FakeStore) ByIDs(_ context.Context, ids []string) ([]model.Host, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.enter("byids"); err != nil {
		return nil, err
	}
	var out []model.Host
	for _, h := range f.rows {
		if slices.Contains(ids, h.ID) {
			out = append(out, h)
		}
	}
	return out, nil
}

func (f *FakeStore) List(_ context.Context) ([]model.Host, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.enter("list"); err != nil {
		return nil, err
	}
	return slices.Clone(f.rows), nil
}

func (f *FakeStore) Delete(_ context.Context, name string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.enter("delete"); err != nil {
		return err
	}
	i := f.find(name)
	if i < 0 {
		return ErrNotFound
	}
	f.rows = slices.Delete(f.rows, i, i+1)
	return nil
}
