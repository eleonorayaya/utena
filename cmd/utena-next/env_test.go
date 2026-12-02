package main

import (
	"bytes"
	"context"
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
	}
}

func runWithEnv(t *testing.T, env environment, args ...string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := runWithEnvironment(context.Background(), args, &stdout, &stderr, workspace.NewService(rex.NewClient(&rex.FakeRunner{}), &workspace.FakeFiles{}, workspace.FixedSuffix("t0")), env)
	return code, stdout.String(), stderr.String()
}
