package artifact

import (
	"bytes"
	"context"
	"io"
	"sync"
)

var _ Objects = (*FakeObjects)(nil)

type FakeObjects struct {
	mu       sync.Mutex
	objects  map[string][]byte
	types    map[string]string
	calls    []string
	failPut  error
	failGet  error
	failDel  error
	failPing error
}

func NewFakeObjects() *FakeObjects {
	return &FakeObjects{objects: map[string][]byte{}, types: map[string]string{}}
}

func (f *FakeObjects) record(call string) {
	f.calls = append(f.calls, call)
}

func (f *FakeObjects) FailPut(err error)    { f.mu.Lock(); f.failPut = err; f.mu.Unlock() }
func (f *FakeObjects) FailGet(err error)    { f.mu.Lock(); f.failGet = err; f.mu.Unlock() }
func (f *FakeObjects) FailDelete(err error) { f.mu.Lock(); f.failDel = err; f.mu.Unlock() }
func (f *FakeObjects) FailReady(err error)  { f.mu.Lock(); f.failPing = err; f.mu.Unlock() }

func (f *FakeObjects) Calls() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.calls...)
}

func (f *FakeObjects) Keys() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	keys := make([]string, 0, len(f.objects))
	for k := range f.objects {
		keys = append(keys, k)
	}
	return keys
}

func (f *FakeObjects) Object(key string) ([]byte, string, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	b, ok := f.objects[key]
	return b, f.types[key], ok
}

func (f *FakeObjects) Put(_ context.Context, key string, r io.Reader, _ int64, contentType string) error {
	data, err := io.ReadAll(r)
	f.mu.Lock()
	defer f.mu.Unlock()
	f.record("put " + key)
	if err != nil {
		return err
	}
	if f.failPut != nil {
		return f.failPut
	}
	f.objects[key] = data
	f.types[key] = contentType
	return nil
}

func (f *FakeObjects) Get(_ context.Context, key string) (io.ReadCloser, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.record("get " + key)
	if f.failGet != nil {
		return nil, f.failGet
	}
	data, ok := f.objects[key]
	if !ok {
		return nil, ErrNoObject
	}
	return io.NopCloser(bytes.NewReader(data)), nil
}

func (f *FakeObjects) Delete(_ context.Context, key string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.record("delete " + key)
	if f.failDel != nil {
		return f.failDel
	}
	delete(f.objects, key)
	delete(f.types, key)
	return nil
}

func (f *FakeObjects) Ready(context.Context) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.failPing
}
