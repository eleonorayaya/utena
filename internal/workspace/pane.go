package workspace

import (
	"context"
	"fmt"
	"regexp"

	"github.com/eleonorayaya/utena/internal/rex"
)

const paneScript = `cd "$HOME/utena/workspaces/$1" && shift && { [ $# -gt 0 ] || set -- "${SHELL:-/bin/sh}"; } && exec "$@"`

var blockPattern = regexp.MustCompile(`^block:[0-9a-f-]+$`)

type PaneEntry struct {
	Label string
	State string
}

func (s *Service) preparePane(ctx context.Context, server, ws, label string) (rex.Target, error) {
	if !namePattern.MatchString(ws) {
		return rex.Target{}, usageError("WS %q must match %s", ws, namePattern)
	}
	if !namePattern.MatchString(label) {
		return rex.Target{}, usageError("NAME %q must match %s", label, namePattern)
	}
	target := rex.Target{Session: ws, Server: server}

	sessions, err := s.client.ListSessions(ctx, rex.Target{Server: server})
	if err != nil {
		return rex.Target{}, classifyStep("list", err)
	}
	if !hasSession(sessions, ws) {
		return rex.Target{}, &Error{Code: ExitNoHost, Err: fmt.Errorf("list: workspace %s is not running", ws)}
	}
	blocks, err := s.client.ListBlocks(ctx, target)
	if err != nil {
		return rex.Target{}, classifyStep("panes", err)
	}
	for _, block := range blocks {
		if block.Label == label {
			return rex.Target{}, &Error{Code: ExitExists, Err: fmt.Errorf("panes: %s already exists", label)}
		}
	}
	return target, nil
}

func paneTarget(server, ws, block string) (rex.Target, error) {
	if !namePattern.MatchString(ws) {
		return rex.Target{}, usageError("WS %q must match %s", ws, namePattern)
	}
	if !namePattern.MatchString(block) && !blockPattern.MatchString(block) {
		return rex.Target{}, usageError("BLOCK %q must be a label matching %s or a block ID", block, namePattern)
	}
	return rex.Target{Session: ws, Server: server}, nil
}

func (s *Service) PaneRun(ctx context.Context, server, ws, label string, command []string) (string, error) {
	target, err := s.preparePane(ctx, server, ws, label)
	if err != nil {
		return "", err
	}
	if _, err := s.client.RunPane(ctx, target, label, paneScript, append([]string{ws}, command...)); err != nil {
		return "", classifyStep("start", err)
	}
	return label, nil
}

func (s *Service) PaneSend(ctx context.Context, server, ws, block, text string) error {
	target, err := paneTarget(server, ws, block)
	if err != nil {
		return err
	}
	if text == "" {
		return usageError("TEXT must not be empty")
	}
	if err := s.client.Send(ctx, target, block, text); err != nil {
		return classifyStep("send", err)
	}
	return nil
}

func (s *Service) PaneCapture(ctx context.Context, server, ws, block string) (string, error) {
	target, err := paneTarget(server, ws, block)
	if err != nil {
		return "", err
	}
	screen, err := s.client.Capture(ctx, target, block)
	if err != nil {
		return "", classifyStep("capture", err)
	}
	return screen, nil
}

func (s *Service) PaneRemove(ctx context.Context, server, ws, block string) error {
	target, err := paneTarget(server, ws, block)
	if err != nil {
		return err
	}
	if err := s.client.CloseBlock(ctx, target, block); err != nil {
		return classifyStep("close", err)
	}
	return nil
}

func (s *Service) PaneList(ctx context.Context, server, ws string) ([]PaneEntry, error) {
	if !namePattern.MatchString(ws) {
		return nil, usageError("WS %q must match %s", ws, namePattern)
	}
	target := rex.Target{Session: ws, Server: server}
	blocks, err := s.client.ListBlocks(ctx, target)
	if err != nil {
		return nil, classifyStep("panes", err)
	}
	var entries []PaneEntry
	for _, block := range blocks {
		if block.Flavor != rex.TerminalFlavor {
			continue
		}
		records, err := s.client.ProgramStatus(ctx, target, block.BlockID)
		if err != nil {
			if sessionGone(err) {
				continue
			}
			return nil, &Error{Code: ExitRex, Err: fmt.Errorf("status: %s: %w", block.BlockID, err)}
		}
		entry := PaneEntry{Label: block.Label, State: "-"}
		if entry.Label == "" {
			entry.Label = block.BlockID
		}
		if root, ok := rex.Root(records); ok {
			entry.State = root.State
		}
		entries = append(entries, entry)
	}
	return entries, nil
}
