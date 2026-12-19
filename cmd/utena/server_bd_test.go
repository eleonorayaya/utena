package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/rex"
	"github.com/eleonorayaya/utena/internal/workspace"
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

func noSleep(context.Context, time.Duration) error { return nil }

func TestServerBD_WaitsForDoltAndThenCarriesOn(t *testing.T) {
	t.Parallel()
	s := newBDSidecar(t, nil)
	s.prepared(t)
	attempts := 0
	s.env.sleep = noSleep
	s.env.dial = func(context.Context, string) error {
		attempts++
		if attempts <= 2 {
			return errors.New("refused")
		}
		return nil
	}

	code, _, stderr := runWithEnv(t, s.env, "server", "bd")

	require.Equal(t, 0, code, stderr)
	assert.Len(t, s.calls, 1)
	assert.Equal(t, 1, strings.Count(stderr, "waiting for the work database server at 127.0.0.1:4444"), stderr)
	assert.Equal(t, 1, strings.Count(stderr, "answered at 127.0.0.1:4444"), stderr)
}

func TestServerBD_WithoutBeadsItWaitsThenDialsAgainAndRunsInit(t *testing.T) {
	t.Parallel()
	s := newBDSidecar(t, nil)
	s.env.sleep = noSleep
	attempts := 0
	s.env.dial = func(context.Context, string) error {
		attempts++
		if attempts <= 2 {
			return errors.New("refused")
		}
		return nil
	}

	_, _, stderr := runWithEnv(t, s.env, "server", "bd")

	assert.Equal(t, 1, strings.Count(stderr, "waiting for the work database server at 127.0.0.1:4444"), stderr)
	assert.Equal(t, 1, strings.Count(stderr, "answered at 127.0.0.1:4444"), stderr)
	assert.Equal(t, 4, attempts, "two failed waits, the successful wait, then Prepare's own dial")
}

func TestServerBD_ADoltThatAnswersAtOncePrintsNothing(t *testing.T) {
	t.Parallel()
	s := newBDSidecar(t, nil)
	s.prepared(t)
	s.env.sleep = noSleep

	code, _, stderr := runWithEnv(t, s.env, "server", "bd")

	require.Equal(t, 0, code, stderr)
	assert.NotContains(t, stderr, "waiting")
	assert.NotContains(t, stderr, "answered")
}

func TestServerBD_StoppedWhileWaitingExitsFourAndMakesNothing(t *testing.T) {
	t.Parallel()
	s := newBDSidecar(t, nil)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	attempts := 0
	s.env.dial = func(context.Context, string) error {
		attempts++
		return errors.New("refused")
	}
	s.env.sleep = func(ctx context.Context, _ time.Duration) error {
		if attempts >= 3 {
			cancel()
		}
		return ctx.Err()
	}
	var stdout bytes.Buffer
	stderr := &lockedBuffer{}

	code := runWithEnvironment(ctx, []string{"server", "bd"}, &stdout, stderr, testServices(&rex.FakeRunner{}, &workspace.FakeFiles{}), s.env)

	assert.Equal(t, 4, code, stderr.String())
	assert.Greater(t, attempts, 1)
	assert.Contains(t, stderr.String(), "waiting for the work database server at 127.0.0.1:4444")
	assert.Contains(t, stderr.String(), "stopped while waiting for the work database server at 127.0.0.1:4444")
	assert.NoDirExists(t, filepath.Join(s.dir, ".beads"))
	assert.Empty(t, s.calls)
}

func TestServerBD_AMissingBdExitsFourWithoutWaiting(t *testing.T) {
	t.Parallel()
	s := newBDSidecar(t, nil)
	s.env.lookPath = func(string) (string, error) { return "", errors.New("not found") }
	dials := 0
	s.env.dial = func(context.Context, string) error {
		dials++
		return errors.New("refused")
	}
	s.env.sleep = noSleep

	code, _, stderr := runWithEnv(t, s.env, "server", "bd")

	assert.Equal(t, 4, code, stderr)
	assert.Contains(t, stderr, "bd was not found on the server's host")
	assert.NotContains(t, stderr, "waiting")
	assert.Zero(t, dials)
}

func TestServerBD_NoWayToDialExitsFourWithoutWaiting(t *testing.T) {
	t.Parallel()
	s := newBDSidecar(t, nil)
	s.env.dial = nil

	code, _, stderr := runWithEnv(t, s.env, "server", "bd")

	assert.Equal(t, 4, code, stderr)
	assert.Contains(t, stderr, "no way to reach the work database server")
	assert.NotContains(t, stderr, "waiting")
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
