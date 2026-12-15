package data

import (
	"context"

	"github.com/eleonorayaya/utena/internal/api"
)

// Client is what the store needs from the server. NewClient is the real one; tests use a fake.
type Client interface {
	// List reads every work item, open and closed, with the waits, and the items marked done that name the
	// caller their approver (ToApprove).
	List(ctx context.Context) (api.WorkListResponse, error)
	// Show reads one item with its tasks and what it waits on.
	Show(ctx context.Context, id string) (api.WorkShowResponse, error)
	// Approve approves a task, with an optional note.
	Approve(ctx context.Context, id, text string) error
}

type server struct{ c *api.Client }

// NewClient is the Client for the utena server.
func NewClient(c *api.Client) Client { return server{c} }

func (s server) List(ctx context.Context) (api.WorkListResponse, error) {
	list, err := s.c.ListWork(ctx, api.WorkQuery{All: true})
	if err != nil {
		return list, err
	}
	mine, err := s.c.ListWork(ctx, api.WorkQuery{Approver: "me", Done: true})
	if err != nil {
		return list, err
	}
	list.ToApprove = mine.Items
	return list, nil
}

func (s server) Show(ctx context.Context, id string) (api.WorkShowResponse, error) {
	return s.c.ShowWork(ctx, id)
}

func (s server) Approve(ctx context.Context, id, text string) error {
	return s.c.ApproveWork(ctx, id, text)
}
