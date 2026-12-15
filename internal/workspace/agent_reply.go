package workspace

import (
	"context"
	"time"

	"github.com/eleonorayaya/utena/internal/opencode"
)

// replyWait and replyPoll bound the retry of a kind's final-message read: an agent can write its
// final message a moment after the turn is seen to end.
const (
	replyWait = 5 * time.Second
	replyPoll = 200 * time.Millisecond
)

// ReplySource is what a Kind needs to read the final message of an agent's turn.
type ReplySource struct {
	Files          Files
	Feed           *opencode.Client
	Home           string
	Workspace      string
	Name           string
	ConversationID *string
	ReadPort       func(ctx context.Context, file string) (int, error)
	Wait, Poll     time.Duration
}

// withReply adds the final message of the agent's turn to a turn that ended done or idle. A reply
// that can't be read leaves the turn as it is: the state and exit code of the turn do not depend on it.
func (s *Service) withReply(parent context.Context, server, ws, name string, turn Turn, err error) (Turn, error) {
	if err != nil || (turn.State != "done" && turn.State != "idle") {
		return turn, err
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(parent), s.limit+replyWait)
	defer cancel()
	turn.Reply = s.finalMessage(ctx, server, ws, name)
	return turn, nil
}

func (s *Service) finalMessage(ctx context.Context, server, ws, name string) string {
	if server != "" || s.local.Home == "" || s.api.Configured() != nil {
		return ""
	}
	agents, err := s.api.ListAgents(ctx, ws)
	if err != nil {
		return ""
	}
	for _, agent := range agents {
		if agent.Name != name {
			continue
		}
		kind, ok := KindNamed(agent.Kind)
		if !ok {
			return ""
		}
		return kind.FinalMessage(ctx, ReplySource{
			Files:          s.files,
			Feed:           s.local.Feed,
			Home:           s.local.Home,
			Workspace:      ws,
			Name:           name,
			ConversationID: agent.ConversationID,
			ReadPort:       s.readPort,
			Wait:           replyWait,
			Poll:           replyPoll,
		})
	}
	return ""
}
