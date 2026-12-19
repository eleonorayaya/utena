package tuitest

import (
	"context"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/eleonorayaya/utena/internal/api"
)

// FakeArtifacts is an artifacts.Client the test controls: it answers from the versions it was given and records
// every call.
type FakeArtifacts struct {
	mu    sync.Mutex
	items map[string][]Version
	calls []string
	// ListErr makes List fail.
	ListErr error
}

// Version is one version of an artifact: its name and its bytes, and optionally its content type and time.
type Version struct {
	Name        string
	Body        string
	ContentType string
	At          time.Time
}

// NewFakeArtifacts holds the versions of each item's artifacts, oldest first.
func NewFakeArtifacts(items map[string][]Version) *FakeArtifacts { return &FakeArtifacts{items: items} }

// Calls are the calls made so far: "list ITEM", "versions ITEM NAME", "read ITEM NAME VERSION".
func (f *FakeArtifacts) Calls() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.calls)
}

func (f *FakeArtifacts) versions(item, name string) []api.Artifact {
	var out []api.Artifact
	for _, v := range f.items[item] {
		if v.Name == name {
			out = append(out, api.Artifact{Item: item, Name: name, Version: len(out) + 1, Size: int64(len(v.Body)), ContentType: v.ContentType, CreatedAt: v.At})
		}
	}
	return out
}

func (f *FakeArtifacts) List(_ context.Context, item string) ([]api.Artifact, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, "list "+item)
	if f.ListErr != nil {
		return nil, f.ListErr
	}
	var out []api.Artifact
	seen := map[string]bool{}
	for _, v := range f.items[item] {
		if seen[v.Name] {
			continue
		}
		seen[v.Name] = true
		vs := f.versions(item, v.Name)
		latest := vs[len(vs)-1]
		n := len(vs)
		latest.Versions = &n
		out = append(out, latest)
	}
	return out, nil
}

func (f *FakeArtifacts) Versions(_ context.Context, item, name string) ([]api.Artifact, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, "versions "+item+" "+name)
	return f.versions(item, name), nil
}

func (f *FakeArtifacts) Read(_ context.Context, item, name string, version int) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, fmt.Sprintf("read %s %s %d", item, name, version))
	n := 0
	for _, v := range f.items[item] {
		if v.Name == name {
			if n++; n == version {
				return []byte(v.Body), nil
			}
		}
	}
	return nil, fmt.Errorf("no version %d of %s", version, name)
}
