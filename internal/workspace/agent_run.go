package workspace

import (
	"context"
	"errors"
	"fmt"

	"github.com/eleonorayaya/utena/internal/api"

	"github.com/eleonorayaya/utena/internal/rex"
)

func (s *Service) RunAgent(ctx context.Context, server, ws, name, prompt string, kind Kind, opts LaunchOptions, tags []string) (string, error) {
	if err := kind.CheckOptions(opts); err != nil {
		return "", err
	}
	kind, err := s.bind(ctx, kind, server)
	if err != nil {
		return "", err
	}
	target, err := s.preparePane(ctx, server, ws, name)
	if err != nil {
		return "", err
	}

	if err := s.requireServer(); err != nil {
		return "", err
	}
	if _, err := s.api.GetWorkspace(ctx, ws); err != nil {
		if notFoundErr(err) {
			return "", &Error{Code: ExitNoHost, Err: fmt.Errorf("server: workspace %s is not on the utena server", ws)}
		}
		return "", serverError("server", err)
	}

	if err := kind.Prepare(ctx, s.client, target, ws); err != nil {
		return "", err
	}

	conversation := kind.NewID()
	req := api.CreateAgentRequest{Name: name, Kind: kind.Name(), Launch: opts.JSON(), Tags: tags}
	if conversation != "" {
		req.ConversationID = &conversation
	}
	if _, err := s.api.AddAgent(ctx, ws, req); err != nil {
		return "", serverError("server", err)
	}

	stream, err := s.client.Subscribe(ctx, target)
	if err != nil {
		return "", s.undoRecord(ctx, target, ws, name, classifyStep("start", err))
	}
	defer stream.Close()

	script, scriptArgs := kind.Launch(ws, name, prompt, conversation, opts)
	id, err := s.client.RunPane(ctx, target, name, script, scriptArgs)
	if err != nil {
		return "", s.undoRecord(ctx, target, ws, name, classifyStep("start", err))
	}

	waitCtx, cancel := context.WithTimeout(ctx, s.limit)
	defer cancel()
	pane := Pane{Target: target, ID: id, Events: stream, Prompt: prompt}
	if err := kind.Ready(waitCtx, s.client, pane); err != nil {
		return "", readyError(ctx, waitCtx, name, id, err)
	}
	return name, nil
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
