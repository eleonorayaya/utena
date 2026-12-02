package workspace

import (
	"context"
	"errors"
	"fmt"

	"github.com/eleonorayaya/utena/internal/rex"
)

const startScript = `cd "$HOME/utena/workspaces/$1" && exec "${SHELL:-/bin/sh}"`

const startCheckScript = `[ -d "$HOME/utena/workspaces/$1/docs" ] || exit 8`

func (s *Service) Start(ctx context.Context, target rex.Target, name string) (string, error) {
	if !namePattern.MatchString(name) {
		return "", usageError("WS %q must match %s", name, namePattern)
	}
	target = rex.Target{Server: target.Server}

	sessions, err := s.client.ListSessions(ctx, target)
	if err != nil {
		return "", classifyStep("list", err)
	}
	for _, session := range sessions {
		if session.Label == name {
			return "", &Error{Code: ExitExists, Err: fmt.Errorf("list: workspace %s is already running", name)}
		}
	}

	id, err := s.client.NewSession(ctx, target, name, startScript, []string{name})
	if err != nil {
		if !errors.Is(err, rex.ErrReply) {
			return "", classifyStep("start", err)
		}
		if killErr := s.client.KillSession(ctx, target, name); killErr != nil {
			return "", &Error{Code: ExitRex, Err: fmt.Errorf("start: %w; the session labelled %s was left: %v", err, name, killErr)}
		}
		return "", &Error{Code: ExitRex, Err: fmt.Errorf("start: %w", err)}
	}

	err = s.client.RunScript(ctx, rex.Target{Session: id, Server: target.Server}, startCheckScript, []string{name})
	if err == nil {
		return name, nil
	}
	checkErr := classifyCheck(name, err)
	if killErr := s.client.KillSession(ctx, target, id); killErr != nil {
		return "", &Error{Code: ExitRex, Err: fmt.Errorf("%w; session %s was left: %v", checkErr, id, killErr)}
	}
	return "", checkErr
}

func classifyCheck(name string, err error) error {
	var exitErr *rex.ExitError
	if errors.As(err, &exitErr) && exitErr.Status == exitScriptNoWorkspace {
		return &Error{Code: ExitNoHost, Err: fmt.Errorf("check: workspace %s not found", name)}
	}
	return classifyStep("check", err)
}

func classifyStep(step string, err error) error {
	var exitErr *rex.ExitError
	if !errors.As(err, &exitErr) {
		return &Error{Code: ExitRex, Err: fmt.Errorf("%s: %w", step, err)}
	}
	return &Error{Code: exitErr.ExitCode(), Err: fmt.Errorf("%s: %w", step, err)}
}
