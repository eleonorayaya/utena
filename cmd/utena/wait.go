package main

import (
	"context"
	"fmt"
	"time"

	"github.com/eleonorayaya/utena/internal/rex"
)

func (a *app) wait(ctx context.Context, args []string) int {
	var t rex.Target
	fs := a.flags("wait", &t)
	blockFlags(fs, &t)
	limit := fs.Duration("for", 0, "give up after `DURATION`")
	asJSON := fs.Bool("json", false, "print the result as JSON")
	if code, ok := a.parse(fs, args); !ok {
		return code
	}
	if fs.NArg() > 0 {
		return a.usageError(fmt.Sprintf("unexpected argument %q", fs.Arg(0)))
	}
	if *limit < 0 {
		return a.usageError("--for must not be negative")
	}
	ctx, cancel := withLimit(ctx, *limit)
	defer cancel()

	pane, err := a.client.Pane(ctx, t)
	if err != nil {
		return a.fail(ctx, err)
	}
	t = paneTarget(t, pane)
	events, err := a.client.Watch(ctx, t)
	if err != nil {
		return a.fail(ctx, err)
	}
	records, err := a.client.ProgramStatus(ctx, t)
	if err != nil {
		return a.fail(ctx, err)
	}
	w := newWatch(a.client, t, pane)
	w.read(records)
	result, err := w.untilStopped(ctx, events)
	return a.report(ctx, result, err, *asJSON)
}

func withLimit(ctx context.Context, d time.Duration) (context.Context, context.CancelFunc) {
	if d == 0 {
		return context.WithCancel(ctx)
	}
	return context.WithTimeout(ctx, d)
}
