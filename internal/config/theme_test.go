package config_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/config"
)

func writeTheme(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "theme.json")
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
	return path
}

func TestLoadTheme_NoFileIsTheDefaultWithoutAWarning(t *testing.T) {
	t.Parallel()

	theme, warning := config.LoadTheme(filepath.Join(t.TempDir(), "theme.json"))
	assert.Empty(t, warning)
	assert.Empty(t, theme.Tokens)
}

func TestLoadTheme_ReadsTokensAndBase(t *testing.T) {
	t.Parallel()

	theme, warning := config.LoadTheme(writeTheme(t, `{
  "name": "Example dusk",
  "base": "dark",
  "tokens": {
    "accent": { "light": "#5A3FD8", "dark": "#B49BFF" },
    "muted": "#C77DFF",
    "wait": { "dark": "#FFC857" },
    "error": "#f00"
  }
}`))
	assert.Empty(t, warning)
	assert.Equal(t, "Example dusk", theme.Name)
	assert.Equal(t, "dark", theme.Base)
	assert.Equal(t, config.ThemeColor{Light: "#5a3fd8", Dark: "#b49bff"}, theme.Tokens["accent"])
	assert.Equal(t, config.ThemeColor{Light: "#c77dff", Dark: "#c77dff"}, theme.Tokens["muted"])
	assert.Equal(t, config.ThemeColor{Dark: "#ffc857"}, theme.Tokens["wait"])
	assert.Equal(t, config.ThemeColor{Light: "#ff0000", Dark: "#ff0000"}, theme.Tokens["error"])
}

func TestLoadTheme_IgnoredValuesKeepTheRest(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		content string
		ignored int
		kept    string
	}{
		{"an unknown token", `{"tokens":{"nope":"#fff","accent":"#111111"}}`, 1, "accent"},
		{"an invalid colour", `{"tokens":{"accent":"red","wait":"#222222"}}`, 1, "wait"},
		{"a colour of the wrong type", `{"tokens":{"accent":5,"wait":"#222222"}}`, 1, "wait"},
		{"a short hex that is not hex", `{"tokens":{"accent":"#xyz","wait":"#222222"}}`, 1, "wait"},
		{"one bad half", `{"tokens":{"accent":{"light":"nope","dark":"#333333"}}}`, 1, "accent"},
		{"an unknown half", `{"tokens":{"accent":{"dim":"#333333","dark":"#444444"}}}`, 1, "accent"},
		{"two bad values", `{"tokens":{"nope":"#fff","accent":"zzz","wait":"#222222"}}`, 2, "wait"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			theme, warning := config.LoadTheme(writeTheme(t, tt.content))
			assert.Equal(t, "theme.json: "+map[int]string{1: "1", 2: "2"}[tt.ignored]+" values ignored", warning)
			assert.Contains(t, theme.Tokens, tt.kept)
		})
	}
}

func TestLoadTheme_RemovedTokensAreAcceptedSilently(t *testing.T) {
	t.Parallel()

	content := `{"tokens":{"accent_alt":"#111111","faint":"zzz","border":5,"bar":"#222222","on_accent":"#333333","working":"#444444","ok":"#555555","done":"#666666",
"pill_wait":"#777777","pill_blocked":"#888888","pill_working":"#999999","pill_ok":"#aaaaaa","pill_accent":"#bbbbbb"}}`
	theme, warning := config.LoadTheme(writeTheme(t, content))
	assert.Empty(t, warning)
	assert.Empty(t, theme.Tokens)

	_, warning = config.LoadTheme(writeTheme(t, `{"tokens":{"accent_alt":"#111111","pill_x":"#222222"}}`))
	assert.Equal(t, "theme.json: 1 values ignored", warning)
}

func TestLoadTheme_ABadFileIsTheWholeDefaultAndOneWarning(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		content string
		reason  string
	}{
		{"not JSON", `{"tokens": {`, "not valid theme JSON"},
		{"tokens of the wrong type", `{"tokens": 5}`, "not valid theme JSON"},
		{"a name of the wrong type", `{"name": 5}`, "not valid theme JSON"},
		{"an unknown base", `{"base":"sepia"}`, `unknown base "sepia"`},
		{"too large", strings.Repeat(" ", 65*1024) + "{}", "larger than 64 KiB"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			theme, warning := config.LoadTheme(writeTheme(t, tt.content))
			assert.Empty(t, theme.Tokens)
			assert.Empty(t, theme.Base)
			assert.True(t, strings.HasPrefix(warning, "theme.json: "+tt.reason), warning)
			assert.True(t, strings.HasSuffix(warning, "; using the default theme"), warning)
			assert.Equal(t, 1, strings.Count(warning, "using the default theme"))
		})
	}
}

func TestLoadTheme_ADirectoryIsABadFile(t *testing.T) {
	t.Parallel()

	_, warning := config.LoadTheme(t.TempDir())
	assert.Contains(t, warning, "cannot read it")
	assert.Contains(t, warning, "using the default theme")
}

func TestThemePath_EnvThenBesideTheConfig(t *testing.T) {
	t.Parallel()

	home := func() (string, error) { return "/home/c", nil }
	got, err := config.ThemePath(func(name string) (string, bool) { return "/x/t.json", name == config.EnvTheme }, home)
	require.NoError(t, err)
	assert.Equal(t, "/x/t.json", got)

	got, err = config.ThemePath(func(name string) (string, bool) { return "/x/c.json", name == config.EnvConfig }, home)
	require.NoError(t, err)
	assert.Equal(t, "/x/theme.json", got)

	got, err = config.ThemePath(func(string) (string, bool) { return "", false }, home)
	require.NoError(t, err)
	assert.Equal(t, filepath.Join("/home/c", "utena", "theme.json"), got)
}
