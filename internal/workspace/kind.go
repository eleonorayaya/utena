package workspace

import (
	"context"
	"fmt"

	"github.com/eleonorayaya/utena/internal/rex"
)

type Pane struct {
	Target rex.Target
	ID     string
	Events *rex.Stream
	Prompt string
}

type Kind interface {
	Name() string
	NewID() string
	Launch(ws, name, prompt, id string) (script string, args []string)
	Resume(ws, name, id string) (script string, args []string)
	Prepare(ctx context.Context, client *rex.Client, target rex.Target, ws string) error
	Ready(ctx context.Context, client *rex.Client, pane Pane) error
}

func KindNamed(name string) (Kind, bool) {
	switch name {
	case "claude":
		return Claude{}, true
	case "crush":
		return Crush{}, true
	}
	return nil, false
}

type StepError struct {
	Step string
	Err  error
}

func (e *StepError) Error() string { return e.Step + ": " + e.Err.Error() }

func (e *StepError) Unwrap() error { return e.Err }

func stepErrorf(step, format string, args ...any) error {
	return &StepError{Step: step, Err: fmt.Errorf(format, args...)}
}

type rootFeed struct {
	client  *rex.Client
	pane    Pane
	started bool
}

func newRootFeed(client *rex.Client, pane Pane) *rootFeed {
	return &rootFeed{client: client, pane: pane}
}

func (f *rootFeed) next(ctx context.Context) (rex.Record, error) {
	if !f.started {
		f.started = true
		records, err := f.client.ProgramStatus(ctx, f.pane.Target, f.pane.ID)
		if err != nil {
			return rex.Record{}, fmt.Errorf("read status: %w", err)
		}
		if root, ok := rex.Root(records); ok {
			return root, nil
		}
	}
	for {
		event, err := f.pane.Events.Next(ctx)
		if err != nil {
			return rex.Record{}, fmt.Errorf("follow events: %w", err)
		}
		if event.Kind != rex.KindStatusChanged || event.BlockID != f.pane.ID || !rex.IsRoot(event.StatusID) {
			continue
		}
		return rex.Record{State: event.State, Kind: event.StatusKind, Msg: event.Msg}, nil
	}
}
