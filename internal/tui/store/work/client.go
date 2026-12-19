package work

import (
	"context"

	"github.com/eleonorayaya/utena/internal/api"
)

// Client is what the store needs from the server. NewClient is the real one; tests use tuitest.FakeWork.
type Client interface {
	// List reads every work item, open and closed, in one call.
	List(ctx context.Context) (api.WorkListResponse, error)
	// Show reads one item.
	Show(ctx context.Context, id string) (api.WorkItem, error)
	// Whoami is the caller's own principal as the items name it (owner, person:NAME, WS.AGENT).
	Whoami(ctx context.Context) (string, error)
	// Approve approves the item, with an optional text.
	Approve(ctx context.Context, id, text string) error
	// SendBack sends the item back to its holder with a reason.
	SendBack(ctx context.Context, id, reason string) error
	// Done marks the item done.
	Done(ctx context.Context, id string) error
	// Edit changes the title, description or acceptance of the item, whichever are set.
	Edit(ctx context.Context, e EditMsg) error
	// New creates an item and answers its ID.
	New(ctx context.Context, req api.NewWorkRequest) (string, error)
}

type server struct{ c *api.Client }

// NewClient is the Client for the utena server.
func NewClient(c *api.Client) Client { return server{c} }

func (s server) List(ctx context.Context) (api.WorkListResponse, error) {
	return s.c.ListWork(ctx, api.WorkQuery{All: true})
}

func (s server) Show(ctx context.Context, id string) (api.WorkItem, error) {
	out, err := s.c.ShowWork(ctx, id)
	return out.Item, err
}

func (s server) Whoami(ctx context.Context) (string, error) {
	who, err := s.c.Whoami(ctx)
	return who.Principal, err
}

func (s server) SendBack(ctx context.Context, id, reason string) error {
	return s.c.SendBackWork(ctx, id, reason)
}

func (s server) Done(ctx context.Context, id string) error { return s.c.DoneWork(ctx, id, "") }

func (s server) Edit(ctx context.Context, e EditMsg) error {
	// The text first, then the title, as utena work edit does.
	if e.Description != nil || e.Acceptance != nil {
		if err := s.c.SetWorkText(ctx, e.ID, api.WorkTextRequest{Description: e.Description, Acceptance: e.Acceptance}); err != nil {
			return err
		}
	}
	if e.Title != nil {
		return s.c.RetitleWork(ctx, e.ID, *e.Title)
	}
	return nil
}

func (s server) New(ctx context.Context, req api.NewWorkRequest) (string, error) {
	return s.c.NewWork(ctx, req)
}

func (s server) Approve(ctx context.Context, id, text string) error {
	return s.c.ApproveWork(ctx, id, text)
}
