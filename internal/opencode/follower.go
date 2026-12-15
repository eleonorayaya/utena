package opencode

import (
	"context"
	"time"

	"github.com/eleonorayaya/utena/internal/rex"
)

// NotRecognised is the message of the error reported for a screen that stays unknown.
const NotRecognised = "opencode screen not recognised"

type Timing struct {
	Interval     time.Duration
	Unrecognised time.Duration
}

// Follower follows the turns of one OpenCode mini pane by polling rex capture. Next gives the same
// records the Tracker gives for the server's events.
type Follower struct {
	client   *rex.Client
	target   rex.Target
	block    string
	timing   Timing
	prompt   string
	baseline int
	last     Update
	started  bool
	pending  *Update
	unknown  time.Time
	reported bool
}

func NewFollower(client *rex.Client, target rex.Target, block string, timing Timing) *Follower {
	return &Follower{client: client, target: target, block: block, timing: timing}
}

// Begin reads the pane before prompt is typed: the prompts already shown and the state now. A
// prompt count above it later means the turn of prompt has started.
func (f *Follower) Begin(ctx context.Context, prompt string) (Update, error) {
	plain, err := f.client.Capture(ctx, f.target, f.block)
	if err != nil {
		return Update{}, err
	}
	f.prompt = prompt
	f.baseline = PromptCount(plain)
	f.last = ParseScreen(plain)
	f.started, f.pending, f.reported = false, nil, false
	f.unknown = time.Time{}
	return f.last, nil
}

// Next waits one interval and returns the next change: working, blocked, idle, or error for a
// turn that failed or a screen that stayed unknown.
func (f *Follower) Next(ctx context.Context) (Update, error) {
	for {
		timer := time.NewTimer(f.timing.Interval)
		select {
		case <-ctx.Done():
			timer.Stop()
			return Update{}, ctx.Err()
		case <-timer.C:
		}
		if f.pending != nil {
			u := *f.pending
			f.pending = nil
			return u, nil
		}
		u, ok, err := f.poll(ctx)
		if err != nil || ok {
			return u, err
		}
	}
}

func (f *Follower) poll(ctx context.Context) (Update, bool, error) {
	plain, err := f.client.Capture(ctx, f.target, f.block)
	if err != nil {
		return Update{}, false, err
	}
	seen := ParseScreen(plain)
	if seen.State == "" {
		return f.unrecognised()
	}
	f.unknown, f.reported = time.Time{}, false
	if seen == f.last && (f.started || PromptCount(plain) <= f.baseline) {
		return Update{}, false, nil
	}
	f.last = seen
	out := seen
	turnStarted := PromptCount(plain) > f.baseline
	if seen.State == StateIdle && turnStarted {
		vt, err := f.client.CaptureVT(ctx, f.target, f.block)
		if err != nil {
			return Update{}, false, err
		}
		if msg := TurnError(vt, f.prompt); msg != "" {
			out = Update{State: StateError, Msg: msg}
		}
	}
	if turnStarted && !f.started {
		f.started = true
		if out.State != StateWorking {
			queued := out
			f.pending = &queued
			out = Update{State: StateWorking}
		}
	}
	return out, true, nil
}

func (f *Follower) unrecognised() (Update, bool, error) {
	now := time.Now()
	if f.unknown.IsZero() {
		f.unknown = now
	}
	if f.reported || now.Sub(f.unknown) < f.timing.Unrecognised {
		return Update{}, false, nil
	}
	f.reported = true
	return Update{State: StateError, Msg: NotRecognised}, true, nil
}

// Reply is the final reply of the turn of the prompt given to Begin.
func (f *Follower) Reply(ctx context.Context) (string, error) {
	plain, err := f.client.Capture(ctx, f.target, f.block)
	if err != nil {
		return "", err
	}
	return LastReply(plain, f.prompt), nil
}
