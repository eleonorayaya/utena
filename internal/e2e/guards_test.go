package e2e

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func names(environ []string) []string {
	var out []string
	for _, kv := range environ {
		name, _, _ := strings.Cut(kv, "=")
		out = append(out, name)
	}
	slices.Sort(out)
	return out
}

func init() {
	add("harness: the child sees only the names the harness sets", func(t *testing.T, e *env) {
		want := []string{"DO_NOT_TRACK", "HOME", "PATH", "UTENA_CONFIG", "UTENA_TIMEOUT", "UTENA_TOKEN", "XDG_CONFIG_HOME"}
		assert.Equal(t, want, names(e.childEnv()))

		e.Env("UTENA_WORKSPACE", "ws")
		e.Env("UTENA_AGENT", "impl")
		assert.Equal(t, slices.Sorted(slices.Values(slices.Concat(want, []string{"UTENA_WORKSPACE", "UTENA_AGENT"}))), names(e.childEnv()))

		e.Env("UTENA_TIMEOUT", "5s")
		assert.Contains(t, e.childEnv(), "UTENA_TIMEOUT=5s")
		assert.NotContains(t, e.childEnv(), "UTENA_TIMEOUT="+clientTimeout)
		assert.Equal(t, 1, strings.Count(strings.Join(names(e.childEnv()), " "), "UTENA_TIMEOUT"))
		for _, kv := range e.childEnv() {
			for _, banned := range []string{"REX_", "BD_", "BEADS_", "UTENA_SERVER_URL=", "UTENA_REX="} {
				assert.False(t, strings.HasPrefix(kv, banned), kv)
			}
		}
	})

	add("harness: the CLI timeout is above load and the run limit is above it", func(t *testing.T, e *env) {
		d, err := time.ParseDuration(clientTimeout)
		require.NoError(t, err)
		assert.GreaterOrEqual(t, d, time.Minute)
		assert.Greater(t, runTimeout, d)
		assert.Contains(t, e.childEnv(), "UTENA_TIMEOUT="+clientTimeout)
	})

	add("harness: a name outside the allowed ones is not passed", func(t *testing.T, e *env) {
		assert.NotContains(t, allowedEnv, "UTENA_SERVER_URL")
		assert.NotContains(t, allowedEnv, "UTENA_REX")
	})

	add("harness: the binary, config and home are in the temp directory", func(t *testing.T, e *env) {
		assert.True(t, strings.HasPrefix(e.configPath(), e.tmp))
		assert.Equal(t, e.tmp, filepath.Dir(e.configPath()))
		_, err := os.Stat(e.bin)
		require.NoError(t, err)
		assert.NotEqual(t, e.tmp, filepath.Dir(e.bin), "the binary is built apart from the case's directory")
		assert.True(t, strings.HasPrefix(e.Server.URL, "http://127.0.0.1:"), e.Server.URL)
	})

	add("harness: without a token the CLI says so, so none leaks in", func(t *testing.T, e *env) {
		e.noToken = true

		res := e.Run("work", "ls")

		assert.NotEqual(t, 0, res.Code)
		assert.Contains(t, strings.ToLower(res.Stderr), "token")
		assert.Empty(t, e.Shim.Calls())
	})
}
