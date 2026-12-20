package workspace

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/eleonorayaya/utena/internal/api"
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
	if t.State == "stuck" {
		msg := t.Msg
		if t.Queued {
			msg += "; the text is typed and waits behind the earlier turn: do not send it again"
		}
		lines = append(lines, "msg: "+msg)
	}
	if t.Typed != "" && (t.State == "stuck" || t.State == "blocked" || t.State == "sent") {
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
	// prompt is the text typed, and earlier the turn a busy agent was running when it was typed.
	prompt  string
	earlier Turn
	// lease is the waiting call's claim on the turn's end; nil when the call doesn't wait.
	lease *lease
}

func (s *Service) SendAgent(ctx context.Context, server, ws, name, prompt string, opts FollowOptions) (Turn, error) {
	if prompt == "" {
		return Turn{}, usageError("PROMPT must not be empty")
	}
	return s.followAgent(ctx, server, ws, name, prompt, opts)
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

// unconfirmed ends a wait in which no turn started after the text was typed. A busy Claude agent
// takes text typed mid-turn into that turn, so no turn follows; when its input box no longer holds
// the text, the text was taken and the earlier turn's end is the result.
func (f *follower) unconfirmed(window time.Duration) (Turn, error) {
	if f.busy && f.taken() {
		turn := f.earlier
		turn.Typed = "yes"
		return turn, nil
	}
	return Turn{}, f.unconfirmedError(window)
}

// taken reports whether the screen shows Claude's input box empty of the typed text. Without an
// input box on the screen it can't tell, so it says no.
func (f *follower) taken() bool {
	if f.pane.root.App != appClaudeCode {
		return false
	}
	screen, err := f.svc.client.Capture(f.parent, f.pane.target, f.pane.id)
	if err != nil {
		return false
	}
	lines := strings.Split(screen, "\n")
	top, ok := inputBoxTop(lines)
	if !ok {
		return false
	}
	box := strings.Join(lines[top:], "\n")
	first, _, _ := strings.Cut(strings.TrimSpace(f.prompt), "\n")
	return !strings.Contains(box, string([]rune(first)[:min(len([]rune(first)), 20)]))
}

func (f *follower) unconfirmedError(window time.Duration) error {
	if f.busy {
		return &Error{Code: ExitRex, Err: fmt.Errorf("send: typed while the turn was running; no new turn started within %s; it may have been taken into that turn; read the screen (utena agent log) before sending again (typed: unconfirmed)", window)}
	}
	return &Error{Code: ExitRex, Err: fmt.Errorf("send: the text was typed but no turn started within %s; it may have been submitted. Read the screen (utena agent log) before sending again", window)}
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

	ctx := parent
	f := &follower{svc: s, parent: parent, ctx: ctx, opts: opts}
	f.typed = "no"

	session, err := s.workspaceSession(ctx, server, ws)
	if err != nil {
		return Turn{}, err
	}
	target := rex.Target{Session: session.SessionID, Server: server}
	blocks, err := s.client.ListBlocks(ctx, target)
	if err != nil {
		return Turn{}, classifyStep("panes", err)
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
	if err := s.refuseSend(ctx, ws, name); err != nil {
		return Turn{}, err
	}

	stream, err := s.client.Subscribe(ctx, target)
	if err != nil {
		return Turn{}, classifyStep(step, err)
	}
	defer stream.Close()
	if err := waitLive(ctx, stream); err != nil {
		return Turn{}, err
	}
	stream.Discard()

	records, err := s.client.ProgramStatus(ctx, target, id)
	if err != nil {
		return Turn{}, classifyStep("status", err)
	}
	root, ok := rex.Root(records)
	if !ok {
		return Turn{}, &Error{Code: ExitCannotFollow, Err: fmt.Errorf("status: %s reports no status; send can't tell when its turn ends. A parked agent wakes by itself and shows unknown in agent ls. If %s is not parked and agent ls shows it unknown after a Rex restart, run: %s", name, name, RecoveryCommand(ws, name))}
	}
	f.pane = agentPane{target: target, id: id, stream: stream, root: root}
	l, err := s.register(ctx, target, ws, name, !opts.NoWait)
	if err != nil {
		return Turn{}, err
	}
	f.lease = l
	turn, err := f.sendTurn(prompt)
	s.release(ctx, l, turn, err)
	return turn, err
}

// facilitator is the name, or the tag, of the agent that facilitates a workspace.
const facilitator = "facilitator"

// refuseSend stops a send into a pane that is the facilitator's or a person's: text typed there
// arrives as if the person typed it. A pane that is no agent of the workspace's roster is a person's.
func (s *Service) refuseSend(ctx context.Context, ws, name string) error {
	if err := s.requireServer(); err != nil {
		return err
	}
	agents, err := s.api.ListAgents(ctx, ws)
	if err != nil {
		return serverError("server", err)
	}
	i := slices.IndexFunc(agents, func(a api.Agent) bool { return a.Name == name })
	switch {
	case name == facilitator || (i >= 0 && slices.Contains(agents[i].Tags, facilitator)):
		return usageError("send: %s is the facilitator's pane; put the decision on the task (a note, or a task in approval) instead of typing into it", name)
	case i < 0:
		return usageError("send: %s is not an agent of %s, so it is a person's session; put the decision on the task (a note, or a task in approval) instead of typing into it", name, ws)
	}
	return nil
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
	if root.State == "blocked" {
		return f.answer(prompt)
	}
	f.prompt = prompt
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
		f.earlier = turn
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
		if !started && !time.Now().Before(confirmBy) {
			if f.opts.NoWait {
				return Turn{State: "sent", Typed: f.typed}, nil
			}
			return f.unconfirmed(window)
		}
		eventCtx := f.ctx
		stop := func() {}
		var wake time.Time
		if p != nil {
			if !time.Now().Before(p.next) {
				if turn, done, err := f.poll(p); done {
					if turn.State == "stuck" && !started && !time.Now().Before(confirmBy) {
						return f.unconfirmed(window)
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
			return Turn{}, streamError(err)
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
		return Turn{}, true, classifyStep("capture", err)
	}
	masked := Activity(f.pane.root.App, screen)
	now := time.Now()
	f.lease.refresh(f.ctx, f.svc, now)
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
		return Turn{}, true, classifyStep("status", err)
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
