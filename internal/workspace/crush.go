package workspace

import (
	"context"
	"strings"

	"github.com/eleonorayaya/utena/internal/rex"
)

const crushScript = `cd "$HOME/utena/workspaces/$1" && n=$2 && shift 2 && mkdir -p ".utena/crush/$n" && { [ -e ".utena/crush/$n/init" ] || : > ".utena/crush/$n/init"; } && exec crush --data-dir ".utena/crush/$n" --continue "$@"`

const readyMarker = "ctrl+p commands"

var notReady = []string{"Would you like to initialize", "Permission Required", "choose a provider and model"}

type Crush struct{}

var _ Kind = Crush{}

func (Crush) Name() string { return "crush" }

func (Crush) NewID() string { return "" }

func (Crush) Launch(ws, name, _, _ string, opts LaunchOptions) (string, []string) {
	args := []string{ws, name}
	args = append(args, opts.Args...)
	return crushScript, args
}

func (Crush) Resume(ws, name, _ string, opts LaunchOptions) (string, []string) {
	args := []string{ws, name}
	args = append(args, opts.Args...)
	return crushScript, args
}

func (Crush) CheckOptions(opts LaunchOptions) error {
	if opts.Model != "" {
		return usageError("--model is not supported by kind crush: crush has no model flag outside crush run")
	}
	return nil
}

func (Crush) Prepare(context.Context, *rex.Client, rex.Target, string) error {
	return nil
}

func (Crush) Ready(ctx context.Context, client *rex.Client, pane Pane) error {
	record, err := newRootFeed(client, pane).next(ctx)
	if err != nil {
		return &StepError{Step: "ready", Err: err}
	}
	if record.State != "idle" {
		return stepErrorf("ready", "state %s", record.State)
	}
	screen, err := client.Capture(ctx, pane.Target, pane.ID)
	if err != nil {
		return stepErrorf("ready", "capture: %w", err)
	}
	if !readyScreen(screen) {
		return stepErrorf("ready", "the screen is not the ready screen")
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
