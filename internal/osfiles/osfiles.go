package osfiles

import (
	"context"
	"os"
	"path/filepath"

	"github.com/eleonorayaya/utena/internal/workspace"
)

type OS struct{}

var _ workspace.Files = OS{}

func (OS) MkdirTemp(_ context.Context, pattern string) (string, error) {
	dir, err := os.MkdirTemp("", pattern)
	if err != nil {
		return "", err
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		_ = os.RemoveAll(dir)
		return "", err
	}
	return abs, nil
}

func (OS) ReadDir(_ context.Context, dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	names := make([]string, len(entries))
	for i, entry := range entries {
		names[i] = entry.Name()
	}
	return names, nil
}

func (OS) ReadFile(_ context.Context, path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

func (OS) RemoveAll(_ context.Context, path string) error {
	return os.RemoveAll(path)
}
