package work

import (
	"context"

	"github.com/eleonorayaya/utena/internal/api"
)

// Client is what the store needs from the server. NewClient is the real one; tests use a fake.
type Client interface {
	// List reads every work item, open and closed, with the waits: one call. Each item carries its Approver
	// and whether it is Done, so what waits for the person is a selector over this list.
	List(ctx context.Context) (api.WorkListResponse, error)
	// Whoami is the caller's own principal as the items name it (owner, person:NAME, WS.AGENT), read once at
	// the start.
	Whoami(ctx context.Context) (string, error)
	// Show reads one item with its tasks and what it waits on.
	Show(ctx context.Context, id string) (api.WorkShowResponse, error)
	// Approve approves a task, with an optional note.
	Approve(ctx context.Context, id, text string) error
}

type server struct{ c *api.Client }

// NewClient is the Client for the utena server.
func NewClient(c *api.Client) Client { return server{c} }

func (s server) List(ctx context.Context) (api.WorkListResponse, error) {
	return s.c.ListWork(ctx, api.WorkQuery{All: true})
}

func (s server) Whoami(ctx context.Context) (string, error) {
	who, err := s.c.Whoami(ctx)
	return who.Principal, err
}

func (s server) Show(ctx context.Context, id string) (api.WorkShowResponse, error) {
	return s.c.ShowWork(ctx, id)
}

func (s server) Approve(ctx context.Context, id, text string) error {
	return s.c.ApproveWork(ctx, id, text)
}
