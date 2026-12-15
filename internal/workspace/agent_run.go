package workspace

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/eleonorayaya/utena/internal/api"

	"github.com/eleonorayaya/utena/internal/rex"
)

// AssignRefused is what RunAgent returns, with the agent's name, when the agent is running but the
// task it was asked to take was refused. Err is the server's answer, the one work assign reports.
type AssignRefused struct{ Err error }

func (e *AssignRefused) Error() string { return e.Err.Error() }

func (e *AssignRefused) Unwrap() error { return e.Err }

// RunAgent starts the agent. With a task, the task is assigned to the agent once its row exists and
// before its pane starts, so a prompt typed at launch finds the task already assigned. A refused
// assignment does not stop the launch: the agent runs and RunAgent returns *AssignRefused. If the
// pane then fails to start, the assignment is released through claims before the row is forgotten.
func (s *Service) RunAgent(ctx context.Context, server, ws, name, prompt, task string, kind Kind, opts LaunchOptions, tags []string, claims Claims, follow *FollowOptions) (string, *Turn, error) {
	if err := kind.CheckOptions(opts); err != nil {
		return "", nil, err
	}
	kind, err := s.bind(ctx, kind, server)
	if err != nil {
		return "", nil, err
	}
	target, err := s.preparePane(ctx, server, ws, name)
	if err != nil {
		return "", nil, err
	}

	if err := s.requireServer(); err != nil {
		return "", nil, err
	}
	if _, err := s.api.GetWorkspace(ctx, ws); err != nil {
		if notFoundErr(err) {
			return "", nil, &Error{Code: ExitNoHost, Err: fmt.Errorf("server: workspace %s is not on the utena server", ws)}
		}
		return "", nil, serverError("server", err)
	}

	if err := kind.Prepare(ctx, s.client, target, ws); err != nil {
		return "", nil, err
	}

	conversation := kind.NewID()
	req := api.CreateAgentRequest{Name: name, Kind: kind.Name(), Launch: opts.JSON(), Tags: tags}
	if conversation != "" {
		req.ConversationID = &conversation
	}
	if _, err := s.api.AddAgent(ctx, ws, req); err != nil {
		return "", nil, serverError("server", err)
	}
	var refused error
	assigned := false
	if task != "" {
		if err := s.api.AssignWork(ctx, task, ws, name); err != nil {
			refused = &AssignRefused{Err: err}
		} else {
			assigned = true
		}
	}
	undo := func(cause error) error {
		if assigned {
			if err := claims.ReleaseAgent(context.WithoutCancel(ctx), ws, name); err != nil {
				return &Error{Code: ExitRex, Err: fmt.Errorf("%w; release: %v; the utena server's row for %s was left holding %s, run agent rm", cause, err, name, task)}
			}
		}
		return s.undoRecord(ctx, target, ws, name, cause)
	}

	stream, err := s.client.Subscribe(ctx, target)
	if err != nil {
		return "", nil, undo(classifyStep("start", err))
	}
	defer stream.Close()

	script, scriptArgs := kind.Launch(ws, name, prompt, conversation, opts)
	id, window, err := s.client.RunPaneWindow(ctx, target, name, script, scriptArgs)
	if err != nil {
		return "", nil, undo(classifyStep("start", err))
	}
	if window != "" {
		// The tab's name is cosmetic: a failed rename must not fail an agent that is running.
		_ = s.client.RenameWindow(ctx, target, window, name)
	}

	waitCtx, cancel := context.WithTimeout(ctx, s.limit)
	defer cancel()
	pane := Pane{Target: target, ID: id, Events: stream, Prompt: prompt}
	if err := kind.Ready(waitCtx, s.client, pane); err != nil {
		return "", nil, readyError(ctx, waitCtx, name, id, err)
	}
	var wait time.Duration
	if prompt != "" {
		wait = sessionWait
	}
	s.recordSession(ctx, kind, ws, name, wait)
	if follow == nil || refused != nil {
		return name, nil, refused
	}
	turn, err := s.followNew(ctx, ws, name, kind, agentPane{target: target, id: id, stream: stream}, *follow)
	if err != nil {
		return name, nil, err
	}
	return name, &turn, nil
}

// followNew follows the turn the launch prompt started, on the stream RunAgent subscribed before it
// started the pane.
func (s *Service) followNew(parent context.Context, ws, name string, kind Kind, pane agentPane, opts FollowOptions) (Turn, error) {
	opts.Stuck = s.stuckAfter()
	f := &follower{svc: s, parent: parent, ctx: parent, opts: opts, pane: pane, typed: "yes"}
	var turn Turn
	var err error
	if kind.Name() == "opencode" {
		turn, err = f.followNewOpenCode(ws, name)
	} else {
		turn, err = f.followNewClaude()
	}
	turn.Typed = ""
	return s.withReply(parent, pane.target.Server, ws, name, turn, err)
}

func (f *follower) followNewClaude() (Turn, error) {
	records, err := f.svc.client.ProgramStatus(f.ctx, f.pane.target, f.pane.id)
	if err != nil {
		return Turn{}, classifyStep("status", err)
	}
	root, ok := rex.Root(records)
	if !ok {
		return Turn{}, &Error{Code: ExitCannotFollow, Err: errors.New("status: the agent reports no status; new can't tell when its turn ends")}
	}
	f.pane.root = root
	switch root.State {
	case "working":
		return f.follow(false)
	case "idle":
		return f.follow(true)
	}
	return turnOf(root)
}

func (f *follower) followNewOpenCode(ws, name string) (Turn, error) {
	fd, err := f.startFeed(ws, name)
	if err != nil {
		return Turn{}, err
	}
	defer fd.stop()
	switch fd.initial.State {
	case "working":
		return f.feedFollow(fd, false)
	case "idle":
		return f.feedFollow(fd, true)
	}
	return feedTurn(fd.initial), nil
}

func (s *Service) undoRecord(ctx context.Context, target rex.Target, ws, name string, cause error) error {
	if err := s.forgetAgent(context.WithoutCancel(ctx), target, ws, name); err != nil {
		code := ExitRex
		var wsErr *Error
		if errors.As(cause, &wsErr) {
			code = wsErr.Code
		}
		return &Error{Code: code, Err: fmt.Errorf("%w; the utena server's row for %s was left: %v", cause, name, err)}
	}
	return cause
}

func readyError(ctx, waitCtx context.Context, name, id string, err error) error {
	step := "ready"
	var stepErr *StepError
	if errors.As(err, &stepErr) {
		step = stepErr.Step
		err = stepErr.Err
	}
	if ctx.Err() == nil && errors.Is(waitCtx.Err(), context.DeadlineExceeded) {
		err = fmt.Errorf("timed out waiting for %s", name)
	}
	return &Error{Code: ExitRex, Err: fmt.Errorf("%s: %w (pane %s, %s, was left running)", step, err, name, id)}
}

func hasSession(sessions []rex.Session, label string) bool {
	for _, session := range sessions {
		if session.Label == label {
			return true
		}
	}
	return false
}

// waitOneSession waits until exactly one session is labelled ws: a command that lost a start race removes its own session a moment after creating it.
func (s *Service) waitOneSession(ctx context.Context, server, ws string) error {
	waitCtx, cancel := context.WithTimeout(ctx, s.limit)
	defer cancel()
	for {
		sessions, err := s.client.ListSessions(ctx, rex.Target{Server: server})
		if err != nil {
			return classifyStep("list", err)
		}
		count := 0
		for _, session := range sessions {
			if session.Label == ws {
				count++
			}
		}
		if count <= 1 {
			return nil
		}
		select {
		case <-waitCtx.Done():
			return &Error{Code: ExitRex, Err: fmt.Errorf("list: workspace %s has %d sessions", ws, count)}
		case <-time.After(100 * time.Millisecond):
		}
	}
}

// preparePane checks that workspace ws is running (starting it if it is not) and has no pane labelled label, and returns its target.
func (s *Service) preparePane(ctx context.Context, server, ws, label string) (rex.Target, error) {
	if !namePattern.MatchString(ws) {
		return rex.Target{}, usageError("WS %q must match %s", ws, namePattern)
	}
	if !namePattern.MatchString(label) {
		return rex.Target{}, usageError("NAME %q must match %s", label, namePattern)
	}
	target := rex.Target{Session: ws, Server: server}

	sessions, err := s.client.ListSessions(ctx, rex.Target{Server: server})
	if err != nil {
		return rex.Target{}, classifyStep("list", err)
	}
	if !hasSession(sessions, ws) {
		// A stopped workspace is started first; a failed start is the command's error.
		if _, err := s.Start(ctx, rex.Target{Server: server}, ws); err != nil {
			var resume *ResumeError
			var wsErr *Error
			switch {
			case errors.As(err, &resume):
				return rex.Target{}, &Error{Code: ExitRex, Err: fmt.Errorf("start: workspace %s: %w", ws, err)}
			case errors.As(err, &wsErr) && wsErr.Code == ExitExists:
				// Another command started it first.
			default:
				return rex.Target{}, err
			}
		}
	}
	if err := s.waitOneSession(ctx, server, ws); err != nil {
		return rex.Target{}, err
	}
	blocks, err := s.client.ListBlocks(ctx, target)
	if err != nil {
		return rex.Target{}, classifyStep("panes", err)
	}
	for _, block := range blocks {
		if block.Label == label {
			return rex.Target{}, &Error{Code: ExitExists, Err: fmt.Errorf("panes: %s already exists", label)}
		}
	}
	return target, nil
}
