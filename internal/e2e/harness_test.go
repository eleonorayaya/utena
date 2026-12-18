// Package e2e runs the real utena binary against a real in-process server.
// It has only tests. A case registers itself from its own file with add.
package e2e

import (
	"bytes"
	"context"
	"errors"
	"net"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/bd"
	"github.com/eleonorayaya/utena/internal/config"
	"github.com/eleonorayaya/utena/internal/model"
	"github.com/eleonorayaya/utena/internal/testsupport"
)

const (
	buildTimeout = 5 * time.Minute
	// runTimeout bounds one run of the binary. It sits above clientTimeout, the CLI's own limit
	// on a call to the server, which is raised well above what a loaded machine needs.
	runTimeout    = 90 * time.Second
	clientTimeout = "60s"
	// maxParallelCases is how many cases run at once, so a full suite does not
	// start every server, database and bd process together.
	hostName = "host-a"
)

var maxParallelCases = runtime.NumCPU()

// allowedEnv are the only names a case may add with Env (CLAUDE_ENV_FILE is the one a Claude Code hook is given).
var allowedEnv = []string{"UTENA_WORKSPACE", "UTENA_AGENT", "UTENA_AGENT_TOKEN", "UTENA_TIMEOUT", "CLAUDE_ENV_FILE"}

// serverEnv are the only names a case may give one run of a server command with RunServer.
var serverEnv = []string{"UTENA_SQLITE", "UTENA_DATABASE_URL", "UTENA_WORK_DIR", "UTENA_WORK_SERVE_ADDR"}

type testCase struct {
	name     string
	settings testsupport.Settings
	run      func(t *testing.T, e *env)
}

var (
	casesMu sync.Mutex
	cases   []testCase
)

// add registers a case. Call it from an init function in the case's own file.
func add(name string, run func(t *testing.T, e *env)) {
	casesMu.Lock()
	defer casesMu.Unlock()
	cases = append(cases, testCase{name: name, run: run})
}

// addLog registers a case that runs in log mode: its callers act on items without the grants
// enforce, the default, would need, and what it tests is a state rule, not a check.
func addLog(name string, run func(t *testing.T, e *env)) {
	casesMu.Lock()
	defer casesMu.Unlock()
	cases = append(cases, testCase{name: name, settings: testsupport.Settings{Permissions: "log"}, run: run})
}

// addModes registers a case twice, once for a server in log mode and once in enforce mode.
func addModes(name string, run func(t *testing.T, e *env, enforce bool)) {
	for _, mode := range []string{"log", "enforce"} {
		casesMu.Lock()
		cases = append(cases, testCase{
			name:     name + " [" + mode + "]",
			settings: testsupport.Settings{Permissions: mode},
			run:      func(t *testing.T, e *env) { run(t, e, mode == "enforce") },
		})
		casesMu.Unlock()
	}
}

// Result is what one run of the binary did.
type Result struct {
	Code           int
	Stdout, Stderr string
}

// env is one case's world: a server of its own and a scratch directory.
type env struct {
	t      *testing.T
	bin    string
	Server *testsupport.UtenaServer
	// Shim is the bd the server calls; Shim.Calls() is what the CLI caused.
	Shim *bd.Shim
	// Log is what the server logged.
	Log     *testsupport.LogBuffer
	tmp     string
	extra   map[string]string
	hooks   int
	noToken bool
	// rexDir, when set, is put first on the child's PATH, so a case can supply its own rex.
	rexDir string
}

// Env adds one variable to the child's environment. Only the names in allowedEnv are accepted.
func (e *env) Env(key, value string) {
	e.t.Helper()
	require.Contains(e.t, allowedEnv, key, "the harness does not pass %s to the CLI", key)
	e.extra[key] = value
}

// Run runs the binary with no input.
func (e *env) Run(args ...string) Result { return e.RunIn("", args...) }

// RunServer runs a command that the owner runs on the server's host, with vars (names from serverEnv)
// added to the child's environment for this run only.
func (e *env) RunServer(vars map[string]string, args ...string) Result {
	e.t.Helper()
	for k, v := range vars {
		require.Contains(e.t, serverEnv, k, "the harness does not pass %s to a server command", k)
		e.extra[k] = v
	}
	defer func() {
		for k := range vars {
			delete(e.extra, k)
		}
	}()
	return e.RunIn("", args...)
}

// RunIn runs the binary with stdin.
func (e *env) RunIn(stdin string, args ...string) Result {
	e.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), runTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, e.bin, args...)
	cmd.Env = e.childEnv()
	cmd.Dir = e.tmp
	cmd.WaitDelay = 2 * time.Second
	cmd.Stdin = strings.NewReader(stdin)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	res := Result{Stdout: stdout.String(), Stderr: stderr.String()}
	var exit *exec.ExitError
	switch {
	case err == nil:
	case errors.As(err, &exit):
		res.Code = exit.ExitCode()
	default:
		e.t.Fatalf("run %v: %v", args, err)
	}
	require.NoError(e.t, ctx.Err(), "run %v timed out", args)
	return res
}

// childEnv is the whole environment of the child. Nothing comes from os.Environ except PATH,
// which norex has already pointed at stubs for rex and bd (a case may put its own rex first).
func (e *env) childEnv() []string {
	out := []string{
		"PATH=" + e.path(),
		"HOME=" + e.tmp,
		"XDG_CONFIG_HOME=" + e.tmp,
		config.EnvConfig + "=" + e.configPath(),
		"DO_NOT_TRACK=1",
	}
	if !e.noToken {
		out = append(out, config.EnvToken+"="+testsupport.Token)
	}
	vars := map[string]string{"UTENA_TIMEOUT": clientTimeout}
	for k, v := range e.extra {
		vars[k] = v
	}
	keys := make([]string, 0, len(vars))
	for k := range vars {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for _, k := range keys {
		out = append(out, k+"="+vars[k])
	}
	return out
}

// path is the child's PATH: the case's rexDir, if it set one, and then norex's.
func (e *env) path() string {
	if e.rexDir == "" {
		return os.Getenv("PATH")
	}
	return e.rexDir + string(os.PathListSeparator) + os.Getenv("PATH")
}

func (e *env) configPath() string { return filepath.Join(e.tmp, "config.json") }

// BdCall is the argument list bd gets for a command run as actor in the work directory.
func (e *env) BdCall(actor string, args ...string) []string {
	return append([]string{"--actor", actor, "-C", e.Server.Work.Settings.Dir}, args...)
}

// BdCalls lists every call bd got, each as its argument list.
func (e *env) BdCalls() [][]string {
	var out [][]string
	for _, c := range e.Shim.Calls() {
		out = append(out, c.Args)
	}
	return out
}

// Project makes a project on the server's seeded host.
func (e *env) Project(name string) {
	e.t.Helper()
	res := e.Run("project", "new", name)
	require.Equal(e.t, 0, res.Code, "project new %s: %s", name, res.Stderr)
}

// build compiles the CLI once, into dir, and returns the binary's path.
func build(t *testing.T, dir string) string {
	t.Helper()
	bin := filepath.Join(dir, "utena")
	rel, err := filepath.Rel(dir, bin)
	require.NoError(t, err)
	require.False(t, strings.HasPrefix(rel, ".."), "the binary must lie in %s", dir)
	ctx, cancel := context.WithTimeout(context.Background(), buildTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "go", "build", "-o", bin, "./cmd/utena")
	cmd.Dir = filepath.Dir(goEnv["GOMOD"])
	cmd.Env = append(os.Environ(), "GOCACHE="+goEnv["GOCACHE"], "GOMODCACHE="+goEnv["GOMODCACHE"], "GOPATH="+goEnv["GOPATH"])
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, "go build: %s", out)
	return bin
}

func newEnv(t *testing.T, bin string, settings testsupport.Settings) *env {
	t.Helper()
	logs := &testsupport.LogBuffer{}
	settings.Log = logs
	srv := testsupport.NewUtenaServerWith(t, settings)
	u, err := url.Parse(srv.URL)
	require.NoError(t, err)
	ip := net.ParseIP(u.Hostname())
	require.True(t, ip != nil && ip.IsLoopback(), "the server must be on loopback, not %s", srv.URL)
	require.NoError(t, srv.DB.Gorm().Create(&model.Host{Name: hostName, Endpoint: "e2e"}).Error)
	e := &env{t: t, bin: bin, Server: srv, Shim: srv.Work.Shim, Log: logs, tmp: t.TempDir(), extra: map[string]string{}}
	cfg := config.Config{Client: config.Client{Server: srv.URL, Host: hostName}}
	require.NoError(t, config.Save(e.configPath(), cfg))
	return e
}

// TestE2E builds the CLI once and runs every registered case against it, in parallel.
func TestE2E(t *testing.T) {
	dir := t.TempDir()
	bin := build(t, dir)
	require.NotEmpty(t, cases, "no e2e cases are registered")
	slots := make(chan struct{}, maxParallelCases)
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			slots <- struct{}{}
			defer func() { <-slots }()
			c.run(t, newEnv(t, bin, c.settings))
		})
	}
}
