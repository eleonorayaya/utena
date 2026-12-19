package workspace

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"time"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/apperror"
	"github.com/eleonorayaya/utena/internal/rex"
)

const (
	ExitDone      = 0
	ExitExists    = 1
	ExitUsage     = 2
	ExitNoHost    = 3
	ExitRex       = 4
	ExitForbidden = 20

	exitScriptExists = 9
	root             = "utena/workspaces"
)

const script = `cd "$HOME" || exit 1
[ -d "utena/workspaces/$1/docs" ] && exit 9
mkdir -p "utena/workspaces/$1/docs" || exit 1`

var namePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,62}$`)

type Error struct {
	Code int
	Err  error
}

func (e *Error) Error() string { return e.Err.Error() }

func (e *Error) Unwrap() error { return e.Err }

type Service struct {
	client *rex.Client
	files  Files
	suffix func() string
	limit  time.Duration
	api    *api.Client
	local  Local
	// StuckAfter is how long a silent pane may stay silent before a turn is called stuck.
	// Zero is DefaultStuck; a negative value turns the check off. Tests set it to run fast.
	StuckAfter time.Duration
	// Caller is who the agents' reports go to: WS.NAME for an agent, person:NAME for a person, or
	// empty when unknown. Agent new and agent send write it as the agent's parent.
	Caller string
}

func (s *Service) stuckAfter() time.Duration {
	switch {
	case s.StuckAfter == 0:
		return DefaultStuck
	case s.StuckAfter < 0:
		return 0
	}
	return s.StuckAfter
}

func NewService(client *rex.Client, files Files, suffix func() string, limit time.Duration, utena *api.Client, local Local) *Service {
	return &Service{client: client, files: files, suffix: suffix, limit: limit, api: utena, local: local}
}

func (s *Service) requireServer() error {
	if err := s.api.Configured(); err != nil {
		return &Error{Code: configuredExit(err), Err: err}
	}
	return nil
}

func configuredExit(err error) int {
	var coded interface{ ExitCode() int }
	if errors.As(err, &coded) {
		return coded.ExitCode()
	}
	return ExitUsage
}

func serverError(step string, err error) *Error {
	var apiErr *api.Error
	if errors.As(err, &apiErr) {
		code := ExitRex
		switch apiErr.Category {
		case apperror.Conflict:
			code = ExitExists
		case apperror.Invalid:
			code = ExitUsage
		case apperror.NotFound:
			code = ExitNoHost
		case apperror.Forbidden:
			code = ExitForbidden
		}
		return &Error{Code: code, Err: fmt.Errorf("%s: %s", step, apiErr.Message)}
	}
	return &Error{Code: ExitRex, Err: fmt.Errorf("%s: %w", step, err)}
}

func (s *Service) New(ctx context.Context, server, host, name string) (string, error) {
	if !namePattern.MatchString(name) {
		return "", &Error{Code: ExitUsage, Err: fmt.Errorf("NAME %q must match %s", name, namePattern)}
	}
	if err := s.requireServer(); err != nil {
		return "", err
	}
	if _, err := s.api.AddWorkspace(ctx, name, host); err != nil {
		return "", serverError("server", err)
	}
	err := s.withSession(ctx, server, func(id string) error {
		target := rex.Target{Session: id, Server: server}
		err := s.client.RunScript(ctx, target, script, []string{name})
		if err == nil {
			return nil
		}
		var exitErr *rex.ExitError
		if errors.As(err, &exitErr) && exitErr.Status == exitScriptExists {
			return s.importAgents(ctx, target, name)
		}
		return classify(err)
	})
	if err != nil {
		return "", s.undoWorkspaceRow(ctx, name, err)
	}
	return "~/" + root + "/" + name + "/docs", nil
}

func (s *Service) undoWorkspaceRow(ctx context.Context, name string, cause error) error {
	err := s.api.RemoveWorkspace(context.WithoutCancel(ctx), name)
	if err == nil || notFoundErr(err) {
		return cause
	}
	return &Error{Code: codeOf(cause), Err: fmt.Errorf("%w; the utena server's row for %s was left: %v; workspace rm %s clears it", cause, name, err, name)}
}

func codeOf(err error) int {
	var wsErr *Error
	if errors.As(err, &wsErr) {
		return wsErr.Code
	}
	return ExitRex
}

func classify(err error) error {
	var exitErr *rex.ExitError
	if !errors.As(err, &exitErr) {
		return &Error{Code: ExitRex, Err: fmt.Errorf("create: %w", err)}
	}
	return &Error{Code: clampStatus(exitErr.ExitCode()), Err: fmt.Errorf("create: %w", err)}
}

// clampStatus keeps a status of a script or of rex that the CLI's exit codes already
// mean (1 to 4) and turns any other into ExitRex, so a script's own number (8, 9, 20,
// ...) never leaks out as an exit code of utena: 5 and above belong to agent turns,
// and 20 is kept free for refusals by the permission model.
func clampStatus(status int) int {
	if status >= ExitExists && status <= ExitRex {
		return status
	}
	return ExitRex
}
