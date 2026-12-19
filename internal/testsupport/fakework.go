package testsupport

import (
	"testing"
	"time"

	"github.com/eleonorayaya/utena/internal/bd"
	"github.com/eleonorayaya/utena/internal/work"
)

type FakeWork struct {
	BD     *bd.FakeRunner
	Client *work.Client
}

func NewFakeWork(t testing.TB) *FakeWork {
	t.Helper()
	runner := bd.NewFakeRunner(t)
	runner.Reply("[]", "", 0)
	return &FakeWork{BD: runner, Client: work.NewClient(runner, 30*time.Second).WithGoalIDs(fakeGoalIDs())}
}
