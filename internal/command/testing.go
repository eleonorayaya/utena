package command

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
)

var _ Runner = (*FakeRunner)(nil)

type FakeRule struct {
	Name   string
	Args   []string
	Result Result
	Err    error
}

type FakeRunner struct {
	t     testing.TB
	mu    sync.Mutex
	rules []FakeRule
	calls []Cmd
}

func NewFakeRunner(t testing.TB, rules ...FakeRule) *FakeRunner {
	return &FakeRunner{t: t, rules: rules}
}

func (f *FakeRunner) On(rule FakeRule) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.rules = append(f.rules, rule)
}

func (f *FakeRunner) Calls() []Cmd {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.calls)
}

func (f *FakeRunner) Run(_ context.Context, cmd Cmd) (Result, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, cmd)
	for _, rule := range f.rules {
		if rule.Name != cmd.Name || !slices.Equal(rule.Args, cmd.Args) {
			continue
		}
		if rule.Err != nil {
			return rule.Result, rule.Err
		}
		if rule.Result.ExitCode != 0 {
			return rule.Result, newExitError(cmd.Name, rule.Result)
		}
		return rule.Result, nil
	}
	f.t.Helper()
	command := strings.Join(append([]string{cmd.Name}, cmd.Args...), " ")
	f.t.Errorf("fake runner: no rule matches %q", command)
	return Result{}, fmt.Errorf("fake runner: no rule matches %q", command)
}
