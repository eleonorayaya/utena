package main

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestConfigSetServer_WritesTheFile(t *testing.T) {
	t.Parallel()

	t.Run("creates the file and directory with mode 0600", func(t *testing.T) {
		t.Parallel()
		path := filepath.Join(t.TempDir(), "new", "dir", "config.json")
		code, stdout, stderr := runWithEnv(t, envWith(t, map[string]string{"UTENA_CONFIG": path}), "config", "set", "server", "http://host:8484")

		assert.Equal(t, 0, code, stderr)
		assert.Empty(t, stdout)
		assert.Empty(t, stderr)
		info, err := os.Stat(path)
		require.NoError(t, err)
		assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
		assert.JSONEq(t, `{"client":{"server":"http://host:8484"}}`, read(t, path))
	})

	t.Run("uses the user config directory when UTENA_CONFIG is unset", func(t *testing.T) {
		t.Parallel()
		env := envWith(t, nil)
		dir, _ := env.userConfigDir()

		code, _, stderr := runWithEnv(t, env, "config", "set", "server", "http://h")

		assert.Equal(t, 0, code, stderr)
		assert.FileExists(t, filepath.Join(dir, "utena", "config.json"))
	})

	t.Run("keeps unrelated keys, including the server section", func(t *testing.T) {
		t.Parallel()
		path := filepath.Join(t.TempDir(), "config.json")
		require.NoError(t, os.WriteFile(path, []byte(`{"client":{"server":"http://old"},"server":{"listen":"127.0.0.1:9","database_url":"postgres://x","shutdown_timeout":"3s"}}`), 0o644))

		code, _, stderr := runWithEnv(t, envWith(t, map[string]string{"UTENA_CONFIG": path}), "config", "set", "server", "http://new")

		assert.Equal(t, 0, code, stderr)
		assert.JSONEq(t, `{"client":{"server":"http://new"},"server":{"listen":"127.0.0.1:9","database_url":"postgres://x","shutdown_timeout":"3s"}}`, read(t, path))
		info, err := os.Stat(path)
		require.NoError(t, err)
		assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
	})

	t.Run("stores the URL without a trailing slash", func(t *testing.T) {
		t.Parallel()
		tests := map[string]string{"http://host:8484": "http://host:8484", "https://host/": "https://host"}
		for given, want := range tests {
			path := filepath.Join(t.TempDir(), "config.json")
			code, _, stderr := runWithEnv(t, envWith(t, map[string]string{"UTENA_CONFIG": path}), "config", "set", "server", given)
			assert.Equal(t, 0, code, stderr)
			assert.JSONEq(t, `{"client":{"server":"`+want+`"}}`, read(t, path))
		}
	})

	t.Run("leaves no temp file behind", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		path := filepath.Join(dir, "config.json")
		code, _, _ := runWithEnv(t, envWith(t, map[string]string{"UTENA_CONFIG": path}), "config", "set", "server", "http://h")
		assert.Equal(t, 0, code)
		entries, err := os.ReadDir(dir)
		require.NoError(t, err)
		assert.Len(t, entries, 1)
	})
}

func TestConfigSetServer_RejectsABadURLWithExitTwoAndLeavesTheFile(t *testing.T) {
	t.Parallel()

	for _, bad := range []string{"host:8484", "ftp://h", "http://", "http://h?x=1", "http://h?", "http://h#f", ""} {
		t.Run(bad, func(t *testing.T) {
			t.Parallel()
			path := filepath.Join(t.TempDir(), "config.json")
			const original = `{"client":{"server":"http://old"}}`
			require.NoError(t, os.WriteFile(path, []byte(original), 0o644))

			code, stdout, stderr := runWithEnv(t, envWith(t, map[string]string{"UTENA_CONFIG": path}), "config", "set", "server", bad)

			assert.Equal(t, 2, code)
			assert.Empty(t, stdout)
			assert.Contains(t, stderr, "utena:")
			assert.Equal(t, original, read(t, path))
		})
	}
}

func TestConfigSetServer_UndecodableFileExitsOneAndIsUntouched(t *testing.T) {
	t.Parallel()

	for name, body := range map[string]string{
		"unknown key":    `{"client":{"server":"http://old"},"mystery":1}`,
		"unknown nested": `{"server":{"mystery":1}}`,
		"invalid json":   `{"client":`,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			path := filepath.Join(t.TempDir(), "config.json")
			require.NoError(t, os.WriteFile(path, []byte(body), 0o644))

			code, _, stderr := runWithEnv(t, envWith(t, map[string]string{"UTENA_CONFIG": path}), "config", "set", "server", "http://h")

			assert.Equal(t, 1, code)
			assert.Contains(t, stderr, path)
			assert.Equal(t, body, read(t, path))
		})
	}
}

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	require.NoError(t, err)
	return string(b)
}

func TestConfigSetHost(t *testing.T) {
	t.Parallel()

	t.Run("saves a valid name and keeps the rest", func(t *testing.T) {
		t.Parallel()
		path := filepath.Join(t.TempDir(), "config.json")
		require.NoError(t, os.WriteFile(path, []byte(`{"client":{"server":"http://old"}}`), 0o644))

		code, stdout, stderr := runWithEnv(t, envWith(t, map[string]string{"UTENA_CONFIG": path}), "config", "set", "host", "my-box")

		assert.Equal(t, 0, code, stderr)
		assert.Empty(t, stdout)
		assert.JSONEq(t, `{"client":{"server":"http://old","host":"my-box"}}`, read(t, path))
	})

	t.Run("refuses a bad name, changes nothing and calls no utena server", func(t *testing.T) {
		t.Parallel()
		var hits atomic.Int64
		srv := httptest.NewServer(fakeHandler(knownHosts, &hits))
		t.Cleanup(srv.Close)
		path := filepath.Join(t.TempDir(), "config.json")
		original := `{"client":{"server":"` + srv.URL + `"}}`
		require.NoError(t, os.WriteFile(path, []byte(original), 0o644))

		for _, bad := range []string{"Upper", "a b", "a/b", "-x", "", strings.Repeat("a", 64)} {
			code, stdout, stderr := runWithEnv(t, envWith(t, map[string]string{"UTENA_CONFIG": path}), "config", "set", "host", "--", bad)

			assert.Equal(t, 2, code, "%q: %s", bad, stderr)
			assert.Empty(t, stdout)
			assert.Contains(t, stderr, "NAME")
			assert.JSONEq(t, original, read(t, path))
		}
		assert.Zero(t, hits.Load())
	})
}
