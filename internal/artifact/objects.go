package artifact

import (
	"context"
	"errors"
	"io"
)

var ErrNoObject = errors.New("no such object")

type Objects interface {
	Put(ctx context.Context, key string, r io.Reader, size int64, contentType string) error
	Get(ctx context.Context, key string) (io.ReadCloser, error)
	Delete(ctx context.Context, key string) error
	Ready(ctx context.Context) error
}
