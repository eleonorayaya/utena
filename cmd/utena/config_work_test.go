package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func workEnv(t *testing.T, path string) environment {
	t.Helper()
	return envWith(t, map[string]string{"UTENA_CONFIG": path})
}

func TestConfigSetWork_WritesTheThreeKeysAndKeepsTheRest(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "config.json")
	require.NoError(t, os.WriteFile(path, []byte(`{"client":{"server":"http://old","host":"h"},"server":{"listen":"127.0.0.1:9"}}`), 0o644))

	code, stdout, stderr := runWithEnv(t, workEnv(t, path), "config", "set", "work", "/w/dir", "--shared-dir", "/w/shared", "--port", "3400")

	assert.Equal(t, 0, code, stderr)
	assert.Empty(t, stdout)
	assert.Empty(t, stderr)
	assert.JSONEq(t, `{"client":{"server":"http://old","host":"h"},"server":{"listen":"127.0.0.1:9"},"work":{"dir":"/w/dir","shared_dir":"/w/shared","port":3400}}`, read(t, path))
	info, err := os.Stat(path)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
}

func TestConfigSetWork_CreatesTheFileWithMode0600(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "new", "config.json")

	code, _, stderr := runWithEnv(t, workEnv(t, path), "config", "set", "work", "/w", "--shared-dir", "/s", "--port", "1")

	assert.Equal(t, 0, code, stderr)
	info, err := os.Stat(path)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
}

func TestConfigSetWork_AnOmittedFlagKeepsTheOldValue(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "config.json")
	require.NoError(t, os.WriteFile(path, []byte(`{"work":{"dir":"/old","shared_dir":"/s","port":3400}}`), 0o600))

	code, _, stderr := runWithEnv(t, workEnv(t, path), "config", "set", "work", "/new")
	assert.Equal(t, 0, code, stderr)
	assert.JSONEq(t, `{"work":{"dir":"/new","shared_dir":"/s","port":3400}}`, read(t, path))

	code, _, stderr = runWithEnv(t, workEnv(t, path), "config", "set", "work", "/new", "--port", "3500")
	assert.Equal(t, 0, code, stderr)
	assert.JSONEq(t, `{"work":{"dir":"/new","shared_dir":"/s","port":3500}}`, read(t, path))

	code, _, stderr = runWithEnv(t, workEnv(t, path), "config", "set", "work", "/new", "--shared-dir", "/s2")
	assert.Equal(t, 0, code, stderr)
	assert.JSONEq(t, `{"work":{"dir":"/new","shared_dir":"/s2","port":3500}}`, read(t, path))
}

func TestConfigSetWork_BadArgumentsExitTwoAndLeaveTheFile(t *testing.T) {
	t.Parallel()
	original := `{"work":{"dir":"/old","shared_dir":"/s","port":3400}}`
	tests := map[string][]string{
		"relative dir":        {"rel/dir"},
		"empty dir":           {""},
		"relative shared dir": {"/w", "--shared-dir", "rel"},
		"empty shared dir":    {"/w", "--shared-dir", ""},
		"port 0":              {"/w", "--port", "0"},
		"port 65536":          {"/w", "--port", "65536"},
		"negative port":       {"/w", "--port=-1"},
		"port not a number":   {"/w", "--port", "abc"},
		"no dir":              {},
		"two dirs":            {"/a", "/b"},
	}
	for name, args := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			path := filepath.Join(t.TempDir(), "config.json")
			require.NoError(t, os.WriteFile(path, []byte(original), 0o600))

			code, stdout, stderr := runWithEnv(t, workEnv(t, path), append([]string{"config", "set", "work"}, args...)...)

			assert.Equal(t, 2, code, stderr)
			assert.Empty(t, stdout)
			assert.Equal(t, original, read(t, path))
		})
	}

	t.Run("a bad argument creates no file", func(t *testing.T) {
		t.Parallel()
		path := filepath.Join(t.TempDir(), "config.json")
		code, _, _ := runWithEnv(t, workEnv(t, path), "config", "set", "work", "rel")
		assert.Equal(t, 2, code)
		assert.NoFileExists(t, path)
	})
}

func TestConfigSetWork_UndecodableFileExitsOneAndIsUntouched(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "config.json")
	require.NoError(t, os.WriteFile(path, []byte("{not json"), 0o600))

	code, stdout, stderr := runWithEnv(t, workEnv(t, path), "config", "set", "work", "/w")

	assert.Equal(t, 1, code, stderr)
	assert.Empty(t, stdout)
	assert.Contains(t, stderr, "config set work")
	assert.Equal(t, "{not json", read(t, path))
}

func TestConfigSetWork_KeepsTheTimeout(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "config.json")
	require.NoError(t, os.WriteFile(path, []byte(`{"work":{"dir":"/old","timeout":"45s"}}`), 0o600))

	code, _, stderr := runWithEnv(t, workEnv(t, path), "config", "set", "work", "/new", "--shared-dir", "/s", "--port", "3400")

	assert.Equal(t, 0, code, stderr)
	assert.JSONEq(t, `{"work":{"dir":"/new","shared_dir":"/s","port":3400,"timeout":"45s"}}`, read(t, path))
}

func TestConfigSetWork_DirAloneFlagsAloneAndBothAreOverrides(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "config.json")
	require.NoError(t, os.WriteFile(path, []byte(`{"work":{"dir":"/d","shared_dir":"/s","port":3400,"timeout":"9s","init_timeout":"3m"}}`), 0o600))

	code, _, stderr := runWithEnv(t, workEnv(t, path), "config", "set", "work", "--port", "33500")
	assert.Equal(t, 0, code, stderr)
	assert.JSONEq(t, `{"work":{"dir":"/d","shared_dir":"/s","port":33500,"timeout":"9s","init_timeout":"3m"}}`, read(t, path))

	code, _, stderr = runWithEnv(t, workEnv(t, path), "config", "set", "work", "--shared-dir", "/s2")
	assert.Equal(t, 0, code, stderr)
	assert.JSONEq(t, `{"work":{"dir":"/d","shared_dir":"/s2","port":33500,"timeout":"9s","init_timeout":"3m"}}`, read(t, path))

	code, _, stderr = runWithEnv(t, workEnv(t, path), "config", "set", "work", "/d2", "--port", "33600")
	assert.Equal(t, 0, code, stderr)
	assert.JSONEq(t, `{"work":{"dir":"/d2","shared_dir":"/s2","port":33600,"timeout":"9s","init_timeout":"3m"}}`, read(t, path))
}

func TestConfigSetWork_OnAFreshFileFlagsAloneWriteOnlyThatKey(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "config.json")

	code, _, stderr := runWithEnv(t, workEnv(t, path), "config", "set", "work", "--port", "33500")

	assert.Equal(t, 0, code, stderr)
	assert.JSONEq(t, `{"work":{"port":33500}}`, read(t, path))
}

func TestConfigSetWork_NoDirAndNoFlagExitsTwoAndWritesNothing(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "config.json")

	code, stdout, stderr := runWithEnv(t, workEnv(t, path), "config", "set", "work")

	assert.Equal(t, 2, code)
	assert.Empty(t, stdout)
	assert.Contains(t, stderr, "give DIR or a flag")
	assert.NoFileExists(t, path)
}

func TestConfigSetWork_HelpNamesTheDefaultsAndTheAvoidedPort(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "config.json")

	code, stdout, stderr := runWithEnv(t, workEnv(t, path), "config", "set", "work", "--help")

	assert.Equal(t, 0, code, stderr)
	for _, want := range []string{"~/utena/work", "~/utena/work-server", "31411", "3308"} {
		assert.Contains(t, stdout, want)
	}
}
