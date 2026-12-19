package workspace

import (
	"context"
)

// withReply adds the final message of the agent's turn to a turn that ended done or idle: the
// agent's kind reads it from the pane's screen. A reply that can't be read leaves the turn as it is:
// the state and exit code of the turn do not depend on it.
func (s *Service) withReply(parent context.Context, server, ws, name string, turn Turn, err error) (Turn, error) {
	if err != nil || (turn.State != "done" && turn.State != "idle") {
		return turn, err
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(parent), s.limit)
	defer cancel()
	turn.Reply = s.finalMessage(ctx, server, ws, name)
	return turn, nil
}

func (s *Service) finalMessage(ctx context.Context, server, ws, name string) string {
	if s.api.Configured() != nil {
		return ""
	}
	agents, err := s.api.ListAgents(ctx, ws)
	if err != nil {
		return ""
	}
	var kind Kind
	for _, agent := range agents {
		if agent.Name == name {
			kind, _ = KindNamed(agent.Kind)
		}
	}
	if kind == nil {
		return ""
	}
	target, block, err := s.agentPane(ctx, server, ws, name)
	if err != nil {
		return ""
	}
	return kind.FinalMessage(ctx, s.client, Pane{Target: target, ID: block.BlockID})
}
