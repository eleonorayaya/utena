package rex

import (
	"context"
	"slices"
	"sync"
)

type FakeClient struct {
	PaneResult    Pane
	PaneErr       error
	BlockList     []Block
	BlocksErr     error
	Records       map[string][]Record
	LaterRecords  map[string][]Record
	StatusErr     map[string]error
	Resume        map[string][]ResumeRecord
	ResumeErr     map[string]error
	WatchErr      error
	Events        []Event
	SendKeyEvents []Event
	SendErr       error
	SendKeyErr    error

	mu      sync.Mutex
	calls   []string
	statusN map[string]int
	stream  chan Event
}

var _ Client = (*FakeClient)(nil)

func (f *FakeClient) Calls() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.calls)
}

func (f *FakeClient) Pane(_ context.Context, t Target) (Pane, error) {
	f.record("pane " + t.Block)
	return f.PaneResult, f.PaneErr
}

func (f *FakeClient) Blocks(_ context.Context, t Target) ([]Block, error) {
	f.record("blocks " + t.Session)
	return f.BlockList, f.BlocksErr
}

func (f *FakeClient) ProgramStatus(_ context.Context, t Target) ([]Record, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, "program_status "+t.Block)
	if err := f.StatusErr[t.Block]; err != nil {
		return nil, err
	}
	if f.statusN == nil {
		f.statusN = map[string]int{}
	}
	f.statusN[t.Block]++
	if later, ok := f.LaterRecords[t.Block]; ok && f.statusN[t.Block] > 1 {
		return later, nil
	}
	return f.Records[t.Block], nil
}

func (f *FakeClient) ResumeRecords(_ context.Context, t Target) ([]ResumeRecord, error) {
	f.record("program_resume_records " + t.Block)
	if err := f.ResumeErr[t.Block]; err != nil {
		return nil, err
	}
	return f.Resume[t.Block], nil
}

func (f *FakeClient) Watch(_ context.Context, t Target) (<-chan Event, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, "watch "+t.Session)
	if f.WatchErr != nil {
		return nil, f.WatchErr
	}
	f.stream = make(chan Event, len(f.Events)+len(f.SendKeyEvents))
	for _, ev := range f.Events {
		f.stream <- ev
	}
	return f.stream, nil
}

func (f *FakeClient) Send(_ context.Context, t Target, text string) error {
	f.record("send " + t.Block + " " + text)
	return f.SendErr
}

func (f *FakeClient) SendKey(_ context.Context, t Target, key string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, "send_key "+t.Block+" "+key)
	if f.SendKeyErr != nil {
		return f.SendKeyErr
	}
	if f.stream != nil {
		for _, ev := range f.SendKeyEvents {
			f.stream <- ev
		}
	}
	return nil
}

func (f *FakeClient) record(call string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, call)
}
