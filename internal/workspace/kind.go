package workspace

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/eleonorayaya/utena/internal/rex"
)

type Pane struct {
	Target rex.Target
	ID     string
	Events *rex.Stream
}

type LaunchOptions struct {
	Model string   `json:"model,omitempty"`
	Args  []string `json:"args,omitempty"`
}

func (o LaunchOptions) JSON() json.RawMessage {
	data, err := json.Marshal(o)
	if err != nil {
		return json.RawMessage("{}")
	}
	return data
}

func parseLaunch(raw json.RawMessage) (LaunchOptions, error) {
	if len(raw) == 0 || bytes.Equal(raw, []byte("null")) {
		return LaunchOptions{}, nil
	}
	var opts LaunchOptions
	if err := json.Unmarshal(raw, &opts); err != nil {
		return LaunchOptions{}, fmt.Errorf("launch: %w", err)
	}
	return opts, nil
}

type Kind interface {
	Name() string
	NewID() string
	Launch(ws, name, prompt, id string, opts LaunchOptions) (script string, args []string)
	Resume(ws, name, id string, opts LaunchOptions) (script string, args []string)
	Prepare(ctx context.Context, client *rex.Client, target rex.Target, ws string) error
	Ready(ctx context.Context, client *rex.Client, pane Pane) error
	CheckOptions(opts LaunchOptions) error
	// Close closes the agent's pane and makes sure its program is gone.
	Close(ctx context.Context, client *rex.Client, target rex.Target, block string) error
	// FinalMessage is the agent's final message of the last turn, read from the pane through Rex
	// (rex capture); "" when the pane shows none.
	FinalMessage(ctx context.Context, client *rex.Client, pane Pane) string
}

func KindNamed(name string) (Kind, bool) {
	switch name {
	case "claude":
		return Claude{}, true
	case "opencode":
		return OpenCode{}, true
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
		if event.BlockID == f.pane.ID && (event.Kind == rex.KindBlockClosed || event.Kind == rex.KindChildExited) {
			return rex.Record{}, errors.New("the pane closed or its program exited")
		}
		if event.Kind != rex.KindStatusChanged || event.BlockID != f.pane.ID || !rex.IsRoot(event.StatusID) {
			continue
		}
		return rex.Record{State: event.State, Kind: event.StatusKind, Msg: event.Msg}, nil
	}
}
