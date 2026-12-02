package workspace

import (
	"context"
	"strings"

	"github.com/eleonorayaya/utena/internal/rex"
)

const crushScript = `cd "$HOME/utena/workspaces/$1" && mkdir -p .crush && { [ -e .crush/init ] || : > .crush/init; } && exec crush`

const readyMarker = "ctrl+p commands"

var notReady = []string{"Would you like to initialize", "Permission Required", "choose a provider and model"}

type Crush struct{}

var _ Kind = Crush{}

func (Crush) Launch(ws, _ string) (string, []string) {
	return crushScript, []string{ws}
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
