package workspace

import (
	"context"
	"errors"
	"fmt"

	"github.com/eleonorayaya/utena/internal/rex"
)

func (s *Service) RunAgent(ctx context.Context, server, ws, name, prompt string, kind Kind) (string, error) {
	if !namePattern.MatchString(ws) {
		return "", usageError("WS %q must match %s", ws, namePattern)
	}
	if !namePattern.MatchString(name) {
		return "", usageError("NAME %q must match %s", name, namePattern)
	}
	target := rex.Target{Session: ws, Server: server}

	sessions, err := s.client.ListSessions(ctx, rex.Target{Server: server})
	if err != nil {
		return "", classifyStep("list", err)
	}
	if !hasSession(sessions, ws) {
		return "", &Error{Code: ExitNoHost, Err: fmt.Errorf("list: workspace %s is not running", ws)}
	}
	blocks, err := s.client.ListBlocks(ctx, target)
	if err != nil {
		return "", classifyStep("panes", err)
	}
	for _, block := range blocks {
		if block.Label == name {
			return "", &Error{Code: ExitExists, Err: fmt.Errorf("panes: %s already exists", name)}
		}
	}

	if err := kind.Prepare(ctx, s.client, target, ws); err != nil {
		return "", err
	}

	stream, err := s.client.Subscribe(ctx, target)
	if err != nil {
		return "", classifyStep("start", err)
	}
	defer stream.Close()

	script, scriptArgs := kind.Launch(ws, prompt)
	id, err := s.client.RunPane(ctx, target, name, script, scriptArgs)
	if err != nil {
		return "", classifyStep("start", err)
	}

	waitCtx, cancel := context.WithTimeout(ctx, s.limit)
	defer cancel()
	pane := Pane{Target: target, ID: id, Events: stream, Prompt: prompt}
	if err := kind.Ready(waitCtx, s.client, pane); err != nil {
		return "", readyError(ctx, waitCtx, name, id, err)
	}
	return name, nil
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
