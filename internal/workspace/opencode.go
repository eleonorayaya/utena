package workspace

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"regexp"
	"slices"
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

// maxReplyPages bounds how far FinalMessage scrolls up to find where the reply starts.
const maxReplyPages = 40

// FinalMessage is the assistant text of the last turn. OpenCode's screen holds no scrollback, only
// the messages that fit the pane, so a reply taller than the pane is read page by page: the pane is
// scrolled up until the reply's start shows, the pages are joined where they overlap, and the pane
// is scrolled back down.
func (OpenCode) FinalMessage(ctx context.Context, client *rex.Client, pane Pane) string {
	screen, err := client.Capture(ctx, pane.Target, pane.ID)
	if err != nil {
		return ""
	}
	reply, anchored := openCodeReply(screen)
	if anchored || reply == "" {
		return reply
	}
	pages := []string{screen}
	defer func() {
		for range len(pages) {
			_ = client.SendKey(context.WithoutCancel(ctx), pane.Target, pane.ID, "pagedown")
		}
	}()
	for len(pages) < maxReplyPages {
		if err := client.SendKey(ctx, pane.Target, pane.ID, "pageup"); err != nil {
			return ""
		}
		var page string
		for range 5 {
			if err := sleepFor(ctx, 100*time.Millisecond); err != nil {
				return ""
			}
			if page, err = client.Capture(ctx, pane.Target, pane.ID); err != nil {
				return ""
			}
			if page != pages[len(pages)-1] {
				break
			}
		}
		if page == pages[len(pages)-1] {
			return "" // the top of the conversation, and the reply's start never showed
		}
		pages = append(pages, page)
		joined, ok := joinPages(pages)
		if !ok {
			return ""
		}
		if reply, anchored = openCodeReply(joined); anchored {
			return reply
		}
	}
	return ""
}

// joinPages joins captures of one scrolled pane, the newest first-scrolled page last in pages, into
// one text. It fails when two neighbouring pages share no line.
func joinPages(pages []string) (string, bool) {
	text := withoutPromptBox(strings.Split(pages[len(pages)-1], "\n"))
	for i := len(pages) - 2; i >= 0; i-- {
		next := withoutPromptBox(strings.Split(pages[i], "\n"))
		overlap := 0
		for n := min(len(text), len(next)); n > 0; n-- {
			if slices.Equal(text[len(text)-n:], next[:n]) {
				overlap = n
				break
			}
		}
		if overlap == 0 {
			return "", false
		}
		text = append(text, next[overlap:]...)
	}
	return strings.Join(text, "\n"), true
}

// openCodeReply is the assistant text before the last "▣" footer of the screen, and whether
// something other than the screen's top edge begins it. OpenCode indents the assistant's text and
// its footer by five spaces and draws the person's messages, tool output and the prompt box behind a
// "┃" bar. A tool call in progress is a line led by a glyph.
func openCodeReply(screen string) (string, bool) {
	lines := strings.Split(screen, "\n")
	lines = withoutPromptBox(lines)
	var cur, reply []string
	anchored, curAnchored, replyAnchored := false, false, false
	for _, line := range lines {
		switch {
		case strings.HasPrefix(line, ocFooter):
			reply, replyAnchored = cur, curAnchored
			cur = nil
		case strings.HasPrefix(line, "  ┃") || ocToolLine.MatchString(line):
			cur, reply = nil, nil
			anchored = true
		case strings.HasPrefix(line, ocText):
			if len(cur) == 0 {
				curAnchored = anchored
			}
			cur = append(cur, strings.TrimPrefix(line, ocText))
		case strings.TrimSpace(line) == "":
			if len(cur) > 0 {
				cur = append(cur, "")
			}
		}
	}
	return strings.TrimSpace(strings.Join(reply, "\n")), replyAnchored
}

// withoutPromptBox drops the prompt box at the bottom of the screen: three padding rows and the row
// of the agent and model above its rule, then the blank rows above them.
func withoutPromptBox(lines []string) []string {
	for i := len(lines) - 1; i >= 0; i-- {
		if strings.HasPrefix(lines[i], "  ╹") {
			lines = lines[:max(i-4, 0)]
			break
		}
	}
	for len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1]) == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

const (
	ocText   = "     "
	ocFooter = ocText + "▣"
)

// ocToolLine is a tool call: the glyph of the tool, or the spinner while it runs, then its name.
var ocToolLine = regexp.MustCompile(`^     [$✱←→\x{2800}-\x{28FF}] `)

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
