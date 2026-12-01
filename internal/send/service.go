package send

import (
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/eleonorayaya/utena/internal/rex"
)

const (
	ExitDone     = 0
	ExitUsage    = 2
	ExitNotFound = 3
	ExitRex      = 4
	ExitTimeout  = 5
	ExitBlocked  = 6
	ExitError    = 7
)

type Request struct {
	Target rex.Target
	Pane   string
	Text   string
	For    time.Duration
}

type Result struct {
	State string
	Kind  string
	Msg   string
}

func (r Result) ExitCode() int {
	switch r.State {
	case "done", "idle":
		return ExitDone
	case "blocked":
		return ExitBlocked
	case "error":
		return ExitError
	default:
		return ExitRex
	}
}

type Error struct {
	Code int
	Err  error
}

func (e *Error) Error() string {
	return e.Err.Error()
}

func (e *Error) Unwrap() error {
	return e.Err
}

type Service struct {
	client *rex.Client
}

func NewService(client *rex.Client) *Service {
	return &Service{client: client}
}

func (s *Service) Run(ctx context.Context, req Request) (Result, error) {
	if req.For > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, req.For)
		defer cancel()
	}
	result, err := s.run(ctx, req)
	if err != nil {
		return Result{}, classify(ctx, req, err)
	}
	return result, nil
}

func classify(ctx context.Context, req Request, err error) error {
	if req.For > 0 && errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return &Error{Code: ExitTimeout, Err: fmt.Errorf("--for %s ran out", req.For)}
	}
	var sendErr *Error
	if errors.As(err, &sendErr) {
		return sendErr
	}
	var exitErr *rex.ExitError
	if errors.As(err, &exitErr) {
		return &Error{Code: exitErr.ExitCode(), Err: err}
	}
	return &Error{Code: ExitRex, Err: err}
}

func (s *Service) run(ctx context.Context, req Request) (Result, error) {
	block, err := s.client.InspectBlock(ctx, req.Target, req.Pane)
	if err != nil {
		return Result{}, fmt.Errorf("resolve pane: %w", err)
	}

	stream, err := s.client.Subscribe(ctx, rex.Target{Session: block.SessionID, Server: req.Target.Server})
	if err != nil {
		return Result{}, fmt.Errorf("subscribe to events: %w", err)
	}
	defer stream.Close()

	if err := waitLive(ctx, stream); err != nil {
		return Result{}, err
	}
	stream.Discard()

	if err := s.client.Send(ctx, req.Target, req.Pane, req.Text); err != nil {
		return Result{}, fmt.Errorf("send text: %w", err)
	}
	if err := s.client.SendKey(ctx, req.Target, req.Pane, "enter"); err != nil {
		return Result{}, fmt.Errorf("send enter, the text is typed but not submitted: %w", err)
	}

	return waitStopped(ctx, stream, block.BlockID)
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

func waitStopped(ctx context.Context, stream *rex.Stream, blockID string) (Result, error) {
	started := false
	for {
		event, err := stream.Next(ctx)
		if err != nil {
			return Result{}, streamError(err)
		}
		if event.BlockID != blockID {
			continue
		}
		switch event.Kind {
		case rex.KindBlockClosed, rex.KindChildExited:
			return Result{}, &Error{Code: ExitNotFound, Err: errors.New("the pane closed or its program exited")}
		case rex.KindStatusChanged:
			if !rex.IsRoot(event.StatusID) {
				continue
			}
			if event.State == "working" {
				started = true
				continue
			}
			if started {
				return finish(event)
			}
		}
	}
}

func finish(event rex.Event) (Result, error) {
	result := Result{State: event.State, Msg: event.Msg}
	if event.State == "blocked" {
		result.Kind = event.StatusKind
	}
	if result.ExitCode() == ExitRex {
		return Result{}, &Error{Code: ExitRex, Err: fmt.Errorf("unexpected agent state %q", event.State)}
	}
	return result, nil
}

func streamError(err error) error {
	if errors.Is(err, io.EOF) {
		return &Error{Code: ExitRex, Err: errors.New("the event stream ended")}
	}
	return fmt.Errorf("read events: %w", err)
}
