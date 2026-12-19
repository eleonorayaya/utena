package workspace

import "context"

type Files interface {
	MkdirTemp(ctx context.Context, pattern string) (string, error)
	ReadDir(ctx context.Context, dir string) ([]string, error)
	ReadFile(ctx context.Context, path string) (string, error)
	RemoveAll(ctx context.Context, path string) error
}
