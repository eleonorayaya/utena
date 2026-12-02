package bd

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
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
	ErrServerDown    = errors.New("the work server is not running")
)

const (
	Database = "ut"
	Prefix   = "ut"

	unreachable = "Dolt server unreachable"
)

const (
	setupHint = "override with: utena config set work [DIR] [--shared-dir DIR] [--port PORT]"
	waitDelay = 2 * time.Second
)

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
	path        string
	dir         string
	sharedDir   string
	port        int
	initTimeout time.Duration
	env         []string
}

type ServerDownError struct {
	Dir         string
	SharedDir   string
	Port        int
	Initialised bool
}

func (e *ServerDownError) Is(target error) bool { return target == ErrServerDown }

func shellSafe(r rune) bool {
	switch {
	case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		return true
	}
	return strings.ContainsRune("_@%+=:,./-", r)
}

func shellWord(s string) string {
	safe := s != ""
	for _, r := range s {
		if !shellSafe(r) {
			safe = false
		}
	}
	if safe {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", "'\\''") + "'"
}

func (e *ServerDownError) Command() string {
	dir := shellWord(e.Dir)
	vars := fmt.Sprintf("BEADS_DOLT_SHARED_SERVER=1 BEADS_SHARED_SERVER_DIR=%s BEADS_DOLT_SERVER_PORT=%d DO_NOT_TRACK=1", shellWord(e.SharedDir), e.Port)
	if e.Initialised {
		return fmt.Sprintf("cd %s && %s bd dolt start", dir, vars)
	}
	return fmt.Sprintf("mkdir -p %s && cd %s && %s bd init --server --prefix %s --stealth --skip-hooks --skip-agents", dir, dir, vars, Prefix)
}

func (e *ServerDownError) Error() string {
	lead := "run"
	if !e.Initialised {
		lead = "run once"
	}
	return fmt.Sprintf("the work server is not running on 127.0.0.1:%d; utena doesn't start it. %s: %s", e.Port, lead, e.Command())
}

func (x *Exec) StartCommand() string {
	return x.DownError().(*ServerDownError).Command()
}

func (x *Exec) DownError() error {
	_, err := os.Stat(filepath.Join(x.dir, ".beads", "metadata.json"))
	return &ServerDownError{Dir: x.dir, SharedDir: x.sharedDir, Port: x.port, Initialised: err == nil}
}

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
	return &Exec{path: path, dir: w.Dir, sharedDir: w.SharedDir, port: w.Port, initTimeout: w.InitTimeoutValue(), env: buildEnv(baseEnv, w)}, nil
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

func (x *Exec) Run(ctx context.Context, actor string, args []string) ([]byte, error) {
	if actor == "" || strings.HasPrefix(actor, "-") || strings.IndexFunc(actor, unicode.IsSpace) >= 0 {
		return nil, fmt.Errorf("%w, got %q", ErrBadActor, actor)
	}
	if err := deny(args); err != nil {
		return nil, err
	}
	full := append([]string{"--actor", actor, "-C", x.dir}, args...)
	cmd := exec.CommandContext(ctx, x.path, full...)
	return x.execute(ctx, cmd)
}

func (x *Exec) Init(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, x.initTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, x.path, "init", "--server", "--external", "--database", Database, "--prefix", Prefix, "--stealth", "--skip-hooks", "--skip-agents")
	cmd.Dir = x.dir
	_, err := x.execute(ctx, cmd)
	return err
}

func (x *Exec) execute(ctx context.Context, cmd *exec.Cmd) ([]byte, error) {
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
			text := strings.TrimSpace(stderr.String())
			if strings.Contains(text, unreachable) {
				return nil, x.DownError()
			}
			return nil, &ExitError{Status: exitErr.ExitCode(), Stderr: text}
		}
		return nil, fmt.Errorf("run bd: %w", err)
	}
	return stdout.Bytes(), nil
}
