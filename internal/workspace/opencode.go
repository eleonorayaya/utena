package workspace

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/eleonorayaya/utena/internal/opencode"
	"github.com/eleonorayaya/utena/internal/rex"
)

// OpenCodeIdentity is the plugin that gives each shell command of the agent its UTENA_AGENT_TOKEN. It has no
// single quote, so the script can print it. OPENCODE_CONFIG_CONTENT loads it, which works with the project
// config off and, unlike a config folder, makes opencode install nothing.
//
//go:embed opencode_identity.js
var OpenCodeIdentity string

var opencodeScript = `cd "$HOME/utena/workspaces/$1" && w=$1 && n=$2 && p=$3 && shift 3 && export UTENA_WORKSPACE=$w UTENA_AGENT=$n && ur=$PWD && ` + rexGuard + ` && d=".utena/opencode/$n" && mkdir -p "$d/plugin" && printf '%s\n' '` + OpenCodeIdentity + `' > "$d/plugin/identity.js" && rm -f "$d/port" && printf '%s\n' "$p" > "$d/port.tmp" && mv "$d/port.tmp" "$d/port" && OPENCODE_DB="$PWD/$d/opencode.db" OPENCODE_DISABLE_PROJECT_CONFIG=1 OPENCODE_CONFIG_CONTENT="{\"plugin\":[\"file://$PWD/$d/plugin/identity.js\"]}" exec opencode --hostname 127.0.0.1 --port "$p" "$@"`

const (
	readyMarker = "ctrl+p commands"

	retryFirst = 20 * time.Millisecond
	retryCap   = time.Second
)

var notReady = []string{"No provider selected", "Connect a provider"}

type Local struct {
	Feed *opencode.Client
	Home string
}

type Binder interface {
	Bind(port int, feed *opencode.Client) Kind
}

type OpenCode struct {
	Port int
	Feed *opencode.Client
}

var (
	_ Kind   = OpenCode{}
	_ Binder = OpenCode{}
)

// FinalMessage is the assistant text of the last turn on the screen. OpenCode draws the person's
// messages and the prompt box behind a "┃" bar, a tool call as a line led by a glyph, the assistant's
// text indented by three spaces, and ends the turn's message with a "▣" footer line.
func (OpenCode) FinalMessage(screen string) string {
	var cur, reply []string
	for _, line := range strings.Split(screen, "\n") {
		switch {
		case strings.HasPrefix(line, "   ▣"):
			reply = cur
			cur = nil
		case strings.HasPrefix(line, "┃"):
			cur, reply = nil, nil
		case ocToolLine.MatchString(line):
			cur = nil
		case strings.HasPrefix(line, "   ") && !strings.HasPrefix(line, "    ") || line == "":
			cur = append(cur, strings.TrimPrefix(line, "   "))
		}
	}
	return strings.TrimSpace(strings.Join(reply, "\n"))
}

var ocToolLine = regexp.MustCompile(`^\s*[→←✱$⚙%•✗✓] `)

func (OpenCode) Name() string { return "opencode" }

func (OpenCode) NewID() string { return "" }

func (o OpenCode) Bind(port int, feed *opencode.Client) Kind {
	o.Port, o.Feed = port, feed
	return o
}

func (o OpenCode) args(ws, name string, opts LaunchOptions, lead ...string) []string {
	args := []string{ws, name, strconv.Itoa(o.Port)}
	args = append(args, lead...)
	if opts.Model != "" {
		args = append(args, "-m", opts.Model)
	}
	return append(args, opts.Args...)
}

func (o OpenCode) Launch(ws, name, _, _ string, opts LaunchOptions) (string, []string) {
	return opencodeScript, o.args(ws, name, opts)
}

func (o OpenCode) Resume(ws, name, _ string, opts LaunchOptions) (string, []string) {
	return opencodeScript, o.args(ws, name, opts, "--continue")
}

var ownedFlags = []string{"--port", "--hostname"}

func (OpenCode) CheckOptions(opts LaunchOptions) error {
	for _, arg := range opts.Args {
		for _, flag := range ownedFlags {
			if arg == flag || strings.HasPrefix(arg, flag+"=") {
				return usageError("%s is set by utena and can't be passed to kind opencode", flag)
			}
		}
	}
	return nil
}

// Session is the id of the session of the instance in this agent's pane, or "" when it has none yet.
func (o OpenCode) Session(ctx context.Context) (string, error) {
	return o.Feed.RootSession(ctx, o.Port)
}

func (OpenCode) Prepare(context.Context, *rex.Client, rex.Target, string) error {
	return nil
}

func (s *Service) bind(ctx context.Context, kind Kind, server string) (Kind, error) {
	binder, ok := kind.(Binder)
	if !ok {
		return kind, nil
	}
	if server != "" {
		return nil, usageError("kind %s runs on this machine only, and the workspace is on another host", kind.Name())
	}
	port, err := opencode.FreePort(ctx)
	if err != nil {
		return nil, &Error{Code: ExitRex, Err: fmt.Errorf("start: %w", err)}
	}
	return binder.Bind(port, s.local.Feed), nil
}

func nextDelay(d time.Duration) time.Duration {
	if d == 0 {
		return retryFirst
	}
	return min(d*2, retryCap)
}

var errPaneGone = errors.New("the pane closed or its program exited")

func waitRetry(ctx context.Context, stream *rex.Stream, pane string, delay time.Duration) error {
	waitCtx, cancel := context.WithTimeout(ctx, delay)
	defer cancel()
	for {
		event, err := stream.Next(waitCtx)
		if err != nil {
			if ctx.Err() == nil && errors.Is(err, context.DeadlineExceeded) {
				return nil
			}
			return err
		}
		if event.BlockID == pane && (event.Kind == rex.KindBlockClosed || event.Kind == rex.KindChildExited) {
			return errPaneGone
		}
	}
}

func (o OpenCode) Ready(ctx context.Context, client *rex.Client, pane Pane) error {
	var delay time.Duration
	for {
		err := o.Feed.Ready(ctx, o.Port)
		if err == nil {
			break
		}
		delay = nextDelay(delay)
		if err := waitRetry(ctx, pane.Events, pane.ID, delay); err != nil {
			return stepErrorf("ready", "%w", err)
		}
	}
	delay = 0
	for {
		screen, err := client.Capture(ctx, pane.Target, pane.ID)
		if err != nil {
			return stepErrorf("ready", "capture: %w", err)
		}
		if readyScreen(screen) {
			break
		}
		delay = nextDelay(delay)
		if err := waitRetry(ctx, pane.Events, pane.ID, delay); err != nil {
			return stepErrorf("ready", "%w", err)
		}
	}
	if pane.Prompt == "" {
		return nil
	}
	if err := client.Send(ctx, pane.Target, pane.ID, pane.Prompt); err != nil {
		return stepErrorf("ready", "send the prompt: %w", err)
	}
	if err := client.SendKey(ctx, pane.Target, pane.ID, "enter"); err != nil {
		return stepErrorf("ready", "send enter: %w", err)
	}
	return nil
}

func readyScreen(screen string) bool {
	if !strings.Contains(screen, readyMarker) {
		return false
	}
	for _, text := range notReady {
		if strings.Contains(screen, text) {
			return false
		}
	}
	return true
}
