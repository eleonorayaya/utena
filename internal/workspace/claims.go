package workspace

import (
	"context"
	"errors"
	"fmt"
)

type Claims interface {
	AgentClaims(ctx context.Context, ws string, names []string) (held map[string][]string, mark string, err error)
	Guard(ctx context.Context, ws string) error
	ReleaseAgent(ctx context.Context, ws, name string) error
	HandBack(ctx context.Context, ws string) error
}

func guardError(err error) error {
	var wsErr *Error
	if errors.As(err, &wsErr) {
		return err
	}
	return &Error{Code: ExitRex, Err: fmt.Errorf("guard: %w", err)}
}
