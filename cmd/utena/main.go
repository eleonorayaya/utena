package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"github.com/eleonorayaya/utena/internal/rex"
)

const (
	exitOK          = 0
	exitFailure     = 1
	exitUsage       = 2
	exitNotFound    = 3
	exitUnreachable = 4
	exitTimedOut    = 5
)

const usage = `Wait for, talk to and list the coding agents running in Rex.

Usage:
  utena wait [-s SESSION] [-b PANE] [--for DURATION] [--json]
  utena send [-s SESSION] [-b PANE] [--wait] [TEXT]
  utena status [-s SESSION] [--json]
  utena reply [-s SESSION] [-b PANE] [--json]

Every command also takes -S SERVER and --timeout DURATION, which go to rex.
`

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code := newApp(rex.NewCLI("rex"), claudeProjects(), os.Stdin, os.Stdout, os.Stderr).run(ctx, os.Args[1:])
	stop()
	os.Exit(code)
}

func claudeProjects() fs.FS {
	dir := os.Getenv("CLAUDE_CONFIG_DIR")
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil
		}
		dir = filepath.Join(home, ".claude")
	}
	return os.DirFS(filepath.Join(dir, "projects"))
}

type app struct {
	client   rex.Client
	projects fs.FS
	stdin    io.Reader
	stdout   io.Writer
	stderr   io.Writer
	terminal bool
}

func newApp(client rex.Client, projects fs.FS, stdin io.Reader, stdout, stderr io.Writer) *app {
	return &app{client: client, projects: projects, stdin: stdin, stdout: stdout, stderr: stderr, terminal: isTerminal(stdout)}
}

func (a *app) run(ctx context.Context, args []string) int {
	if len(args) == 0 {
		_, _ = fmt.Fprint(a.stderr, usage)
		return exitUsage
	}
	switch args[0] {
	case "wait":
		return a.wait(ctx, args[1:])
	case "send":
		return a.send(ctx, args[1:])
	case "status":
		return a.status(ctx, args[1:])
	case "reply":
		return a.reply(ctx, args[1:])
	case "help", "-h", "--help":
		if _, err := fmt.Fprint(a.stdout, usage); err != nil {
			return exitFailure
		}
		return exitOK
	}
	return a.usageError(fmt.Sprintf("unknown command %q for \"utena\"", args[0]))
}

func (a *app) flags(name string, t *rex.Target) *flag.FlagSet {
	fs := flag.NewFlagSet("utena "+name, flag.ContinueOnError)
	fs.SetOutput(a.stderr)
	fs.StringVar(&t.Server, "S", "", "connect to `SERVER`, a host's label or a server address")
	fs.StringVar(&t.Server, "server", "", "same as -S")
	fs.StringVar(&t.Timeout, "timeout", "", "limit each connection and nonstreaming request to `DURATION`")
	fs.StringVar(&t.Session, "s", "", "scope to session `SESSION`")
	fs.StringVar(&t.Session, "session", "", "same as -s")
	return fs
}

func blockFlags(fs *flag.FlagSet, t *rex.Target) {
	fs.StringVar(&t.Block, "b", "", "select pane `PANE`")
	fs.StringVar(&t.Block, "block", "", "same as -b")
}

func (a *app) parse(fs *flag.FlagSet, args []string) (int, bool) {
	err := fs.Parse(args)
	switch {
	case errors.Is(err, flag.ErrHelp):
		return exitOK, false
	case err != nil:
		return exitUsage, false
	}
	return exitOK, true
}

func (a *app) usageError(msg string) int {
	a.printError(msg)
	return exitUsage
}

func (a *app) printError(msg string) {
	_, _ = fmt.Fprintf(a.stderr, "Error: %s\n", msg)
}

func (a *app) fail(ctx context.Context, err error) int {
	switch {
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		a.printError("timed out")
		return exitTimedOut
	case ctx.Err() != nil:
		a.printError("interrupted")
		return exitFailure
	}
	a.printError(err.Error())
	var ee *rex.ExitError
	if errors.As(err, &ee) && (ee.Code == exitUsage || ee.Code == exitNotFound || ee.Code == exitUnreachable) {
		return ee.Code
	}
	return exitFailure
}

func (a *app) printJSON(v any) error {
	enc := json.NewEncoder(a.stdout)
	enc.SetEscapeHTML(false)
	if a.terminal {
		enc.SetIndent("", "  ")
	}
	if err := enc.Encode(v); err != nil {
		return fmt.Errorf("write json: %w", err)
	}
	return nil
}

func isTerminal(w io.Writer) bool {
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	info, err := f.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}
