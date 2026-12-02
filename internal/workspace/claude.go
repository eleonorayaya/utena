package workspace

import (
	"context"
	"strings"

	"github.com/eleonorayaya/utena/internal/rex"
)

const claudeScript = `cd "$HOME/utena/workspaces/$1" && exec claude --settings '{"tui":"default"}' ${2:+-- "$2"}`

const (
	trustMsg  = "trust this folder"
	trustLine = "Yes, I trust this folder"
	exitLine  = "No, exit"
	highlight = "❯"
)

type Claude struct{}

var _ Kind = Claude{}

func (Claude) Launch(ws, prompt string) (string, []string) {
	args := []string{ws}
	if prompt != "" {
		args = append(args, prompt)
	}
	return claudeScript, args
}

func (Claude) Ready(ctx context.Context, client *rex.Client, pane Pane) error {
	feed := newRootFeed(client, pane)
	answered := false
	for {
		record, err := feed.next(ctx)
		if err != nil {
			return &StepError{Step: "trust", Err: err}
		}
		if !isTrust(record) {
			return nil
		}
		if answered {
			continue
		}
		answered = true
		if err := answerTrust(ctx, client, pane); err != nil {
			return err
		}
	}
}

func isTrust(r rex.Record) bool {
	return r.State == "blocked" && r.Kind == "permission" && r.Msg == trustMsg
}

func answerTrust(ctx context.Context, client *rex.Client, pane Pane) error {
	screen, err := client.Capture(ctx, pane.Target, pane.ID)
	if err != nil {
		return stepErrorf("trust", "capture: %w", err)
	}
	if !strings.Contains(screen, trustLine) {
		return stepErrorf("trust", "the screen does not show the trust dialog")
	}
	if highlighted(screen) == exitLine {
		if err := client.SendKey(ctx, pane.Target, pane.ID, "down"); err != nil {
			return stepErrorf("trust", "send down: %w", err)
		}
		if screen, err = client.Capture(ctx, pane.Target, pane.ID); err != nil {
			return stepErrorf("trust", "capture: %w", err)
		}
	}
	if highlighted(screen) != trustLine {
		return stepErrorf("trust", "the trust option is not highlighted")
	}
	if err := client.SendKey(ctx, pane.Target, pane.ID, "enter"); err != nil {
		return stepErrorf("trust", "send enter: %w", err)
	}
	return nil
}

func highlighted(screen string) string {
	for _, line := range strings.Split(screen, "\n") {
		if rest, ok := strings.CutPrefix(strings.TrimSpace(line), highlight); ok {
			return strings.TrimSpace(rest)
		}
	}
	return ""
}
