package workspace

import (
	"context"
	"crypto/rand"
	_ "embed"
	"errors"
	"fmt"

	"github.com/eleonorayaya/utena/internal/rex"
)

const claudeScript = `cd "$HOME/utena/workspaces/$1" && export UTENA_WORKSPACE=$1 UTENA_AGENT=$2 && p=$3 && i=$4 && shift 4 && exec claude --settings '{"tui":"default"}' --session-id "$i" "$@" ${p:+-- "$p"}`

const claudeResumeScript = `cd "$HOME/utena/workspaces/$1" || exit 1; export UTENA_WORKSPACE=$1 UTENA_AGENT=$2; i=$3; shift 3; claude --settings '{"tui":"default"}' "$@" --resume "$i" || claude --settings '{"tui":"default"}' "$@" --session-id "$i"`

const trustMsg = "trust this folder"

const (
	exitTrustNoUtena = 8
	exitTrustNoFile  = 20
	exitTrustShape   = 21
	exitTrustWrite   = 22
	exitTrustChanged = 23
	exitTrustNoPerl  = 24
)

//go:embed trust.sh
var TrustScript string

//go:embed trust.pl
var TrustProgram string

type Claude struct{}

var _ Kind = Claude{}

func (Claude) Name() string { return "claude" }

func (Claude) NewID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}

func claudeOptionArgs(opts LaunchOptions) []string {
	var args []string
	if opts.Model != "" {
		args = append(args, "--model", opts.Model)
	}
	return append(args, opts.Args...)
}

func (Claude) Launch(ws, name, prompt, id string, opts LaunchOptions) (string, []string) {
	return claudeScript, append([]string{ws, name, prompt, id}, claudeOptionArgs(opts)...)
}

func (Claude) Resume(ws, name, id string, opts LaunchOptions) (string, []string) {
	return claudeResumeScript, append([]string{ws, name, id}, claudeOptionArgs(opts)...)
}

func (Claude) CheckOptions(LaunchOptions) error {
	return nil
}

func (Claude) Prepare(ctx context.Context, client *rex.Client, target rex.Target, _ string) error {
	err := client.RunScript(ctx, target, TrustScript, []string{TrustProgram})
	if err == nil {
		return nil
	}
	var exitErr *rex.ExitError
	if !errors.As(err, &exitErr) {
		return classifyStep("trust", err)
	}
	messages := map[int]string{
		exitTrustNoFile:  "~/.claude.json not found on the host; run claude there once",
		exitTrustShape:   "~/.claude.json not changed: not in the expected shape",
		exitTrustWrite:   "could not write ~/.claude.json; it was left as it was",
		exitTrustChanged: "~/.claude.json kept changing; try again",
		exitTrustNoPerl:  "perl with JSON::PP not found on the host",
	}
	if exitErr.Status == exitTrustNoUtena {
		return &Error{Code: ExitRex, Err: errors.New("trust: ~/utena not found on the host")}
	}
	if msg, ok := messages[exitErr.Status]; ok {
		return &Error{Code: ExitRex, Err: errors.New("trust: " + msg)}
	}
	return classifyStep("trust", err)
}

func (Claude) Ready(ctx context.Context, client *rex.Client, pane Pane) error {
	record, err := newRootFeed(client, pane).next(ctx)
	if err != nil {
		return &StepError{Step: "ready", Err: err}
	}
	if record.State == "blocked" && record.Kind == "permission" && record.Msg == trustMsg {
		return stepErrorf("trust", "the dialog is still showing")
	}
	return nil
}
