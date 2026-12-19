package comments

import (
	"context"

	"github.com/eleonorayaya/utena/internal/api"
)

// Client is what the store needs from the server. NewClient is the real one; tests use tuitest.FakeComments.
type Client interface {
	// List reads the comments on one version of an artifact.
	List(ctx context.Context, item, name string, version int) ([]api.Comment, error)
	// Add writes a draft on lines from..to of one version.
	Add(ctx context.Context, item, name string, version, from, to int, body string) error
	// Edit changes the text of a draft.
	Edit(ctx context.Context, item string, number int, body string) error
	// Delete removes a draft.
	Delete(ctx context.Context, item string, number int) error
	// Reply adds a reply to a sent thread.
	Reply(ctx context.Context, item string, number int, body string) error
	// Resolve marks a sent thread resolved; one that already is, is a conflict.
	Resolve(ctx context.Context, item string, number int) error
	// Send sends every draft on the item as one review, and with sendBack sends the item back with body as the reason.
	Send(ctx context.Context, item, body string, sendBack bool) (api.ReviewResult, error)
}

type server struct{ c *api.Client }

// NewClient is the Client for the utena server.
func NewClient(c *api.Client) Client { return server{c} }

func (s server) List(ctx context.Context, item, name string, version int) ([]api.Comment, error) {
	return s.c.ListComments(ctx, item, name, version)
}

func (s server) Add(ctx context.Context, item, name string, version, from, to int, body string) error {
	_, err := s.c.AddComment(ctx, item, name, api.NewCommentRequest{Version: version, LineFrom: from, LineTo: to, Body: body})
	return err
}

func (s server) Edit(ctx context.Context, item string, number int, body string) error {
	_, err := s.c.EditComment(ctx, item, number, body)
	return err
}

func (s server) Reply(ctx context.Context, item string, number int, body string) error {
	_, err := s.c.ReplyComment(ctx, item, number, body)
	return err
}

func (s server) Resolve(ctx context.Context, item string, number int) error {
	_, err := s.c.ResolveComment(ctx, item, number)
	return err
}

func (s server) Send(ctx context.Context, item, body string, sendBack bool) (api.ReviewResult, error) {
	return s.c.SendReview(ctx, item, body, sendBack)
}

func (s server) Delete(ctx context.Context, item string, number int) error {
	return s.c.DeleteComment(ctx, item, number)
}
