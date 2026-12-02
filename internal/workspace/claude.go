package workspace

import (
	"context"
	_ "embed"
	"errors"
	"fmt"

	"github.com/eleonorayaya/utena/internal/rex"
)

const claudeScript = `cd "$HOME/utena/workspaces/$1" && exec claude --settings '{"tui":"default"}' ${2:+-- "$2"}`

const trustMsg = "trust this folder"

const (
	exitTrustNoWorkspace = 8
	exitTrustNoFile      = 20
	exitTrustShape       = 21
	exitTrustWrite       = 22
	exitTrustChanged     = 23
	exitTrustNoPerl      = 24
)

//go:embed trust.sh
var TrustScript string

//go:embed trust.pl
var TrustProgram string

type Claude struct{}

var _ Kind = Claude{}

func (Claude) Launch(ws, prompt string) (string, []string) {
	args := []string{ws}
	if prompt != "" {
		args = append(args, prompt)
	}
	return claudeScript, args
}

func (Claude) Prepare(ctx context.Context, client *rex.Client, target rex.Target, ws string) error {
	err := client.RunScript(ctx, target, TrustScript, []string{ws, TrustProgram})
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
	if exitErr.Status == exitTrustNoWorkspace {
		return &Error{Code: ExitNoHost, Err: fmt.Errorf("trust: workspace %s not found", ws)}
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
