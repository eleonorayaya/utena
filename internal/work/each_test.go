package work_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/apperror"
	"github.com/eleonorayaya/utena/internal/work"
)

func TestEach_RunsEveryIndexOnceAndAtMostFourAtATime(t *testing.T) {
	t.Parallel()
	var running, most atomic.Int32
	var mu sync.Mutex
	seen := map[int]int{}
	gate := make(chan struct{})
	var open sync.Once

	err := work.Each(context.Background(), 20, func(_ context.Context, i int) error {
		now := running.Add(1)
		for {
			old := most.Load()
			if now <= old || most.CompareAndSwap(old, now) {
				break
			}
		}
		if now == 4 {
			open.Do(func() { close(gate) })
		}
		select {
		case <-gate:
		case <-time.After(10 * time.Second):
			return errors.New("four calls never ran at once")
		}
		running.Add(-1)
		mu.Lock()
		seen[i]++
		mu.Unlock()
		return nil
	})

	require.NoError(t, err)
	assert.Len(t, seen, 20)
	for i, n := range seen {
		assert.Equal(t, 1, n, i)
	}
	assert.Equal(t, int32(4), most.Load())
}

func TestEach_APanicInACallIsAnErrorAndCancelsTheOthers(t *testing.T) {
	t.Parallel()
	var started atomic.Int32

	err := work.Each(context.Background(), 40, func(ctx context.Context, i int) error {
		started.Add(1)
		if i == 0 {
			panic("boom")
		}
		<-ctx.Done()
		return ctx.Err()
	})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "panic: boom")
	assert.Less(t, started.Load(), int32(40))
}

func TestGuard_ThePanicErrorHasNoStackButKeepsItForTheLog(t *testing.T) {
	t.Parallel()
	err := work.Guard(func() error { panic("boom") })

	var panicErr *work.PanicError
	require.ErrorAs(t, err, &panicErr)
	assert.Equal(t, "panic: boom", err.Error())
	assert.Contains(t, panicErr.Stack, "goroutine")
}

func TestAppError_APanicIsInternalAndTheClientSeesNoStackWhileTheLogHasIt(t *testing.T) {
	t.Parallel()
	err := work.AppError(work.Guard(func() error { panic("boom") }))
	var logs bytes.Buffer
	rec := httptest.NewRecorder()

	apperror.Render(context.Background(), slog.New(slog.NewTextHandler(&logs, nil)), rec, err)

	assert.Equal(t, http.StatusInternalServerError, rec.Code)
	assert.NotContains(t, rec.Body.String(), "goroutine")
	assert.NotContains(t, rec.Body.String(), ".go:")
	assert.NotContains(t, rec.Body.String(), "boom")
	assert.Contains(t, logs.String(), "goroutine")
	assert.Equal(t, "panic", work.Message(err))
}

func TestGuard_TurnsAPanicIntoAnErrorAndPassesAnErrorThrough(t *testing.T) {
	t.Parallel()
	boom := errors.New("boom")

	assert.ErrorIs(t, work.Guard(func() error { return boom }), boom)
	assert.NoError(t, work.Guard(func() error { return nil }))
	err := work.Guard(func() error { panic("boom") })
	require.Error(t, err)
	assert.Contains(t, err.Error(), "panic: boom")
}

func TestEach_TheFirstErrorCancelsTheRestAndIsReturned(t *testing.T) {
	t.Parallel()
	boom := errors.New("boom")
	var started atomic.Int32

	err := work.Each(context.Background(), 40, func(ctx context.Context, i int) error {
		started.Add(1)
		if i == 0 {
			return boom
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(10 * time.Second):
			return nil
		}
	})

	assert.ErrorIs(t, err, boom)
	assert.Less(t, started.Load(), int32(40))
}

func TestEach_ACancelledParentStopsItAndReturnsItsError(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(context.Background())
	var calls atomic.Int32

	err := work.Each(ctx, 10, func(ctx context.Context, _ int) error {
		if calls.Add(1) == 1 {
			cancel()
		}
		<-ctx.Done()
		return ctx.Err()
	})

	assert.ErrorIs(t, err, context.Canceled)
}

func TestEach_NothingToDoIsNoError(t *testing.T) {
	t.Parallel()
	assert.NoError(t, work.Each(context.Background(), 0, func(context.Context, int) error { return errors.New("never") }))
}
