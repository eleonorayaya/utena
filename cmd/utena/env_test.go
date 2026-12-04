package main

import (
	"bytes"
	"context"
	"sync"
	"testing"

	"github.com/eleonorayaya/utena/internal/rex"
	"github.com/eleonorayaya/utena/internal/workspace"
)

func envWith(t *testing.T, vars map[string]string) environment {
	t.Helper()
	dir := t.TempDir()
	return environment{
		lookup: func(name string) (string, bool) {
			v, ok := vars[name]
			return v, ok
		},
		userConfigDir: func() (string, error) { return dir, nil },
		userHomeDir:   func() (string, error) { return dir, nil },
	}
}

func runWithEnv(t *testing.T, env environment, args ...string) (int, string, string) {
	t.Helper()
	var stdout bytes.Buffer
	stderr := &lockedBuffer{}
	code := runWithEnvironment(context.Background(), args, &stdout, stderr, testServices(&rex.FakeRunner{}, &workspace.FakeFiles{}), env)
	return code, stdout.String(), stderr.String()
}

type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}
