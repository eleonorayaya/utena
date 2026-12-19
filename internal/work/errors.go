package work

import (
	"errors"

	"github.com/eleonorayaya/utena/internal/apperror"
	"github.com/eleonorayaya/utena/internal/bd"
)

func AppError(err error) error { return appError(err, false) }

func AppErrorFull(err error) error { return appError(err, true) }

func appError(err error, full bool) error {
	if err == nil {
		return nil
	}
	var app *apperror.Error
	if errors.As(err, &app) {
		return err
	}
	var panicErr *PanicError
	var rule *RuleError
	var move *MoveError
	var exitErr *bd.ExitError
	switch {
	case errors.As(err, &panicErr):
		return apperror.Wrap(apperror.Internal, "panic", err)
	case errors.As(err, &rule):
		return apperror.Wrap(apperror.Conflict, rule.Msg, err)
	case errors.Is(err, ErrInvalid), errors.Is(err, bd.ErrDenied), errors.Is(err, bd.ErrBadActor):
		return apperror.Wrap(apperror.Invalid, err.Error(), err)
	case errors.As(err, &move):
		if errors.As(move.Err, &exitErr) {
			return apperror.Wrap(apperror.Conflict, err.Error(), err)
		}
		return apperror.Wrap(apperror.Unavailable, err.Error(), err)
	case errors.As(err, &exitErr):
		msg := err.Error()
		if exitErr.Stderr != "" && !full {
			msg = exitErr.Stderr
		}
		if IsNotFound(err) {
			return apperror.Wrap(apperror.NotFound, msg, err)
		}
		return apperror.Wrap(apperror.Conflict, msg, err)
	}
	return apperror.Wrap(apperror.Unavailable, err.Error(), err)
}

func Message(err error) string {
	var app *apperror.Error
	if errors.As(AppError(err), &app) {
		return app.Message
	}
	return err.Error()
}
