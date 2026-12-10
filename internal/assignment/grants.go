package assignment

import (
	"context"

	"github.com/eleonorayaya/utena/internal/grant"
	"github.com/eleonorayaya/utena/internal/work"
)

func (s *Service) ActorOf(ctx context.Context, header string) (string, error) {
	c, err := s.Caller(ctx, header)
	return c.Actor, err
}

func (s *Service) created(ctx context.Context, c Caller, id, approver string) error {
	return s.grants.WorkCreated(ctx, c.Actor, id, approver)
}

// setWorker makes assignee, or no one when it is empty, the holder of what assigning it gives.
func (s *Service) setWorker(ctx context.Context, it work.Item, assignee string) error {
	return s.grants.SetWorker(ctx, grant.Worker{ID: it.ID, Assignee: assignee, Creator: it.Creator, Goal: it.Type == "epic"})
}
