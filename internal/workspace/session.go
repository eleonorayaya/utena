package workspace

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/eleonorayaya/utena/internal/rex"
)

const (
	stepLabelPrefix = "UTENA-STEP-"
	exitRexNotFound = 3
)

func (s *Service) withSession(ctx context.Context, server string, step func(id string) error) (err error) {
	target := rex.Target{Server: server}
	label := stepLabelPrefix + s.suffix()
	id, err := s.client.NewSession(ctx, target, label, "true", nil)
	if err != nil {
		openErr := classifyStep("open", err)
		if !errors.Is(err, rex.ErrReply) {
			return openErr
		}
		if killErr := s.client.KillSession(context.WithoutCancel(ctx), target, label); killErr != nil {
			return &Error{Code: ExitRex, Err: fmt.Errorf("%w; the session labelled %s was left: %v", openErr, label, killErr)}
		}
		return openErr
	}
	defer func() {
		closeErr := s.client.KillSession(context.WithoutCancel(ctx), target, id)
		if closeErr == nil || sessionGone(closeErr) {
			return
		}
		if err == nil {
			closed := classifyStep("close", closeErr).(*Error)
			err = &Error{Code: closed.Code, Err: fmt.Errorf("%w; session %s was left", closed.Err, id)}
			return
		}
		code := ExitRex
		var stepErr *Error
		if errors.As(err, &stepErr) {
			code = stepErr.Code
		}
		err = &Error{Code: code, Err: fmt.Errorf("%w; session %s was left", err, id)}
	}()
	return step(id)
}

func sessionGone(err error) bool {
	var exitErr *rex.ExitError
	return errors.As(err, &exitErr) && exitErr.Status == exitRexNotFound && strings.Contains(exitErr.Stderr, "not found")
}
