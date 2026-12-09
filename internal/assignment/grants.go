package assignment

import (
	"context"

	"github.com/eleonorayaya/utena/internal/grant"
)

func (s *Service) WithGrants(g *grant.Store) *Service {
	s.grants = g
	return s
}

func (s *Service) ActorOf(ctx context.Context, header string) (string, error) {
	c, err := s.Caller(ctx, header)
	return c.Actor, err
}

func (s *Service) created(ctx context.Context, c Caller, id, approver string) error {
	if s.grants == nil {
		return nil
	}
	return s.grants.WorkCreated(ctx, c.Actor, id, approver)
}

func (s *Service) setWorker(ctx context.Context, id, assignee string) error {
	if s.grants == nil {
		return nil
	}
	return s.grants.SetWorker(ctx, id, assignee)
}
