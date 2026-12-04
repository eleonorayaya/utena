package work

import (
	"context"
	"fmt"
	"runtime/debug"
	"sync"
)

const sideBySide = 4

func Guard(fn func() error) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("a call that runs beside others panicked: %v\n%s", r, debug.Stack())
		}
	}()
	return fn()
}

func Each(ctx context.Context, n int, fn func(context.Context, int) error) error {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	slots := make(chan struct{}, sideBySide)
	var wg sync.WaitGroup
start:
	for i := range n {
		select {
		case slots <- struct{}{}:
		case <-ctx.Done():
			break start
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer func() { <-slots }()
			if err := Guard(func() error { return fn(ctx, i) }); err != nil {
				cancel(err)
			}
		}()
	}
	wg.Wait()
	return context.Cause(ctx)
}
