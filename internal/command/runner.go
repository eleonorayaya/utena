package command

import (
	"context"
	"fmt"
)

type Runner interface {
	Run(ctx context.Context, cmd Cmd) (Result, error)
}

type Cmd struct {
	Name  string
	Args  []string
	Dir   string
	Env   []string
	Stdin []byte
}

type Result struct {
	Stdout   []byte
	Stderr   []byte
	ExitCode int
}

type ExitError struct {
	Name     string
	ExitCode int
	Stderr   string
}

func (e *ExitError) Error() string {
	if e.Stderr == "" {
		return fmt.Sprintf("%s: exit status %d", e.Name, e.ExitCode)
	}
	return fmt.Sprintf("%s: exit status %d: %s", e.Name, e.ExitCode, e.Stderr)
}
