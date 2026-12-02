package config_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/config"
)

func lookupOf(vars map[string]string) func(string) (string, bool) {
	return func(name string) (string, bool) {
		v, ok := vars[name]
		return v, ok
	}
}

func TestParseToken_TrimsTrailingNewlinesAndRefusesInteriorWhitespaceOrNothing(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		raw   string
		want  string
		valid bool
	}{
		{"plain", "abc", "abc", true},
		{"newline", "abc\n", "abc", true},
		{"crlf", "abc\r\n", "abc", true},
		{"several newlines", "abc\n\n", "abc", true},
		{"empty", "", "", false},
		{"only newline", "\n", "", false},
		{"space inside", "ab c", "", false},
		{"tab inside", "ab\tc", "", false},
		{"newline inside", "ab\nc\n", "", false},
		{"leading space", " abc", "", false},
		{"trailing space", "abc ", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := config.ParseToken(tt.raw)
			if tt.valid {
				require.NoError(t, err)
				assert.Equal(t, tt.want, got)
				return
			}
			assert.Error(t, err)
			assert.NotContains(t, err.Error(), "abc")
		})
	}
}

func TestLoadToken_TheEnvironmentWinsOverTheFileAndBothAreTrimmed(t *testing.T) {
	t.Parallel()
	cfg := filepath.Join(t.TempDir(), "config.json")
	require.NoError(t, os.WriteFile(config.TokenPath(cfg), []byte("from-file\r\n"), 0o600))

	fromFile, err := config.LoadToken(lookupOf(nil), cfg)
	require.NoError(t, err)
	assert.Equal(t, "from-file", fromFile)

	fromEnv, err := config.LoadToken(lookupOf(map[string]string{config.EnvToken: "from-env\n"}), cfg)
	require.NoError(t, err)
	assert.Equal(t, "from-env", fromEnv)
}

func TestLoadToken_NothingSetAndABadValueAreDifferentErrors(t *testing.T) {
	t.Parallel()
	cfg := filepath.Join(t.TempDir(), "config.json")

	_, err := config.LoadToken(lookupOf(nil), cfg)
	assert.ErrorIs(t, err, config.ErrNoToken)
	_, err = config.LoadToken(lookupOf(nil), "")
	assert.ErrorIs(t, err, config.ErrNoToken)

	_, err = config.LoadToken(lookupOf(map[string]string{config.EnvToken: "a b"}), cfg)
	var tokenErr *config.TokenError
	require.ErrorAs(t, err, &tokenErr)
	assert.NotContains(t, err.Error(), "a b")

	require.NoError(t, os.WriteFile(config.TokenPath(cfg), []byte("x y\n"), 0o600))
	_, err = config.LoadToken(lookupOf(nil), cfg)
	require.ErrorAs(t, err, &tokenErr)
	assert.Contains(t, err.Error(), config.TokenPath(cfg))
}

func TestSaveToken_WritesTheTokenAndANewlineWithMode0600NextToTheConfigFile(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	cfg := filepath.Join(dir, "sub", "config.json")

	require.NoError(t, config.SaveToken(cfg, "secret-token"))

	path := filepath.Join(dir, "sub", "token")
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, "secret-token\n", string(data))
	info, err := os.Stat(path)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
	entries, err := os.ReadDir(filepath.Join(dir, "sub"))
	require.NoError(t, err)
	assert.Len(t, entries, 1)
}
