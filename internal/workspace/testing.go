package workspace

import (
	"context"
	"errors"
	"slices"
	"sync"
)

const (
	CheckoutScript = checkoutScript
	RegisterScript = registerScript
	EndScript      = endScript
	ClaimScript    = claimScript
	CountScript    = countScript
	FromScript     = fromScript
	ForgetScript   = deleteOpenCodeScript
)

func FixedSuffix(suffix string) func() string {
	return func() string { return suffix }
}

type FakeFiles struct {
	mu      sync.Mutex
	calls   []string
	removed []bool

	Dir        string
	Entries    []string
	Contents   map[string]string
	MkdirErr   error
	ReadDirErr error
	ReadErr    error
	RemoveErr  error
}

var _ Files = (*FakeFiles)(nil)

func (f *FakeFiles) stage() string {
	if f.Dir == "" {
		return "/stage/ws-cp"
	}
	return f.Dir
}

func (f *FakeFiles) record(call string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, call)
}

func (f *FakeFiles) Calls() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.calls)
}

func (f *FakeFiles) RemovedWithLiveContext() []bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.removed)
}

func (f *FakeFiles) MkdirTemp(_ context.Context, pattern string) (string, error) {
	f.record("mkdirtemp " + pattern)
	if f.MkdirErr != nil {
		return "", f.MkdirErr
	}
	return f.stage(), nil
}

func (f *FakeFiles) ReadDir(_ context.Context, dir string) ([]string, error) {
	f.record("readdir " + dir)
	if f.ReadDirErr != nil {
		return nil, f.ReadDirErr
	}
	return slices.Clone(f.Entries), nil
}

func (f *FakeFiles) SetContent(path, text string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.Contents == nil {
		f.Contents = map[string]string{}
	}
	f.Contents[path] = text
}

func (f *FakeFiles) ReadFile(_ context.Context, path string) (string, error) {
	f.record("readfile " + path)
	if f.ReadErr != nil {
		return "", f.ReadErr
	}
	f.mu.Lock()
	text, ok := f.Contents[path]
	f.mu.Unlock()
	if !ok {
		return "", errors.New("no such file: " + path)
	}
	return text, nil
}

func (f *FakeFiles) RemoveAll(ctx context.Context, path string) error {
	f.record("removeall " + path)
	f.mu.Lock()
	f.removed = append(f.removed, !errors.Is(ctx.Err(), context.Canceled))
	f.mu.Unlock()
	return f.RemoveErr
}
