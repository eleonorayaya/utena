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
	ExitDone   = 0
	ExitExists = 1
	ExitUsage  = 2
	ExitNoHost = 3
	ExitRex    = 4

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
}

func NewService(client *rex.Client, files Files, suffix func() string, limit time.Duration, record *api.Client) *Service {
	return &Service{client: client, files: files, suffix: suffix, limit: limit, api: record}
}

func (s *Service) requireServer() error {
	if err := s.api.Configured(); err != nil {
		return &Error{Code: ExitUsage, Err: err}
	}
	return nil
}

func recordError(step string, err error) *Error {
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
		}
		return &Error{Code: code, Err: fmt.Errorf("%s: %s", step, apiErr.Message)}
	}
	return &Error{Code: ExitRex, Err: fmt.Errorf("%s: %w", step, err)}
}

func (s *Service) New(ctx context.Context, server, name string) (string, error) {
	if !namePattern.MatchString(name) {
		return "", &Error{Code: ExitUsage, Err: fmt.Errorf("NAME %q must match %s", name, namePattern)}
	}
	err := s.withSession(ctx, server, func(id string) error {
		if err := s.client.RunScript(ctx, rex.Target{Session: id, Server: server}, script, []string{name}); err != nil {
			return classify(name, err)
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	return "~/" + root + "/" + name + "/docs", nil
}

func classify(name string, err error) error {
	var exitErr *rex.ExitError
	if !errors.As(err, &exitErr) {
		return &Error{Code: ExitRex, Err: fmt.Errorf("create: %w", err)}
	}
	if exitErr.Status == exitScriptExists {
		return &Error{Code: ExitExists, Err: fmt.Errorf("create: workspace %s already exists", name)}
	}
	return &Error{Code: exitErr.ExitCode(), Err: fmt.Errorf("create: %w", err)}
}
