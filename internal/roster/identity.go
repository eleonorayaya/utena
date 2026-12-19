package roster

import (
	"context"
	"errors"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/apperror"
	"github.com/eleonorayaya/utena/internal/identity"
)

// AgentToken is the token of the agent that holds the session id.
func (s *Service) AgentToken(ctx context.Context, session string) (api.AgentTokenResponse, error) {
	if session == "" {
		return api.AgentTokenResponse{}, invalid("session_id must not be empty")
	}
	a, err := s.store.AgentBySession(ctx, session)
	if errors.Is(err, ErrAgentNotFound) {
		return api.AgentTokenResponse{}, apperror.New(apperror.NotFound, "session is not an agent's")
	}
	if err != nil {
		return api.AgentTokenResponse{}, err
	}
	ws, err := s.store.WorkspacesByIDs(ctx, []string{a.WorkspaceID})
	if err != nil {
		return api.AgentTokenResponse{}, err
	}
	if len(ws) != 1 {
		return api.AgentTokenResponse{}, apperror.New(apperror.NotFound, "session is not an agent's")
	}
	return api.AgentTokenResponse{Token: s.signer.Token(ws[0].Name, a.Name, a.SessionID), Agent: ws[0].Name + "." + a.Name}, nil
}

// WithoutSession is how many agents have no session id, so no token.
func (s *Service) WithoutSession(ctx context.Context) (int64, error) {
	return s.store.CountWithoutSession(ctx)
}

// CheckToken judges the token presented by the agent against the session id held for it.
func (s *Service) CheckToken(ctx context.Context, workspace, agent, presented string) (identity.Outcome, error) {
	w, err := s.workspace(ctx, workspace)
	if err != nil {
		return "", err
	}
	a, err := s.store.GetAgent(ctx, w.ID, agent)
	if errors.Is(err, ErrAgentNotFound) {
		return identity.Wrong, nil
	}
	if err != nil {
		return "", err
	}
	return s.signer.Check(workspace, agent, a.SessionID, presented), nil
}

// RecordSession replaces the agent's session id; the tokens of the old one stop verifying.
func (s *Service) RecordSession(ctx context.Context, workspace, agent, session string) error {
	if session == "" {
		return invalid("session_id must not be empty")
	}
	if err := checkName("agent name", agent); err != nil {
		return err
	}
	w, err := s.workspace(ctx, workspace)
	if err != nil {
		return err
	}
	err = s.store.SetSession(ctx, w.ID, agent, session)
	if errors.Is(err, ErrAgentNotFound) {
		return apperror.New(apperror.NotFound, "agent "+agent+" is not on the utena server")
	}
	return err
}
