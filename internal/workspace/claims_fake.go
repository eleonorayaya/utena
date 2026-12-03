package workspace

import (
	"context"
	"sync"
)

type FakeClaims struct {
	mu         sync.Mutex
	ops        []string
	GuardErr   error
	ReleaseErr error
	HandErr    error
	Held       map[string][]string
	Mark       string
	ClaimsErr  error
	OnHandBack func()
}

func (f *FakeClaims) record(op string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.ops = append(f.ops, op)
}

func (f *FakeClaims) Ops() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.ops...)
}

func (f *FakeClaims) AgentClaims(_ context.Context, ws string, _ []string) (map[string][]string, string, error) {
	f.record("claims " + ws)
	return f.Held, f.Mark, f.ClaimsErr
}

func (f *FakeClaims) Guard(_ context.Context, ws string) error {
	f.record("guard " + ws)
	return f.GuardErr
}

func (f *FakeClaims) ReleaseAgent(_ context.Context, ws, name string) error {
	f.record("release " + ws + " " + name)
	return f.ReleaseErr
}

func (f *FakeClaims) HandBack(_ context.Context, ws string) error {
	f.record("handback " + ws)
	if f.OnHandBack != nil {
		f.OnHandBack()
	}
	return f.HandErr
}
