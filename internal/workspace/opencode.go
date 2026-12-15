package workspace

import (
	"context"
	"crypto/rand"
	_ "embed"
	"encoding/hex"
	"strings"

	"github.com/eleonorayaya/utena/internal/rex"
)

// OpenCodeIdentity is the plugin that gives each shell command of the agent its UTENA_AGENT_TOKEN. It has no
// single quote, so the script can print it. OPENCODE_CONFIG_CONTENT loads it, which works with the project
// config off and, unlike a config folder, makes opencode install nothing.
//
//go:embed opencode_identity.js
var OpenCodeIdentity string

var opencodeScript = `cd "$HOME/utena/workspaces/$1" && w=$1 && n=$2 && shift 2 && export UTENA_WORKSPACE=$w UTENA_AGENT=$n && ur=$PWD && ` + rexGuard + ` && d=".utena/opencode/$n" && mkdir -p "$d/plugin" && printf '%s\n' '` + OpenCodeIdentity + `' > "$d/plugin/identity.js" && OPENCODE_DB="$PWD/$d/opencode.db" OPENCODE_DISABLE_PROJECT_CONFIG=1 OPENCODE_CONFIG_CONTENT="{\"plugin\":[\"file://$PWD/$d/plugin/identity.js\"]}" exec opencode --standalone "$@"`

// Local is what only this machine knows: the home directory, where a Claude conversation file is.
type Local struct {
	Home string
}

// OpenCode runs the full OpenCode TUI with a private server (--standalone) and a session id utena made
// (--session creates it when it does not exist yet), so a resume and the agent's token need no port.
// The plugin reports the agent's state to Rex, and utena follows it as it does Claude's.
type OpenCode struct{}

var _ Kind = OpenCode{}

func (OpenCode) Name() string { return "opencode" }

// NewID is a session id OpenCode accepts: it must start with "ses".
func (OpenCode) NewID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}
	return "ses_" + hex.EncodeToString(b[:])
}

func (OpenCode) args(ws, name string, opts LaunchOptions, lead ...string) []string {
	args := append([]string{ws, name}, lead...)
	if opts.Model != "" {
		args = append(args, "-m", opts.Model)
	}
	return append(args, opts.Args...)
}

func (o OpenCode) Launch(ws, name, prompt, id string, opts LaunchOptions) (string, []string) {
	lead := []string{"--session", id}
	if prompt != "" {
		lead = append(lead, "--prompt", prompt)
	}
	return opencodeScript, o.args(ws, name, opts, lead...)
}

// Resume continues the agent's session. A row from before utena made the session id has none: it
// continues the last session of its own database.
func (o OpenCode) Resume(ws, name, id string, opts LaunchOptions) (string, []string) {
	if id == "" {
		return opencodeScript, o.args(ws, name, opts, "--continue")
	}
	return opencodeScript, o.args(ws, name, opts, "--session", id)
}

func (OpenCode) CheckOptions(opts LaunchOptions) error {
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

// Ready is when the plugin has reported the agent's root status, which it does once it has loaded.
func (OpenCode) Ready(ctx context.Context, client *rex.Client, pane Pane) error {
	if _, err := newRootFeed(client, pane).next(ctx); err != nil {
		return &StepError{Step: "ready", Err: err}
	}
	return nil
}
