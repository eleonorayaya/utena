package dirobjects

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"

	"github.com/eleonorayaya/utena/internal/artifact"
	"github.com/eleonorayaya/utena/internal/atomicfile"
)

var _ artifact.Objects = (*Dir)(nil)

var keyPattern = regexp.MustCompile(`^[a-z0-9]+$`)

type Dir struct {
	root string
}

func New(root string) (*Dir, error) {
	if err := os.MkdirAll(root, 0o700); err != nil {
		return nil, fmt.Errorf("create the artifact directory: %w", err)
	}
	return &Dir{root: root}, nil
}

func (d *Dir) path(key string) (string, error) {
	if !keyPattern.MatchString(key) {
		return "", fmt.Errorf("object key %q must match %s", key, keyPattern)
	}
	return filepath.Join(d.root, key), nil
}

func (d *Dir) Put(ctx context.Context, key string, r io.Reader, _ int64, _ string) error {
	path, err := d.path(key)
	if err != nil {
		return err
	}
	return atomicfile.Write(path, readerWithContext{ctx: ctx, r: r}, 0o600, nil)
}

func (d *Dir) Get(_ context.Context, key string) (io.ReadCloser, error) {
	path, err := d.path(key)
	if err != nil {
		return nil, err
	}
	f, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, artifact.ErrNoObject
	}
	return f, err
}

func (d *Dir) Delete(_ context.Context, key string) error {
	path, err := d.path(key)
	if err != nil {
		return err
	}
	err = os.Remove(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

func (d *Dir) Ready(context.Context) error {
	tmp, err := os.CreateTemp(d.root, ".ready-*.tmp")
	if err != nil {
		return fmt.Errorf("the artifact directory is not writable: %w", err)
	}
	_ = tmp.Close()
	return os.Remove(tmp.Name())
}

type readerWithContext struct {
	ctx context.Context
	r   io.Reader
}

func (r readerWithContext) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.r.Read(p)
}
