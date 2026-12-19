package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"runtime/debug"
	"syscall"
	"time"

	"github.com/charmbracelet/x/term"
	"github.com/spf13/cobra"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/config"
	"github.com/eleonorayaya/utena/internal/osfiles"
	"github.com/eleonorayaya/utena/internal/rex"
	"github.com/eleonorayaya/utena/internal/workspace"
)

type environment struct {
	lookup           func(string) (string, bool)
	userConfigDir    func() (string, error)
	userCacheDir     func() (string, error)
	userHomeDir      func() (string, error)
	lookPath         func(string) (string, error)
	dial             func(ctx context.Context, addr string) error
	sleep            func(ctx context.Context, d time.Duration) error
	exec             func(dir, path string, argv, env []string) error
	environ          func() []string
	stdin            io.Reader
	provider         *http.Client
	now              func() time.Time
	openURL          func(string) error
	loginWait        time.Duration
	watchInterval    time.Duration
	watchPollTimeout time.Duration
	isTerminal       func() bool
}

const (
	defaultLoginWait        = 5 * time.Minute
	defaultWatchInterval    = 5 * time.Second
	defaultWatchPollTimeout = 30 * time.Second
)

func (e environment) providerClient() *http.Client {
	if e.provider == nil {
		return &http.Client{}
	}
	return e.provider
}

func (e environment) clock() func() time.Time {
	if e.now == nil {
		return time.Now
	}
	return e.now
}

func (e environment) loginWaitValue() time.Duration {
	if e.loginWait == 0 {
		return defaultLoginWait
	}
	return e.loginWait
}

func (e environment) watchIntervalValue() time.Duration {
	if e.watchInterval == 0 {
		return defaultWatchInterval
	}
	return e.watchInterval
}

func (e environment) watchPollTimeoutValue() time.Duration {
	if e.watchPollTimeout == 0 {
		return defaultWatchPollTimeout
	}
	return e.watchPollTimeout
}

func osEnvironment(stdin io.Reader) environment {
	return environment{lookup: os.LookupEnv, userConfigDir: os.UserConfigDir, userCacheDir: os.UserCacheDir, userHomeDir: os.UserHomeDir, lookPath: exec.LookPath, dial: dialTCP, sleep: sleepContext, exec: execIn, environ: os.Environ, stdin: stdin, openURL: openBrowser, isTerminal: stdioIsTerminal}
}

func stdioIsTerminal() bool {
	return term.IsTerminal(os.Stdin.Fd()) && term.IsTerminal(os.Stdout.Fd())
}

func execIn(dir, path string, argv, env []string) error {
	if err := os.Chdir(dir); err != nil {
		return err
	}
	return syscall.Exec(path, argv, env)
}

func sleepContext(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func dialTCP(ctx context.Context, addr string) error {
	var d net.Dialer
	conn, err := d.DialContext(ctx, "tcp", addr)
	if err != nil {
		return err
	}
	return conn.Close()
}

type services struct {
	workspace *workspace.Service
	rex       *rex.Client
	utena     *api.Client
}

func main() {
	client := rex.NewClient(rex.NewExec(rexBinary(os.LookupEnv)))
	utena := newUtenaClient(osEnvironment(nil))
	ctx, stop := newContext(context.Background())
	svc := workspace.NewService(client, osfiles.OS{}, randomSuffix, readyLimit, utena, localHome())
	// A bad identity in the environment is reported by the commands that need it (agent new, agent send).
	svc.Caller, _ = callerPrincipal(osEnvironment(nil), api.OSUsername())
	code := run(ctx, os.Args[1:], os.Stdout, os.Stderr, services{workspace: svc, rex: client, utena: utena})
	stop()
	os.Exit(code)
}

// callerPrincipal is who the session is: WS.NAME in an agent's pane, person:USER for a person
// (USER is the name of the OS user, empty when unknown), or "" when that is unknown too.
func callerPrincipal(env environment, user string) (string, error) {
	who, err := sessionCaller(env)
	switch {
	case err != nil:
		return "", err
	case who.ws != "":
		return who.ws + "." + who.agent, nil
	case user != "":
		return "person:" + user, nil
	}
	return "", nil
}

// rexBinary is the rex is the rex utena runs: UTENA_REX when set (a launch script sets it to
// the real rex for an agent whose PATH has a refusing stub), else rex from PATH.
func rexBinary(lookup func(string) (string, bool)) string {
	if path, ok := lookup("UTENA_REX"); ok && path != "" {
		return path
	}
	return "rex"
}

func localHome() workspace.Local {
	home, _ := os.UserHomeDir()
	return workspace.Local{Home: home}
}

func newUtenaClient(env environment) *api.Client {
	path, err := config.Path(env.lookup, env.userConfigDir)
	if err != nil {
		return api.NewUnsetClient(err)
	}
	var cfg config.Config
	cfg.Client.Defaults()
	if _, err := config.Load(path, &cfg); err != nil {
		return api.NewUnsetClient(fmt.Errorf("%s: %w", path, err))
	}
	cfg.Client.ApplyEnv(env.lookup)
	if err := cfg.Client.Validate(); err != nil {
		return api.NewUnsetClient(err)
	}
	client, err := buildUtenaClient(env, path, cfg.Client)
	if err != nil {
		return api.NewUnsetClient(err)
	}
	return client
}

func newContext(parent context.Context) (context.Context, context.CancelFunc) {
	return signal.NotifyContext(parent, shutdownSignals...)
}

var shutdownSignals = []os.Signal{os.Interrupt, syscall.SIGTERM, syscall.SIGHUP}

func randomSuffix() string {
	b := make([]byte, 4)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

const (
	readyLimit = 30 * time.Second
)

type exitCodeError struct{ code int }

func (e *exitCodeError) Error() string { return fmt.Sprintf("exit %d", e.code) }

func run(ctx context.Context, args []string, stdout, stderr io.Writer, svc services) int {
	return runWithEnvironment(ctx, args, stdout, stderr, svc, osEnvironment(os.Stdin))
}

func runWithEnvironment(ctx context.Context, args []string, stdout, stderr io.Writer, svc services, env environment) int {
	root := newRoot(stdout, stderr, svc, env)
	root.SetArgs(args)
	cmd, err := root.ExecuteContextC(ctx)
	if err == nil {
		return workspace.ExitDone
	}
	var codeErr *exitCodeError
	if errors.As(err, &codeErr) {
		return codeErr.code
	}
	printf(stderr, "utena: %v\nRun '%s --help' for usage.\n", err, cmd.CommandPath())
	return workspace.ExitUsage
}

func newRoot(stdout, stderr io.Writer, svc services, env environment) *cobra.Command {
	root := &cobra.Command{
		Use:           "utena",
		Short:         "Drive coding agents that run in Rex panes",
		Long:          rootLong,
		Version:       buildVersion(),
		SilenceErrors: true,
		SilenceUsage:  true,
	}
	root.SetOut(stdout)
	root.SetErr(stderr)
	lookup := hostLookup{stderr: stderr, env: env}
	claims := &claimHook{utena: svc.utena}
	root.AddCommand(newWorkspace(stderr, svc.workspace, lookup, claims), newHost(stderr, svc.rex, env), newRepo(stderr, svc.utena), newGrant(stderr, svc.utena, env), newProject(stderr, svc.utena, hostLookup{stderr: stderr, env: env}), newWork(stderr, svc.utena, hostLookup{stderr: stderr, env: env}), newArtifact(stderr, svc.utena, hostLookup{stderr: stderr, env: env}), newComment(stderr, svc.utena, hostLookup{stderr: stderr, env: env}), newServer(stderr, env), newConfig(stderr, env), newLogin(stderr, env), newLogout(stderr, env), newAgent(stderr, svc.workspace, svc.utena, lookup, claims), newPane(stderr), newHook(stderr, env), newTUI(stderr, svc.utena, svc.workspace, claims, env), newWhoami(workCtx{client: svc.utena, lookup: hostLookup{stderr: stderr, env: env}}))
	groupOnly(root, stderr)
	root.InitDefaultVersionFlag()
	root.SetHelpCommand(newHelp(root))
	root.InitDefaultCompletionCmd()
	if completion, _, err := root.Find([]string{"completion"}); err == nil && completion != root {
		groupOnly(completion, stderr)
	}
	registerCompletions(root, completions(newCompleter(svc, env)))
	return root
}

func buildVersion() string {
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
		return info.Main.Version
	}
	return "dev"
}

func newHelp(root *cobra.Command) *cobra.Command {
	return &cobra.Command{
		Use:               "help [command]",
		Short:             "Help about a command",
		ValidArgsFunction: cobra.NoFileCompletions,
		RunE: func(cmd *cobra.Command, args []string) error {
			target, _, err := root.Find(args)
			if err != nil {
				return err
			}
			if len(args) > 0 && target == root {
				return fmt.Errorf("unknown help topic %q", args[0])
			}
			target.InitDefaultHelpFlag()
			return target.Help()
		},
	}
}

func groupOnly(cmd *cobra.Command, stderr io.Writer) {
	cmd.Args = cobra.NoArgs
	cmd.RunE = func(cmd *cobra.Command, _ []string) error {
		printf(stderr, "%s\n\n%s", cmd.Short, cmd.UsageString())
		return errors.New("a subcommand is required")
	}
}

func printf(w io.Writer, format string, args ...any) {
	_, _ = fmt.Fprintf(w, format, args...)
}
