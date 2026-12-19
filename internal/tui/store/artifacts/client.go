package artifacts

import (
	"context"
	"io"

	"github.com/eleonorayaya/utena/internal/api"
)

// MaxBody is the most of one version the store reads; the rest is dropped.
const MaxBody = 4 << 20

// Client is what the store needs from the server. NewClient is the real one; tests use tuitest.FakeArtifacts.
type Client interface {
	// List reads the latest version of every artifact of the item, in one call.
	List(ctx context.Context, item string) ([]api.Artifact, error)
	// Versions reads every version of one artifact, oldest first.
	Versions(ctx context.Context, item, name string) ([]api.Artifact, error)
	// Read reads the bytes of one version.
	Read(ctx context.Context, item, name string, version int) ([]byte, error)
}

type server struct{ c *api.Client }

// NewClient is the Client for the utena server.
func NewClient(c *api.Client) Client { return server{c} }

func (s server) List(ctx context.Context, item string) ([]api.Artifact, error) {
	return s.c.ListArtifacts(ctx, item)
}

func (s server) Versions(ctx context.Context, item, name string) ([]api.Artifact, error) {
	r, err := s.c.ShowArtifact(ctx, item, name)
	return r.Versions, err
}

func (s server) Read(ctx context.Context, item, name string, version int) ([]byte, error) {
	content, err := s.c.ReadArtifact(ctx, item, name, version)
	if err != nil {
		return nil, err
	}
	defer func() { _ = content.Body.Close() }()
	return io.ReadAll(io.LimitReader(content.Body, MaxBody))
}
