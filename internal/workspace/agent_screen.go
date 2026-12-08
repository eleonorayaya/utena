package workspace

import (
	"context"
	"errors"
	"fmt"
	"path"

	"github.com/eleonorayaya/utena/internal/opencode"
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
	state, err := s.answerState(ctx, server, ws, name, target, block.BlockID)
	if err != nil {
		return err
	}
	if state != "blocked" {
		return &Error{Code: ExitBusy, Err: fmt.Errorf("answer: %s is not blocked (it is %s); nothing was typed", name, state)}
	}
	if err := s.client.Send(ctx, target, block.BlockID, text); err != nil {
		return classifyStep("send", err)
	}
	return nil
}

// answerState is the state agent name reports: "blocked" when it waits on a dialog. A claude agent
// reports it to Rex; an OpenCode agent reports it on its own server (a pending permission or
// question), which agent send and agent wait read too.
func (s *Service) answerState(ctx context.Context, server, ws, name string, target rex.Target, id string) (string, error) {
	kind, err := s.rowKind(ctx, ws, name)
	if err != nil {
		return "", err
	}
	if kind == "opencode" {
		return s.openCodeState(ctx, server, ws, name)
	}
	records, err := s.client.ProgramStatus(ctx, target, id)
	if err != nil {
		return "", classifyStep("status", err)
	}
	if root, ok := rex.Root(records); ok {
		return root.State, nil
	}
	return "unknown", nil
}

func (s *Service) openCodeState(ctx context.Context, server, ws, name string) (string, error) {
	if server != "" {
		return "", usageError("kind opencode runs on this machine only, and the workspace is on another host")
	}
	if s.local.Home == "" {
		return "", &Error{Code: ExitRex, Err: errors.New("status: the home directory is unknown, so the port file can't be found")}
	}
	ctx, cancel := context.WithTimeout(ctx, s.limit)
	defer cancel()
	port, err := s.readPort(ctx, path.Join(s.local.Home, root, ws, ".utena", "opencode", name, "port"))
	if err != nil {
		return "", &Error{Code: ExitRex, Err: fmt.Errorf("status: %w", err)}
	}
	snap, err := s.local.Feed.Snapshot(ctx, port)
	if err != nil {
		return "", &Error{Code: ExitRex, Err: fmt.Errorf("status: %w", err)}
	}
	state := opencode.NewTracker(snap).State().State
	if state == "" {
		return "unknown", nil
	}
	return state, nil
}
