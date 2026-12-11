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
