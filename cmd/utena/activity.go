package main

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/eleonorayaya/utena/internal/rex"
)

const (
	activityWorking = "working"
	activityBlocked = "blocked"
	activityUnknown = "unknown"
	activityExited  = "exited"
)

const removedByChildExit = "child_exited"

var errPaneGone = errors.New("the pane went away")

type activity struct {
	Activity string `json:"activity"`
	Kind     string `json:"kind,omitempty"`
	Msg      string `json:"msg,omitempty"`
}

func activityOf(r rex.Record) activity {
	if r.State == activityBlocked {
		return activity{Activity: r.State, Kind: r.Kind, Msg: r.Msg}
	}
	return activity{Activity: r.State}
}

func (v activity) String() string {
	s := v.Activity
	if v.Kind != "" {
		s += " " + v.Kind
	}
	if v.Msg != "" {
		s += ": " + v.Msg
	}
	return s
}

func rootRecord(records []rex.Record) (rex.Record, bool) {
	for _, r := range records {
		if r.ID == "" {
			return r, true
		}
	}
	return rex.Record{}, false
}

type watch struct {
	client   rex.Client
	target   rex.Target
	pane     rex.Pane
	current  activity
	baseline time.Time
	caughtUp bool
}

func newWatch(client rex.Client, target rex.Target, pane rex.Pane) *watch {
	return &watch{client: client, target: target, pane: pane, current: activity{Activity: activityUnknown}, caughtUp: true}
}

func (w *watch) read(records []rex.Record) {
	root, ok := rootRecord(records)
	if !ok {
		w.current = activity{Activity: activityUnknown}
		w.caughtUp = true
		return
	}
	if !root.UpdatedAt.After(w.baseline) {
		return
	}
	w.current = activityOf(root)
	w.baseline = root.UpdatedAt
	w.caughtUp = false
}

func (w *watch) untilWorking(ctx context.Context, events <-chan rex.Event) error {
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case ev := <-events:
			if err := w.ended(ev); err != nil {
				return err
			}
			if w.ownRoot(ev) && ev.Type == rex.StatusChanged && ev.Record.State == activityWorking {
				w.current = activityOf(ev.Record)
				w.baseline = ev.Record.UpdatedAt
				w.caughtUp = true
				return nil
			}
		}
	}
}

func (w *watch) untilStopped(ctx context.Context, events <-chan rex.Event) (activity, error) {
	for w.current.Activity == activityWorking {
		select {
		case <-ctx.Done():
			return w.current, ctx.Err()
		case ev := <-events:
			if err := w.apply(ctx, ev); err != nil {
				return w.current, err
			}
		}
	}
	return w.current, nil
}

func (w *watch) apply(ctx context.Context, ev rex.Event) error {
	if err := w.ended(ev); err != nil {
		return err
	}
	if !w.ownRoot(ev) {
		return nil
	}
	switch ev.Type {
	case rex.StatusChanged:
		if !ev.Record.UpdatedAt.After(w.baseline) {
			if ev.Record.UpdatedAt.Equal(w.baseline) {
				w.caughtUp = true
			}
			return nil
		}
		w.current = activityOf(ev.Record)
		w.baseline = ev.Record.UpdatedAt
		w.caughtUp = true
	case rex.StatusRemoved:
		if w.caughtUp {
			w.current = activity{Activity: activityUnknown}
			return nil
		}
		records, err := w.client.ProgramStatus(ctx, w.target)
		if err != nil {
			return err
		}
		w.read(records)
	}
	return nil
}

func (w *watch) ended(ev rex.Event) error {
	switch ev.Type {
	case rex.StreamEnded:
		return ev.Err
	case rex.SessionDestroyed:
		if ev.SessionID == w.pane.SessionID {
			return errPaneGone
		}
	case rex.BlockClosed:
		if ev.BlockID == w.pane.BlockID {
			return errPaneGone
		}
	case rex.StatusRemoved:
		if w.ownRoot(ev) && ev.Reason == removedByChildExit {
			return errPaneGone
		}
	}
	return nil
}

func (w *watch) ownRoot(ev rex.Event) bool {
	if ev.BlockID != w.pane.BlockID {
		return false
	}
	switch ev.Type {
	case rex.StatusChanged:
		return ev.Record.ID == ""
	case rex.StatusRemoved:
		return slices.Contains(ev.RemovedIDs, "")
	}
	return false
}

func (a *app) report(ctx context.Context, result activity, err error, asJSON bool) int {
	code := exitOK
	switch {
	case errors.Is(err, errPaneGone):
		result = activity{Activity: activityExited}
		code = exitNotFound
	case err != nil:
		return a.fail(ctx, err)
	}
	if err := a.printActivity(result, asJSON); err != nil {
		return a.fail(ctx, err)
	}
	if code == exitNotFound {
		a.printError(errPaneGone.Error())
	}
	return code
}

func (a *app) printActivity(v activity, asJSON bool) error {
	if asJSON {
		return a.printJSON(v)
	}
	if _, err := fmt.Fprintln(a.stdout, v); err != nil {
		return fmt.Errorf("write activity: %w", err)
	}
	return nil
}

func paneTarget(t rex.Target, p rex.Pane) rex.Target {
	t.Session = p.SessionID
	t.Block = p.BlockID
	return t
}
