package workspace

import (
	"context"
	"fmt"

	"github.com/eleonorayaya/utena/internal/rex"
)

type AgentEntry struct {
	Name  string
	Kind  string
	State string
}

func checkNames(ws string, names ...string) error {
	if !namePattern.MatchString(ws) {
		return usageError("WS %q must match %s", ws, namePattern)
	}
	for _, name := range names {
		if !namePattern.MatchString(name) {
			return usageError("NAME %q must match %s", name, namePattern)
		}
	}
	return nil
}

func (s *Service) workspaceSession(ctx context.Context, server, ws string) (rex.Session, error) {
	sessions, err := s.client.ListSessions(ctx, rex.Target{Server: server})
	if err != nil {
		return rex.Session{}, classifyStep("list", err)
	}
	var found []rex.Session
	for _, session := range sessions {
		if session.Label == ws {
			found = append(found, session)
		}
	}
	switch len(found) {
	case 0:
		return rex.Session{}, &Error{Code: ExitNoHost, Err: fmt.Errorf("list: workspace %s is not running", ws)}
	case 1:
		return found[0], nil
	}
	return rex.Session{}, &Error{Code: ExitRex, Err: fmt.Errorf("list: more than one session is labelled %s", ws)}
}

func (s *Service) agents(ctx context.Context, server, ws string) (rex.Target, []AgentRecord, error) {
	if err := s.requireServer(); err != nil {
		return rex.Target{}, nil, err
	}
	session, err := s.workspaceSession(ctx, server, ws)
	if err != nil {
		return rex.Target{}, nil, err
	}
	target := rex.Target{Session: session.SessionID, Server: server}
	agents, err := s.api.ListAgents(ctx, ws)
	if err != nil {
		return rex.Target{}, nil, serverError("server", err)
	}
	return target, fromAPI(agents), nil
}

func (s *Service) paneOf(ctx context.Context, target rex.Target, name string) (rex.BlockInfo, bool, error) {
	blocks, err := s.client.ListBlocks(ctx, target)
	if err != nil {
		return rex.BlockInfo{}, false, classifyStep("panes", err)
	}
	for _, block := range blocks {
		if block.Label == name {
			return block, true, nil
		}
	}
	return rex.BlockInfo{}, false, nil
}

func (s *Service) closePane(ctx context.Context, target rex.Target, block rex.BlockInfo) error {
	if err := s.client.CloseBlock(ctx, target, block.BlockID); err != nil {
		return &Error{Code: ExitRex, Err: fmt.Errorf("close: %w", err)}
	}
	return nil
}

func notAnAgent(ws, name string) error {
	return &Error{Code: ExitNoHost, Err: fmt.Errorf("records: %s is not an agent of %s", name, ws)}
}

func (s *Service) ListAgents(ctx context.Context, server, ws string) ([]AgentEntry, error) {
	if err := checkNames(ws); err != nil {
		return nil, err
	}
	target, records, err := s.agents(ctx, server, ws)
	if err != nil {
		return nil, err
	}
	blocks, err := s.client.ListBlocks(ctx, target)
	if err != nil {
		return nil, classifyStep("panes", err)
	}
	entries := make([]AgentEntry, 0, len(records))
	for _, record := range records {
		entry := AgentEntry{Name: record.Name, Kind: record.Kind, State: "stopped"}
		for _, block := range blocks {
			if block.Label != record.Name {
				continue
			}
			entry.State = "unknown"
			statuses, err := s.client.ProgramStatus(ctx, target, block.BlockID)
			if err != nil {
				return nil, classifyStep("status", err)
			}
			if status, ok := rex.Root(statuses); ok {
				entry.State = status.State
			} else if record.Kind == "claude" {
				parked, err := s.parked(ctx, target, ws, record.Name)
				if err != nil {
					return nil, err
				}
				if parked {
					entry.State = "parked"
				}
			}
			break
		}
		entries = append(entries, entry)
	}
	return entries, nil
}

func (s *Service) StopAgent(ctx context.Context, server, ws, name string) (string, error) {
	if err := checkNames(ws, name); err != nil {
		return "", err
	}
	target, records, err := s.agents(ctx, server, ws)
	if err != nil {
		return "", err
	}
	if _, ok := findRecord(records, name); !ok {
		return "", notAnAgent(ws, name)
	}
	block, found, err := s.paneOf(ctx, target, name)
	if err != nil {
		return "", err
	}
	if !found {
		return "", &Error{Code: ExitNoHost, Err: fmt.Errorf("panes: %s is not running", name)}
	}
	if err := s.closePane(ctx, target, block); err != nil {
		return "", err
	}
	return name, nil
}

func (s *Service) RemoveAgent(ctx context.Context, server, ws, name string, claims Claims) (string, error) {
	if err := checkNames(ws, name); err != nil {
		return "", err
	}
	target, records, err := s.agents(ctx, server, ws)
	if err != nil {
		return "", err
	}
	if _, ok := findRecord(records, name); !ok {
		return "", notAnAgent(ws, name)
	}
	block, found, err := s.paneOf(ctx, target, name)
	if err != nil {
		return "", err
	}
	if found {
		if err := s.closePane(ctx, target, block); err != nil {
			return "", err
		}
	}
	if err := claims.ReleaseAgent(ctx, ws, name); err != nil {
		return "", &Error{Code: ExitRex, Err: fmt.Errorf("release: %w; the utena server's row for %s was kept, run agent rm again", err, name)}
	}
	if err := s.forgetAgent(ctx, target, ws, name); err != nil {
		return "", err
	}
	return name, nil
}

func (s *Service) Stop(ctx context.Context, server, ws string) (string, error) {
	if err := checkNames(ws); err != nil {
		return "", err
	}
	session, err := s.workspaceSession(ctx, server, ws)
	if err != nil {
		return "", err
	}
	if err := s.client.KillSession(ctx, rex.Target{Server: server}, session.SessionID); err != nil {
		return "", &Error{Code: ExitRex, Err: fmt.Errorf("kill: %w; session %s was left", err, session.SessionID)}
	}
	return ws, nil
}
