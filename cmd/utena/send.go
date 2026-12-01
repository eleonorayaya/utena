package main

import (
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/eleonorayaya/utena/internal/rex"
)

func (a *app) send(ctx context.Context, args []string) int {
	var t rex.Target
	fs := a.flags("send", &t)
	blockFlags(fs, &t)
	wait := fs.Bool("wait", false, "wait until the agent has worked on the text and stopped")
	if code, ok := a.parse(fs, args); !ok {
		return code
	}
	if fs.NArg() > 1 {
		return a.usageError(fmt.Sprintf("unexpected argument %q", fs.Arg(1)))
	}
	text, err := a.text(fs.Args())
	if err != nil {
		return a.fail(ctx, err)
	}
	if !*wait {
		if err := a.typeText(ctx, t, text); err != nil {
			return a.fail(ctx, err)
		}
		return exitOK
	}

	ctx, cancel := context.WithCancel(ctx)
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
	if err := a.typeText(ctx, t, text); err != nil {
		return a.fail(ctx, err)
	}
	w := newWatch(a.client, t, pane)
	if err := w.untilWorking(ctx, events); err != nil {
		return a.report(ctx, activity{}, err, false)
	}
	result, err := w.untilStopped(ctx, events)
	return a.report(ctx, result, err, false)
}

func (a *app) text(args []string) (string, error) {
	if len(args) == 1 {
		return args[0], nil
	}
	b, err := io.ReadAll(a.stdin)
	if err != nil {
		return "", fmt.Errorf("read stdin: %w", err)
	}
	return strings.TrimSuffix(string(b), "\n"), nil
}

func (a *app) typeText(ctx context.Context, t rex.Target, text string) error {
	if err := a.client.Send(ctx, t, text); err != nil {
		return err
	}
	return a.client.SendKey(ctx, t, "enter")
}
