package rex

import (
	"context"
	"io"
	"strings"
)

type Runner interface {
	Run(ctx context.Context, args []string) ([]byte, error)
	RunInteractive(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) error
	Start(ctx context.Context, args []string) (Process, error)
}

type Process interface {
	PID() int
	Next(ctx context.Context) ([]byte, error)
	Discard()
	Close()
}

type ExitError struct {
	Status int
	Stderr string
}

func (e *ExitError) Error() string {
	msg := strings.TrimSpace(e.Stderr)
	if msg == "" {
		return "rex exited with an error"
	}
	return msg
}

func (e *ExitError) ExitCode() int {
	switch e.Status {
	case 2:
		return 2
	case 3:
		return 3
	default:
		return 4
	}
}
