package workspace

import (
	"context"
	"fmt"

	"github.com/eleonorayaya/utena/internal/rex"
)

// agentPane finds the pane of agent name in workspace ws: the agent must have a row on the
// utena server and a running pane.
func (s *Service) agentPane(ctx context.Context, server, ws, name string) (rex.Target, rex.BlockInfo, error) {
	if err := checkNames(ws, name); err != nil {
		return rex.Target{}, rex.BlockInfo{}, err
	}
	target, records, err := s.agents(ctx, server, ws)
	if err != nil {
		return rex.Target{}, rex.BlockInfo{}, err
	}
	if _, ok := findRecord(records, name); !ok {
		return rex.Target{}, rex.BlockInfo{}, notAnAgent(ws, name)
	}
	block, found, err := s.paneOf(ctx, target, name)
	if err != nil {
		return rex.Target{}, rex.BlockInfo{}, err
	}
	if !found {
		return rex.Target{}, rex.BlockInfo{}, &Error{Code: ExitNoHost, Err: fmt.Errorf("panes: %s is not running", name)}
	}
	return target, block, nil
}

// AgentLog is the screen of the agent's pane.
func (s *Service) AgentLog(ctx context.Context, server, ws, name string) (string, error) {
	target, block, err := s.agentPane(ctx, server, ws, name)
	if err != nil {
		return "", err
	}
	screen, err := s.client.Capture(ctx, target, block.BlockID)
	if err != nil {
		return "", classifyStep("capture", err)
	}
	return screen, nil
}

// AnswerAgent types text, exactly as given, into the pane of an agent that is blocked on a dialog.
// Any other state is refused with exit 1 and nothing is typed.
func (s *Service) AnswerAgent(ctx context.Context, server, ws, name, text string) error {
	if text == "" {
		return usageError("TEXT must not be empty")
	}
	target, block, err := s.agentPane(ctx, server, ws, name)
	if err != nil {
		return err
	}
	records, err := s.client.ProgramStatus(ctx, target, block.BlockID)
	if err != nil {
		return classifyStep("status", err)
	}
	root, ok := rex.Root(records)
	if !ok || root.State != "blocked" {
		state := "unknown"
		if ok {
			state = root.State
		}
		return &Error{Code: ExitBusy, Err: fmt.Errorf("answer: %s is not blocked (it is %s); nothing was typed", name, state)}
	}
	if err := s.client.Send(ctx, target, block.BlockID, text); err != nil {
		return classifyStep("send", err)
	}
	return nil
}
