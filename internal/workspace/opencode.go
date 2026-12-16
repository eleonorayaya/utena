package workspace

import (
	"context"
	"crypto/rand"
	_ "embed"
	"encoding/hex"
	"regexp"
	"strconv"
	"strings"

	"github.com/eleonorayaya/utena/internal/rex"
)

// OpenCodeIdentity is the plugin that gives each shell command of the agent its UTENA_AGENT_TOKEN. It has no
// single quote, so the script can print it. OPENCODE_CONFIG_CONTENT loads it, which works with the project
// config off and, unlike a config folder, makes opencode install nothing.
//
//go:embed opencode_identity.js
var OpenCodeIdentity string

var opencodeScript = `cd "$HOME/utena/workspaces/$1" && w=$1 && n=$2 && m=$3 && i=$4 && shift 4 && export UTENA_WORKSPACE=$w UTENA_AGENT=$n && ur=$PWD && ` + rexGuard + ` && d=".utena/opencode/$n" && mkdir -p "$d/plugin" && printf '%s\n' '` + OpenCodeIdentity + `' > "$d/plugin/index.js" && if [ -n "$i" ]; then set -- --session "$i" "$@"; else set -- --continue "$@"; fi && OPENCODE_DB="$PWD/$d/opencode.db" OPENCODE_DISABLE_PROJECT_CONFIG=1 OPENCODE_CONFIG_CONTENT="{\"plugins\":[{\"package\":\"$PWD/$d/plugin\",\"options\":{\"session\":\"$i\"}}]${m:+,\"model\":\"$m\"}}" exec opencode --standalone "$@"`

// Local is what only this machine knows: the home directory, where a Claude conversation file is.
type Local struct {
	Home string
}

// OpenCode runs the full OpenCode TUI with a private server (--standalone) and a session id utena made
// (--session creates it when it does not exist yet), so a resume and the agent's token need no port.
// OpenCode writes its own Program Status to Rex, and utena follows it as it does Claude's.
type OpenCode struct{}

var _ Kind = OpenCode{}

// FinalMessage is the assistant text of the last turn on the pane's screen (rex capture). OpenCode
// draws its screen without scrollback, so a reply taller than the pane is cut at its top: what shows
// is returned.
func (OpenCode) FinalMessage(ctx context.Context, client *rex.Client, pane Pane) string {
	screen, err := client.Capture(ctx, pane.Target, pane.ID)
	if err != nil {
		return ""
	}
	return openCodeReply(screen)
}

var (
	// ocFooter ends an assistant message: agent, model, time.
	ocFooter = regexp.MustCompile(`^     \S+ · .+ · \d[\d.]*m?s\b`)
	// ocToolLine is a tool call, collapsed (+ N command), running (a spinner) or led by its glyph.
	ocToolLine = regexp.MustCompile(`^     (\+ |[\x{2800}-\x{28FF}→←✱$%•✗✓] )`)
)

const ocText = "     "

// openCodeReply is the text of the last message on the screen that no tool call or message of the
// person follows. OpenCode indents the assistant's text, its tool lines and its footer by five
// spaces, and draws the person's messages, dialogs and the prompt box behind a "┃" bar.
func openCodeReply(screen string) string {
	var cur, reply []string
	for _, line := range withoutPromptBox(strings.Split(screen, "\n")) {
		switch {
		case ocFooter.MatchString(line):
			reply, cur = cur, nil
		case strings.HasPrefix(line, "  ┃") || ocToolLine.MatchString(line):
			cur, reply = nil, nil
		case strings.HasPrefix(line, ocText):
			cur = append(cur, strings.TrimPrefix(line, ocText))
		case strings.TrimSpace(line) == "" && len(cur) > 0:
			cur = append(cur, "")
		}
	}
	return strings.TrimSpace(strings.Join(reply, "\n"))
}

// withoutPromptBox drops the prompt box at the bottom of the screen: the rows behind a "┃" bar above
// the "╹▀▀▀" rule, and what is below it.
func withoutPromptBox(lines []string) []string {
	for i := len(lines) - 1; i >= 0; i-- {
		if strings.HasPrefix(lines[i], "  ╹") {
			for i > 0 && strings.HasPrefix(lines[i-1], "  ┃") {
				i--
			}
			return lines[:i]
		}
	}
	return lines
}

func (OpenCode) Name() string { return "opencode" }

// NewID is a session id OpenCode accepts: it must start with "ses".
func (OpenCode) NewID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}
	return "ses_" + hex.EncodeToString(b[:])
}

// args are WS, NAME, the model (empty for none) and the session ID (empty to continue the last session) for
// the script, then the program's arguments. The 2.x TUI has no -m: the model is the "model" key of the config
// the script hands to OpenCode, and the session is given to the identity plugin as its option, because the
// server of --standalone is a child process whose arguments do not name it.
func (OpenCode) args(ws, name, id string, opts LaunchOptions, lead ...string) []string {
	args := append([]string{ws, name, opts.Model, id}, lead...)
	return append(args, opts.Args...)
}

// modelPattern is PROVIDER/MODEL as `opencode models` lists it. OpenCode silently falls back to the model of the
// user's own config for a name it does not know, such as one with no provider, so a bare name is refused.
var modelPattern = regexp.MustCompile("^[A-Za-z0-9._:@+-]+/[A-Za-z0-9._:/@+-]+$")

func (o OpenCode) Launch(ws, name, prompt, id string, opts LaunchOptions) (string, []string) {
	var lead []string
	if prompt != "" {
		lead = []string{"--prompt", prompt}
	}
	return opencodeScript, o.args(ws, name, id, opts, lead...)
}

// Resume continues the agent's session. A row from before utena made the session id has none: it
// continues the last session of its own database, and its plugin has no session to ask a token for.
func (o OpenCode) Resume(ws, name, id string, opts LaunchOptions) (string, []string) {
	return opencodeScript, o.args(ws, name, id, opts)
}

func (OpenCode) CheckOptions(opts LaunchOptions) error {
	if opts.Model != "" && !modelPattern.MatchString(opts.Model) {
		return usageError("--model %q for kind opencode must be PROVIDER/MODEL as `opencode models` lists it, with only letters, digits and . _ : / @ + -", opts.Model)
	}
	for _, arg := range opts.Args {
		for _, flag := range []string{"--session", "-s"} {
			if arg == flag || strings.HasPrefix(arg, flag+"=") {
				return usageError("%s is set by utena and can't be passed to kind opencode", flag)
			}
		}
	}
	return nil
}

func (OpenCode) Prepare(context.Context, *rex.Client, rex.Target, string) error {
	return nil
}

// killScript ends the process $1 if it is still an opencode: a pid Rex handed out can be reused.
const killScript = `ps -p "$1" -o comm= 2>/dev/null | grep -q opencode || exit 0; kill "$1"`

// Close closes the pane, then ends OpenCode: closing a pane does not, and a second opencode on the same
// session and database would follow it. Rex hands out the pid, and the script that ends it runs on the host.
func (OpenCode) Close(ctx context.Context, client *rex.Client, target rex.Target, block string) error {
	pid, err := client.ChildPID(ctx, target, block)
	if err != nil {
		return err
	}
	if err := client.CloseBlock(ctx, target, block); err != nil {
		return err
	}
	if pid == 0 {
		return nil
	}
	return client.RunScript(ctx, target, killScript, []string{strconv.Itoa(pid)})
}

// Ready is when OpenCode has written its root Program Status, which it does once it has loaded.
func (OpenCode) Ready(ctx context.Context, client *rex.Client, pane Pane) error {
	if _, err := newRootFeed(client, pane).next(ctx); err != nil {
		return &StepError{Step: "ready", Err: err}
	}
	return nil
}
