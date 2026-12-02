package rex

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
)

type FakeRunner struct {
	mu       sync.Mutex
	calls    [][]string
	ctxErrs  []error
	OnRun    func(args []string) ([]byte, error)
	Proc     *FakeProcess
	StartErr error
}

var _ Runner = (*FakeRunner)(nil)

func (f *FakeRunner) record(args []string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, append([]string(nil), args...))
}

func (f *FakeRunner) Calls() [][]string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([][]string(nil), f.calls...)
}

func (f *FakeRunner) ContextErrs() []error {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]error(nil), f.ctxErrs...)
}

func (f *FakeRunner) Run(ctx context.Context, args []string) ([]byte, error) {
	f.record(args)
	f.mu.Lock()
	f.ctxErrs = append(f.ctxErrs, ctx.Err())
	f.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if f.OnRun == nil {
		return nil, nil
	}
	return f.OnRun(args)
}

func (f *FakeRunner) Start(_ context.Context, args []string) (Process, error) {
	f.record(args)
	if f.StartErr != nil {
		return nil, f.StartErr
	}
	return f.Proc, nil
}

type FakeProcess struct {
	pid    int
	lines  *queue
	mu     sync.Mutex
	closed bool
}

var _ Process = (*FakeProcess)(nil)

func NewFakeProcess(pid int) *FakeProcess {
	return &FakeProcess{pid: pid, lines: newQueue()}
}

func (p *FakeProcess) Push(lines ...[]byte) {
	for _, line := range lines {
		p.lines.push(line)
	}
}

func (p *FakeProcess) End(err error) {
	p.lines.end(err)
}

func (p *FakeProcess) Consumed() int {
	return p.lines.consumed()
}

func (p *FakeProcess) Closed() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.closed
}

func (p *FakeProcess) PID() int {
	return p.pid
}

func (p *FakeProcess) Next(ctx context.Context) ([]byte, error) {
	return p.lines.next(ctx)
}

func (p *FakeProcess) Discard() {
	p.lines.clear()
}

func (p *FakeProcess) Close() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.closed = true
}

func Fixture(t testing.TB, name string) []byte {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("locate fixtures")
	}
	data, err := os.ReadFile(filepath.Join(filepath.Dir(file), "testdata", name+".json"))
	if err != nil {
		t.Fatalf("read fixture %s: %v", name, err)
	}
	for len(data) > 0 && (data[len(data)-1] == '\n' || data[len(data)-1] == '\r') {
		data = data[:len(data)-1]
	}
	return data
}
