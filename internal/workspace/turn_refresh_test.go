package workspace

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/eleonorayaya/utena/internal/rex"
)

func TestLeaseRefresh_OncePerPeriodWhateverThePollInterval(t *testing.T) {
	t.Parallel()
	runner := &rex.FakeRunner{OnRun: func([]string) ([]byte, error) { return nil, nil }}
	svc := NewService(rex.NewClient(runner), &FakeFiles{}, FixedSuffix("t0"), time.Second, nil, Local{})
	svc.StuckAfter = 10 * time.Minute
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	l := &lease{ws: "demo", name: "a1", id: "L1", touched: start}
	interval := pollInterval(svc.stuckAfter())

	// A run of polls over one hour, on a fake clock.
	for now := start.Add(interval); now.Sub(start) <= time.Hour; now = now.Add(interval) {
		l.refresh(context.Background(), svc, now)
	}

	assert.Equal(t, 12, len(runner.Calls()), "one refresh per five minutes, not one per poll")
}

func TestLeaseRefresh_SkipsAReleasedOrMissingLease(t *testing.T) {
	t.Parallel()
	runner := &rex.FakeRunner{OnRun: func([]string) ([]byte, error) { return nil, nil }}
	svc := NewService(rex.NewClient(runner), &FakeFiles{}, FixedSuffix("t0"), time.Second, nil, Local{})
	later := time.Now().Add(time.Hour)

	var none *lease
	none.refresh(context.Background(), svc, later)
	(&lease{released: true}).refresh(context.Background(), svc, later)

	assert.Empty(t, runner.Calls())
}
