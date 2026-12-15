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
	// Me is the caller's own principal as the items name it (owner, person:NAME), read once at the start.
	Me(ctx context.Context) (string, error)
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

// Me asks the server who "me" is, with the calls it can already answer: the approver of an item the caller
// approves, else the creator of one the caller created. A caller with neither is the owner, the default
// principal of a person without a name.
func (s server) Me(ctx context.Context) (string, error) {
	mine, err := s.c.ListWork(ctx, api.WorkQuery{Approver: "me", All: true})
	if err != nil {
		return "", err
	}
	if len(mine.Items) > 0 && mine.Items[0].Approver != "" {
		return mine.Items[0].Approver, nil
	}
	made, err := s.c.ListWork(ctx, api.WorkQuery{Creator: "me", All: true})
	if err != nil {
		return "", err
	}
	if len(made.Items) > 0 && made.Items[0].Creator != "" {
		return made.Items[0].Creator, nil
	}
	return "owner", nil
}

func (s server) Show(ctx context.Context, id string) (api.WorkShowResponse, error) {
	return s.c.ShowWork(ctx, id)
}

func (s server) Approve(ctx context.Context, id, text string) error {
	return s.c.ApproveWork(ctx, id, text)
}
