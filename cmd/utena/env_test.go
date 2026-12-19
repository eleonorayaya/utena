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
	env, _ := envWithSidecar(t, vars)
	return env
}

func envWithSidecar(t *testing.T, vars map[string]string) (environment, *sidecar) {
	t.Helper()
	side := newSidecar(t)
	all := side.vars()
	for k, v := range vars {
		all[k] = v
	}
	dir := t.TempDir()
	cache := t.TempDir()
	return environment{
		lookup: func(name string) (string, bool) {
			v, ok := all[name]
			return v, ok
		},
		userConfigDir: func() (string, error) { return dir, nil },
		userHomeDir:   func() (string, error) { return dir, nil },
		userCacheDir:  func() (string, error) { return cache, nil },
	}, side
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
