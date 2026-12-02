// Package bd is the one way utena runs bd (beads). Every call gets the same
// settings, so none can reach a database or server the work settings don't name.
package bd

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/eleonorayaya/utena/internal/config"
)

var (
	ErrBadPath       = errors.New("the bd path must be an absolute path")
	ErrBadActor      = errors.New("the bd actor must be non-empty, with no whitespace and no leading '-'")
	ErrNotConfigured = errors.New("the work settings are not set up")
	ErrDenied        = errors.New("bd call refused")
)

const (
	setupHint = "run: utena config set work DIR --shared-dir DIR --port PORT"
	waitDelay = 2 * time.Second
)

// ExitError is a bd call that ended with a non-zero status.
type ExitError struct {
	Status int
	Stderr string
}

func (e *ExitError) Error() string {
	if e.Stderr == "" {
		return fmt.Sprintf("bd exited with status %d", e.Status)
	}
	return e.Stderr
}

type Exec struct {
	path string
	dir  string
	env  []string
}

// NewExec returns a runner for the bd at path (an absolute path: bd is never
// looked up here). baseEnv is the environment to start from; every BEADS_* and
// BD_* variable in it is dropped and the work settings are added.
func NewExec(path string, w config.Work, baseEnv []string) (*Exec, error) {
	if path == "" || !filepath.IsAbs(path) {
		return nil, fmt.Errorf("%w, got %q", ErrBadPath, path)
	}
	if err := w.Validate(); err != nil {
		return nil, fmt.Errorf("%w: %v; %s", ErrNotConfigured, err, setupHint)
	}
	if missing := w.Missing(); len(missing) > 0 {
		return nil, fmt.Errorf("%w: %s not set; %s", ErrNotConfigured, strings.Join(missing, ", "), setupHint)
	}
	return &Exec{path: path, dir: w.Dir, env: buildEnv(baseEnv, w)}, nil
}

func buildEnv(base []string, w config.Work) []string {
	env := make([]string, 0, len(base)+4)
	for _, kv := range base {
		name, _, _ := strings.Cut(kv, "=")
		if strings.HasPrefix(name, "BEADS_") || strings.HasPrefix(name, "BD_") {
			continue
		}
		env = append(env, kv)
	}
	return append(env,
		"DO_NOT_TRACK=1",
		"BEADS_DOLT_SHARED_SERVER=1",
		"BEADS_SHARED_SERVER_DIR="+w.SharedDir,
		"BEADS_DOLT_SERVER_PORT="+strconv.Itoa(w.Port),
	)
}

// Run runs `bd --actor ACTOR -C DIR ARGS...` and returns its stdout. ARGS
// starts with the subcommand. The caller's context sets the timeout.
func (x *Exec) Run(ctx context.Context, actor string, args []string) ([]byte, error) {
	if actor == "" || strings.HasPrefix(actor, "-") || strings.IndexFunc(actor, unicode.IsSpace) >= 0 {
		return nil, fmt.Errorf("%w, got %q", ErrBadActor, actor)
	}
	if err := deny(args); err != nil {
		return nil, err
	}
	full := append([]string{"--actor", actor, "-C", x.dir}, args...)
	cmd := exec.CommandContext(ctx, x.path, full...)
	cmd.Env = x.env
	cmd.WaitDelay = waitDelay
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return nil, fmt.Errorf("run bd: %w", ctxErr)
		}
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			return nil, &ExitError{Status: exitErr.ExitCode(), Stderr: strings.TrimSpace(stderr.String())}
		}
		return nil, fmt.Errorf("run bd: %w", err)
	}
	return stdout.Bytes(), nil
}
