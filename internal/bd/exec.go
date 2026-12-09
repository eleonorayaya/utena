package bd

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/eleonorayaya/utena/internal/apperror"
	"github.com/eleonorayaya/utena/internal/config"
)

var (
	ErrBadPath       = errors.New("the bd path must be an absolute path")
	ErrBadActor      = errors.New("the bd actor must be non-empty, with no whitespace and no leading '-'")
	ErrNotConfigured = errors.New("the work settings are not set up")
	ErrDenied        = errors.New("bd call refused")
	ErrServerDown    = errors.New("the work database server is not reachable")
)

const waitDelay = 2 * time.Second

const (
	Database = "ut"
	Prefix   = "ut"

	unreachable = "Dolt server unreachable"
)

type ExitError struct {
	Status int
	Stderr string
	Code   string
}

func (e *ExitError) Error() string {
	if e.Stderr == "" {
		return fmt.Sprintf("bd exited with status %d", e.Status)
	}
	return e.Stderr
}

type Exec struct {
	path        string
	pathErr     error
	dir         string
	sharedDir   string
	host        string
	port        int
	timeout     time.Duration
	initTimeout time.Duration
	env         []string
	dial        func(ctx context.Context, addr string) error
	mu          sync.Mutex
}

type ServerDownError struct {
	Host string
	Port int
}

func (e *ServerDownError) Is(target error) bool { return target == ErrServerDown }

func (e *ServerDownError) Error() string {
	return fmt.Sprintf("the work database server is not reachable at %s", net.JoinHostPort(e.Host, strconv.Itoa(e.Port)))
}

func NewExec(path string, w config.Work, baseEnv []string, dial func(ctx context.Context, addr string) error) (*Exec, error) {
	if err := w.Validate(); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrNotConfigured, err)
	}
	if missing := w.Missing(); len(missing) > 0 {
		return nil, fmt.Errorf("%w: %s not set", ErrNotConfigured, strings.Join(missing, ", "))
	}
	if w.Host == "" {
		w.Host = config.DefaultWorkHost
	}
	x := &Exec{path: path, dir: w.Dir, sharedDir: w.SharedDir, host: w.Host, port: w.Port, timeout: w.TimeoutValue(), initTimeout: w.InitTimeoutValue(), env: buildEnv(baseEnv, w), dial: dial}
	switch {
	case path == "":
		x.pathErr = apperror.New(apperror.Unavailable, "bd was not found on the server's host")
	case !filepath.IsAbs(path):
		x.pathErr = apperror.Wrap(apperror.Unavailable, fmt.Sprintf("bd cannot be used: got %q", path), ErrBadPath)
	}
	return x, nil
}

func (x *Exec) Env() []string { return slices.Clone(x.env) }

func (x *Exec) down() error { return &ServerDownError{Host: x.host, Port: x.port} }

func (x *Exec) metadata() string { return filepath.Join(x.dir, ".beads", "metadata.json") }

// ServerRetryInterval is the pause between dial attempts in WaitForServer.
const ServerRetryInterval = time.Second

// Addr is the host:port of the work database server.
func (x *Exec) Addr() string { return net.JoinHostPort(x.host, strconv.Itoa(x.port)) }

// WaitForServer dials the work database server until it answers, pausing
// ServerRetryInterval between attempts with sleep, which returns early with the
// context's error when the context ends. onFirstFail is called once, after the
// first failed attempt; waited reports whether it was. A missing or unusable bd
// and a nil dial fail at once, as Prepare does.
func (x *Exec) WaitForServer(ctx context.Context, sleep func(context.Context, time.Duration) error, onFirstFail func()) (waited bool, err error) {
	if x.pathErr != nil {
		return false, x.pathErr
	}
	if x.dial == nil {
		return false, apperror.New(apperror.Unavailable, "no way to reach the work database server")
	}
	for {
		dialCtx, cancel := context.WithTimeout(ctx, x.timeout)
		dialErr := x.dial(dialCtx, x.Addr())
		cancel()
		if dialErr == nil {
			return waited, nil
		}
		if err := ctx.Err(); err != nil {
			return waited, err
		}
		if !waited {
			waited = true
			onFirstFail()
		}
		if err := sleep(ctx, ServerRetryInterval); err != nil {
			return waited, err
		}
	}
}

func (x *Exec) Prepare(ctx context.Context) error {
	if x.pathErr != nil {
		return x.pathErr
	}
	x.mu.Lock()
	defer x.mu.Unlock()
	if _, err := os.Stat(x.metadata()); err == nil {
		return x.ensureRepo(ctx)
	}
	if x.dial == nil {
		return apperror.New(apperror.Unavailable, "no way to reach the work database server")
	}
	dialCtx, cancel := context.WithTimeout(ctx, x.timeout)
	defer cancel()
	if err := x.dial(dialCtx, net.JoinHostPort(x.host, strconv.Itoa(x.port))); err != nil {
		return x.down()
	}
	if err := os.MkdirAll(x.dir, 0o700); err != nil {
		return apperror.Wrap(apperror.Unavailable, fmt.Sprintf("create the work directory: %v", err), err)
	}
	if err := x.Init(ctx); err != nil {
		x.discard()
		var down *ServerDownError
		if errors.As(err, &down) {
			return err
		}
		return apperror.Wrap(apperror.Unavailable, fmt.Sprintf("prepare the work database: %v", err), err)
	}
	data, err := os.ReadFile(x.metadata())
	if err != nil {
		x.discard()
		return apperror.Wrap(apperror.Unavailable, fmt.Sprintf("read the work database settings: %v", err), err)
	}
	var info struct {
		Database string `json:"dolt_database"`
	}
	if err := json.Unmarshal(data, &info); err != nil {
		x.discard()
		return apperror.Wrap(apperror.Unavailable, fmt.Sprintf("read the work database settings: %v", err), err)
	}
	if info.Database != Database {
		x.discard()
		return apperror.New(apperror.Unavailable, fmt.Sprintf("the work database is not %s", Database))
	}
	return nil
}

func (x *Exec) ensureRepo(ctx context.Context) error {
	if err := x.git(ctx, "rev-parse", "--git-dir"); err == nil {
		return nil
	}
	for _, args := range [][]string{{"init", "--quiet"}, {"config", "beads.role", "maintainer"}} {
		if err := x.git(ctx, args...); err != nil {
			return apperror.Wrap(apperror.Unavailable, fmt.Sprintf("make the work directory a git repository: %v", err), err)
		}
	}
	return nil
}

func (x *Exec) git(ctx context.Context, args ...string) error {
	ctx, cancel := context.WithTimeout(ctx, x.timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = x.dir
	cmd.Env = x.env
	cmd.WaitDelay = waitDelay
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("git %s: %w: %s", args[0], err, strings.TrimSpace(string(out)))
	}
	return nil
}

func checkActor(actor string) error {
	if actor == "" || strings.HasPrefix(actor, "-") || strings.IndexFunc(actor, unicode.IsSpace) >= 0 {
		return fmt.Errorf("%w, got %q", ErrBadActor, actor)
	}
	return nil
}

func (x *Exec) discard() { _ = os.RemoveAll(filepath.Join(x.dir, ".beads")) }

func (x *Exec) Run(ctx context.Context, actor string, args []string) ([]byte, error) {
	if err := checkActor(actor); err != nil {
		return nil, err
	}
	if err := deny(args); err != nil {
		return nil, err
	}
	if err := x.Prepare(context.WithoutCancel(ctx)); err != nil {
		return nil, err
	}
	full := append([]string{"--actor", actor, "-C", x.dir}, args...)
	cmd := exec.CommandContext(ctx, x.path, full...)
	return x.execute(ctx, cmd)
}

func (x *Exec) Init(ctx context.Context) error {
	if x.pathErr != nil {
		return x.pathErr
	}
	ctx, cancel := context.WithTimeout(ctx, x.initTimeout)
	defer cancel()
	args := []string{"init", "--server", "--external", "--database", Database, "--prefix", Prefix, "--stealth", "--skip-hooks", "--skip-agents"}
	if x.host != config.DefaultWorkHost {
		args = append(args, "--server-host", x.host)
	}
	cmd := exec.CommandContext(ctx, x.path, args...)
	cmd.Dir = x.dir
	_, err := x.execute(ctx, cmd)
	return err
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
				return nil, x.down()
			}
			return nil, &ExitError{Status: exitErr.ExitCode(), Stderr: text}
		}
		return nil, fmt.Errorf("run bd: %w", err)
	}
	return stdout.Bytes(), nil
}
