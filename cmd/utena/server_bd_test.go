package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type execCall struct {
	dir  string
	path string
	argv []string
	env  []string
}

type bdSidecar struct {
	env   environment
	dir   string
	calls []execCall
}

func newBDSidecar(t *testing.T, vars map[string]string) *bdSidecar {
	t.Helper()
	s := &bdSidecar{dir: t.TempDir()}
	all := map[string]string{
		"UTENA_WORK_DIR":        s.dir,
		"UTENA_WORK_SHARED_DIR": filepath.Join(t.TempDir(), "shared"),
		"UTENA_WORK_SERVE_ADDR": "127.0.0.1:31412",
		"UTENA_WORK_PORT":       "4444",
		"BD_STRAY":              "x",
	}
	for k, v := range vars {
		all[k] = v
	}
	s.env = envWith(t, all)
	s.env.lookPath = func(string) (string, error) { return "/opt/bin/bd", nil }
	s.env.environ = func() []string { return []string{"PATH=/usr/bin", "BD_STRAY=1"} }
	s.env.dial = func(context.Context, string) error { return nil }
	s.env.exec = func(dir, path string, argv, env []string) error {
		s.calls = append(s.calls, execCall{dir, path, argv, env})
		return nil
	}
	return s
}

func (s *bdSidecar) prepared(t *testing.T) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Join(s.dir, ".beads"), 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(s.dir, ".beads", "metadata.json"), []byte(`{"dolt_database":"ut"}`), 0o600))
}

func TestServerBD_ExecsBdServeWithTheConfiguredAddressTheTokenFileAndTheWorkDirectory(t *testing.T) {
	t.Parallel()
	s := newBDSidecar(t, nil)
	s.prepared(t)

	code, _, stderr := runWithEnv(t, s.env, "server", "bd")

	require.Equal(t, 0, code, stderr)
	require.Len(t, s.calls, 1)
	call := s.calls[0]
	assert.Equal(t, s.dir, call.dir)
	assert.Equal(t, "/opt/bin/bd", call.path)
	assert.Equal(t, []string{"/opt/bin/bd", "serve", "--addr", "127.0.0.1:31412", "--auth-token-file", filepath.Join(s.dir, ".beads", "serve-token")}, call.argv)
	assert.Contains(t, call.env, "BEADS_DOLT_SERVER_PORT=4444")
	assert.Contains(t, call.env, "DO_NOT_TRACK=1")
	assert.NotContains(t, call.env, "BD_STRAY=1")
}

func TestServerBD_MakesTheTokenWhenMissingAndLeavesAnExistingOneAlone(t *testing.T) {
	t.Parallel()
	s := newBDSidecar(t, nil)
	s.prepared(t)
	path := filepath.Join(s.dir, ".beads", "serve-token")

	code, _, stderr := runWithEnv(t, s.env, "server", "bd")
	require.Equal(t, 0, code, stderr)
	first, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Regexp(t, "^[0-9a-f]{64}\\n$", string(first))
	info, err := os.Stat(path)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())

	code, _, stderr = runWithEnv(t, s.env, "server", "bd")
	require.Equal(t, 0, code, stderr)
	second, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, first, second)
	assert.Len(t, s.calls, 2)
}

func TestServerBD_ABadOrMissingServeAddressExitsTwoNamingTheKeyAndRunsNothing(t *testing.T) {
	t.Parallel()
	cases := map[string]map[string]string{
		"unset":     {"UTENA_WORK_SERVE_ADDR": ""},
		"localhost": {"UTENA_WORK_SERVE_ADDR": "localhost:31412"},
		"any":       {"UTENA_WORK_SERVE_ADDR": "0.0.0.0:31412"},
		"mapped":    {"UTENA_WORK_SERVE_ADDR": "[::ffff:127.0.0.1]:31412"},
		"port zero": {"UTENA_WORK_SERVE_ADDR": "127.0.0.1:0"},
	}
	for name, vars := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := newBDSidecar(t, vars)
			s.prepared(t)
			code, _, stderr := runWithEnv(t, s.env, "server", "bd")

			assert.Equal(t, 2, code, stderr)
			assert.Contains(t, stderr, "work.serve_addr")
			assert.Empty(t, s.calls)
			assert.NoFileExists(t, filepath.Join(s.dir, ".beads", "serve-token"))
		})
	}
}

func TestServerBD_AWorkDirectoryBdRefusesExitsTwoNamingTheKeyAndRunsNothing(t *testing.T) {
	t.Parallel()
	for _, dir := range []string{"/var/lib/utena/work", "/opt/work"} {
		t.Run(dir, func(t *testing.T) {
			t.Parallel()
			s := newBDSidecar(t, map[string]string{"UTENA_WORK_DIR": dir})
			code, _, stderr := runWithEnv(t, s.env, "server", "bd")

			assert.Equal(t, 2, code, stderr)
			assert.Contains(t, stderr, "work.dir")
			assert.Contains(t, stderr, dir)
			assert.Contains(t, stderr, "system directories")
			assert.Empty(t, s.calls)
			assert.NoDirExists(t, dir)
		})
	}
}

func TestServerBD_DoltDownExitsFourBeforeAnythingIsMade(t *testing.T) {
	t.Parallel()
	s := newBDSidecar(t, nil)
	s.env.dial = func(context.Context, string) error { return errors.New("refused") }

	code, _, stderr := runWithEnv(t, s.env, "server", "bd")

	assert.Equal(t, 4, code, stderr)
	assert.Contains(t, stderr, "not reachable at 127.0.0.1:4444")
	assert.Empty(t, s.calls)
	assert.NoFileExists(t, filepath.Join(s.dir, ".beads", "serve-token"))
}

func TestServerBD_AMissingBdExitsFour(t *testing.T) {
	t.Parallel()
	s := newBDSidecar(t, nil)
	s.prepared(t)
	s.env.lookPath = func(string) (string, error) { return "", errors.New("not found") }

	code, _, stderr := runWithEnv(t, s.env, "server", "bd")

	assert.Equal(t, 4, code, stderr)
	assert.Contains(t, stderr, "bd was not found on the server's host")
	assert.Empty(t, s.calls)
}

func TestServerBD_TheAddressCanComeFromAFlagAndAFailedExecExitsFour(t *testing.T) {
	t.Parallel()
	s := newBDSidecar(t, nil)
	s.prepared(t)
	s.env.exec = func(string, string, []string, []string) error { return errors.New("no such file") }

	code, _, stderr := runWithEnv(t, s.env, "server", "bd", "--work-serve-addr", "127.0.0.1:2000")

	assert.Equal(t, 4, code, stderr)
	assert.Contains(t, stderr, "start bd serve: no such file")
}
