package workspace

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"time"

	"github.com/eleonorayaya/utena/internal/rex"
)

const (
	ExitBusy         = 1
	ExitTimeout      = 5
	ExitBlocked      = 6
	ExitFailed       = 7
	ExitCannotFollow = ExitBusy
	ExitStuck        = ExitTimeout

	DefaultStuck = 12 * time.Minute
	bgFactor     = 20
	maxConfirm   = 30 * time.Second
	maxPoll      = 10 * time.Second
	minPoll      = time.Millisecond
)

type FollowOptions struct {
	For time.Duration
	// NoWait types and submits the text, then returns once the confirm window has seen the turn start.
	NoWait bool
	// Stuck is set from the service, not by callers.
	Stuck time.Duration
}

type Turn struct {
	State string
	Kind  string
	Msg   string
	Typed string
	// Queued is set for a busy send whose earlier turn did not end: the text is typed and waits behind it.
	Queued bool
	// Reply is the final message of the agent in a turn that ended done or idle; empty when unknown.
	Reply string
}

func (t Turn) ExitCode() int {
	switch t.State {
	case "blocked":
		return ExitBlocked
	case "error":
		return ExitFailed
	case "timeout":
		return ExitTimeout
	case "stuck":
		return ExitStuck
	}
	return ExitDone
}

func (t Turn) Lines() []string {
	lines := []string{t.State}
	if t.State == "blocked" && t.Kind != "" {
		lines = append(lines, "kind: "+t.Kind)
	}
	if (t.State == "blocked" || t.State == "error") && t.Msg != "" {
		lines = append(lines, "msg: "+t.Msg)
	}
	if t.State == "timeout" || t.State == "stuck" {
		msg := t.Msg
		if t.Queued {
			msg += "; the text is typed and waits behind the earlier turn: do not send it again"
		}
		lines = append(lines, "msg: "+msg)
	}
	if t.Typed != "" && (t.State == "timeout" || t.State == "stuck" || t.State == "blocked" || t.State == "sent") {
		lines = append(lines, "typed: "+t.Typed)
	}
	if t.Reply != "" {
		lines = append(lines, "reply:", t.Reply)
	}
	return lines
}

type agentPane struct {
	target rex.Target
	id     string
	stream *rex.Stream
	root   rex.Record
}

type follower struct {
	svc    *Service
	parent context.Context
	ctx    context.Context
	opts   FollowOptions
	pane   agentPane
	typed  string
	busy   bool
	// dialog is set after text was typed into a dialog: the next status record is the result.
	dialog bool
}

func (s *Service) SendAgent(ctx context.Context, server, ws, name, prompt string, opts FollowOptions) (Turn, error) {
	if prompt == "" {
		return Turn{}, usageError("PROMPT must not be empty")
	}
	return s.followAgent(ctx, server, ws, name, prompt, opts)
}

func (f *follower) deadlineHit() bool {
	return f.parent.Err() == nil && errors.Is(f.ctx.Err(), context.DeadlineExceeded)
}

func (f *follower) timeout(during string) Turn {
	msg := "no end of turn within " + f.opts.For.String()
	if f.typed == "no" {
		msg = "not delivered, nothing typed: " + msg
	}
	if during != "" {
		msg += " (during " + during + ")"
	}
	return Turn{State: "timeout", Msg: msg, Typed: f.typed}
}

func confirmWindow(stuck time.Duration) time.Duration {
	if stuck <= 0 {
		return maxConfirm
	}
	return min(stuck, maxConfirm)
}

// stuckLimit is how long a silent pane may stay silent: bgFactor times stuck while a
// record other than the root is working, capped so a huge --stuck cannot overflow.
func stuckLimit(stuck time.Duration, work bool) time.Duration {
	if !work {
		return stuck
	}
	if stuck > math.MaxInt64/bgFactor {
		return math.MaxInt64
	}
	return stuck * bgFactor
}

func (f *follower) submit(prompt string) error {
	if err := f.svc.client.Send(f.parent, f.pane.target, f.pane.id, prompt); err != nil {
		return classifyStep("send", err)
	}
	f.typed = "unconfirmed"
	if err := f.svc.client.SendKey(f.parent, f.pane.target, f.pane.id, "enter"); err != nil {
		stepErr := classifyStep("send", err).(*Error)
		return &Error{Code: stepErr.Code, Err: fmt.Errorf("send: the text is typed but not submitted: %w", err)}
	}
	return nil
}

func (f *follower) unconfirmed(window time.Duration) error {
	if f.busy {
		return &Error{Code: ExitRex, Err: fmt.Errorf("send: typed while the turn was running; no new turn started within %s; it may have been taken into that turn; read the screen (utena agent log) before sending again (typed: unconfirmed)", window)}
	}
	return &Error{Code: ExitRex, Err: fmt.Errorf("send: the text was typed but no turn started within %s; it may have been submitted. Read the screen (utena agent log) before sending again", window)}
}

func (f *follower) fail(during string, err error) (Turn, error) {
	if f.deadlineHit() {
		return f.timeout(during), nil
	}
	return Turn{}, err
}

func (s *Service) followAgent(parent context.Context, server, ws, name, prompt string, opts FollowOptions) (Turn, error) {
	turn, err := s.followAgentTurn(parent, server, ws, name, prompt, opts)
	return s.withReply(parent, server, ws, name, turn, err)
}

func (s *Service) followAgentTurn(parent context.Context, server, ws, name, prompt string, opts FollowOptions) (Turn, error) {
	const step = "send"
	opts.Stuck = s.stuckAfter()
	if !namePattern.MatchString(ws) {
		return Turn{}, usageError("WS %q must match %s", ws, namePattern)
	}
	if !namePattern.MatchString(name) {
		return Turn{}, usageError("NAME %q must match %s", name, namePattern)
	}
	target := rex.Target{Session: ws, Server: server}

	ctx := parent
	if opts.For > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(parent, opts.For)
		defer cancel()
	}
	f := &follower{svc: s, parent: parent, ctx: ctx, opts: opts}
	f.typed = "no"

	kind, err := s.rowKind(ctx, ws, name)
	if err != nil {
		return f.fail("server", err)
	}
	if kind == "opencode" && server != "" {
		return Turn{}, usageError("kind opencode runs on this machine only, and the workspace is on another host")
	}

	sessions, err := s.client.ListSessions(ctx, rex.Target{Server: server})
	if err != nil {
		return f.fail("list", classifyStep("list", err))
	}
	if !hasSession(sessions, ws) {
		return Turn{}, &Error{Code: ExitNoHost, Err: fmt.Errorf("list: workspace %s is not running", ws)}
	}
	blocks, err := s.client.ListBlocks(ctx, target)
	if err != nil {
		return f.fail("panes", classifyStep("panes", err))
	}
	var ids []string
	for _, block := range blocks {
		if block.Label == name {
			ids = append(ids, block.BlockID)
		}
	}
	switch len(ids) {
	case 0:
		return Turn{}, &Error{Code: ExitNoHost, Err: fmt.Errorf("panes: no agent %s", name)}
	case 1:
	default:
		return Turn{}, &Error{Code: ExitCannotFollow, Err: fmt.Errorf("panes: %s is ambiguous", name)}
	}
	id := ids[0]

	stream, err := s.client.Subscribe(ctx, target)
	if err != nil {
		return f.fail("events", classifyStep(step, err))
	}
	defer stream.Close()
	if err := waitLive(ctx, stream); err != nil {
		return f.fail("events", err)
	}
	stream.Discard()

	if kind == "opencode" {
		f.pane = agentPane{target: target, id: id, stream: stream}
		return f.followOpenCode(ws, name, prompt)
	}

	records, err := s.client.ProgramStatus(ctx, target, id)
	if err != nil {
		return f.fail("status", classifyStep("status", err))
	}
	root, ok := rex.Root(records)
	if !ok {
		return Turn{}, &Error{Code: ExitCannotFollow, Err: fmt.Errorf("status: %s reports no status; send can't tell when its turn ends. A parked agent wakes by itself and shows unknown in agent ls. If %s is not parked and agent ls shows it unknown after a Rex restart, run: %s", name, name, RecoveryCommand(ws, name))}
	}
	f.pane = agentPane{target: target, id: id, stream: stream, root: root}
	return f.sendTurn(prompt)
}

// answer types text, exactly as given and without Enter, into the dialog a blocked agent shows,
// then follows what comes after it.
func (f *follower) answer(text string) (Turn, error) {
	if err := f.svc.client.Send(f.parent, f.pane.target, f.pane.id, text); err != nil {
		return Turn{}, classifyStep("send", err)
	}
	f.typed = "unconfirmed"
	f.dialog = true
	return f.follow(true)
}

func (f *follower) sendTurn(prompt string) (Turn, error) {
	root := f.pane.root
	if f.deadlineHit() {
		return f.timeout(""), nil
	}
	if root.State == "blocked" {
		return f.answer(prompt)
	}
	if err := f.submit(prompt); err != nil {
		return Turn{}, err
	}
	if root.State == "working" {
		f.busy = true
		if f.opts.NoWait {
			return Turn{State: "sent", Typed: f.typed}, nil
		}
		turn, err := f.follow(false)
		if err != nil {
			return turn, err
		}
		switch turn.State {
		case "timeout", "stuck":
			turn.Queued = true
			return turn, nil
		case "blocked":
			return turn, nil
		}
	}
	return f.follow(true)
}

func turnOf(record rex.Record) (Turn, error) {
	switch record.State {
	case "idle", "done", "blocked", "error":
		return Turn{State: record.State, Kind: record.Kind, Msg: record.Msg}, nil
	}
	return Turn{}, &Error{Code: ExitRex, Err: fmt.Errorf("status: unexpected agent state %q", record.State)}
}

func waitLive(ctx context.Context, stream *rex.Stream) error {
	for {
		event, err := stream.Next(ctx)
		if err != nil {
			return streamError(err)
		}
		if event.Kind == rex.KindClientConnected && event.ClientPID == stream.PID() {
			return nil
		}
	}
}

type poller struct {
	interval time.Duration
	next     time.Time
	last     string
	since    time.Time
	have     bool
}

func pollInterval(stuck time.Duration) time.Duration {
	return min(max(stuck/5, minPoll), maxPoll)
}

func (f *follower) follow(needWorking bool) (Turn, error) {
	started := !needWorking
	var window time.Duration
	var confirmBy time.Time
	if needWorking {
		window = confirmWindow(f.opts.Stuck)
		confirmBy = time.Now().Add(window)
	}
	var p *poller
	if f.opts.Stuck > 0 && !f.opts.NoWait {
		interval := pollInterval(f.opts.Stuck)
		p = &poller{interval: interval, next: time.Now().Add(interval)}
	}
	for {
		if f.deadlineHit() {
			return f.timeout(""), nil
		}
		if !started && !time.Now().Before(confirmBy) {
			if f.opts.NoWait {
				return Turn{State: "sent", Typed: f.typed}, nil
			}
			return Turn{}, f.unconfirmed(window)
		}
		eventCtx := f.ctx
		stop := func() {}
		var wake time.Time
		if p != nil {
			if !time.Now().Before(p.next) {
				if turn, done, err := f.poll(p); done {
					if turn.State == "stuck" && !started && !time.Now().Before(confirmBy) {
						return Turn{}, f.unconfirmed(window)
					}
					return turn, err
				}
				continue
			}
			wake = p.next
		}
		if !started && (wake.IsZero() || confirmBy.Before(wake)) {
			wake = confirmBy
		}
		if !wake.IsZero() {
			var cancel context.CancelFunc
			eventCtx, cancel = context.WithDeadline(f.ctx, wake)
			stop = cancel
		}
		event, err := f.pane.stream.Next(eventCtx)
		stop()
		if err != nil {
			if !wake.IsZero() && f.ctx.Err() == nil && errors.Is(err, context.DeadlineExceeded) {
				continue
			}
			return f.fail("", streamError(err))
		}
		if event.BlockID != f.pane.id {
			continue
		}
		switch event.Kind {
		case rex.KindBlockClosed, rex.KindChildExited:
			return Turn{}, &Error{Code: ExitNoHost, Err: errors.New("follow events: the pane closed or its program exited")}
		case rex.KindStatusChanged:
			if !rex.IsRoot(event.StatusID) {
				continue
			}
			if event.State == "working" {
				if !started {
					started = true
					f.typed = "yes"
					if f.opts.NoWait {
						return Turn{State: "sent", Typed: f.typed}, nil
					}
				}
				continue
			}
			if !started && f.dialog {
				// The dialog took the text and ended the turn, or showed another dialog.
				f.typed = "yes"
				if f.opts.NoWait {
					return Turn{State: "sent", Typed: f.typed}, nil
				}
				started = true
			}
			if started {
				turn, err := turnOf(rex.Record{State: event.State, Kind: event.StatusKind, Msg: event.Msg})
				turn.Typed = f.typed
				return turn, err
			}
		}
	}
}

func (f *follower) poll(p *poller) (Turn, bool, error) {
	screen, err := f.svc.client.Capture(f.ctx, f.pane.target, f.pane.id)
	if err != nil {
		turn, err := f.fail("capture", classifyStep("capture", err))
		return turn, true, err
	}
	if f.deadlineHit() {
		return f.timeout(""), true, nil
	}
	masked := Activity(f.pane.root.App, screen)
	now := time.Now()
	p.next = now.Add(p.interval)
	if !p.have || masked != p.last {
		p.have, p.last, p.since = true, masked, now
		return Turn{}, false, nil
	}
	if now.Sub(p.since) < f.opts.Stuck {
		return Turn{}, false, nil
	}
	limit, err := f.limit()
	if err != nil {
		turn, err := f.fail("status", classifyStep("status", err))
		return turn, true, err
	}
	if now.Sub(p.since) >= limit {
		return Turn{State: "stuck", Msg: "no progress on the pane for " + limit.String(), Typed: f.typed}, true, nil
	}
	return Turn{}, false, nil
}

// limit is how long the silent pane may stay silent: --stuck, widened for a
// claude-code pane while a record other than the root is working.
func (f *follower) limit() (time.Duration, error) {
	if f.pane.root.App != appClaudeCode {
		return f.opts.Stuck, nil
	}
	records, err := f.svc.client.ProgramStatus(f.ctx, f.pane.target, f.pane.id)
	if err != nil {
		return 0, err
	}
	return stuckLimit(f.opts.Stuck, rex.WorkRunning(records)), nil
}

func streamError(err error) error {
	if errors.Is(err, io.EOF) {
		return &Error{Code: ExitRex, Err: errors.New("follow events: the event stream ended")}
	}
	return classifyStep("follow events", err)
}
