package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func tokenEnv(t *testing.T, cfg, stdin string) environment {
	t.Helper()
	env := envWith(t, map[string]string{"UTENA_CONFIG": cfg})
	env.stdin = strings.NewReader(stdin)
	return env
}

func TestConfigSetToken_WritesTheTokenFileWithMode0600AndLeavesConfigJSONAlone(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	cfg := filepath.Join(dir, "config.json")
	original := `{"client":{"server":"http://127.0.0.1:1"}}`
	require.NoError(t, os.WriteFile(cfg, []byte(original), 0o644))
	info, err := os.Stat(cfg)
	require.NoError(t, err)

	code, stdout, stderr := runWithEnv(t, tokenEnv(t, cfg, "a-token-from-stdin\r\n"), "config", "set", "token")

	assert.Equal(t, 0, code, stderr)
	assert.Empty(t, stdout)
	assert.Empty(t, stderr)
	assert.Equal(t, "a-token-from-stdin\n", read(t, filepath.Join(dir, "token")))
	tokenInfo, err := os.Stat(filepath.Join(dir, "token"))
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), tokenInfo.Mode().Perm())
	assert.Equal(t, original, read(t, cfg))
	after, err := os.Stat(cfg)
	require.NoError(t, err)
	assert.Equal(t, info.ModTime(), after.ModTime())
}

func TestConfigSetToken_AnArgumentOrABadValueExitsTwoWithoutWritingOrEchoing(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		stdin string
		args  []string
	}{
		{"argument", "from-stdin", []string{"secret-in-argv"}},
		{"empty stdin", "", nil},
		{"only a newline", "\n", nil},
		{"interior whitespace", "secret with space\n", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			cfg := filepath.Join(dir, "config.json")

			code, stdout, stderr := runWithEnv(t, tokenEnv(t, cfg, tt.stdin), append([]string{"config", "set", "token"}, tt.args...)...)

			assert.Equal(t, 2, code, stderr)
			assert.Empty(t, stdout)
			assert.NotContains(t, stderr, "secret")
			assert.NoFileExists(t, filepath.Join(dir, "token"))
			assert.NoFileExists(t, cfg)
		})
	}
}
