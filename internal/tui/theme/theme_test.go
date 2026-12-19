package theme

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/config"
)

func TestThemeFileOverridesAndMissingRolesFallBack(t *testing.T) {
	file := config.Theme{Tokens: map[string]config.ThemeColor{
		"brand": {Light: "#010203", Dark: "#040506"},
		"text":  {Light: "#111111", Dark: "#222222"},
	}}
	light := New(file, false, false)
	r, g, b, _ := light.Color(RoleBrand).RGBA()
	assert.Equal(t, [3]uint32{1, 2, 3}, [3]uint32{r >> 8, g >> 8, b >> 8})
	// needs and new follow brand when the file does not name them
	r, g, b, _ = light.Color(RoleNeeds).RGBA()
	assert.Equal(t, [3]uint32{1, 2, 3}, [3]uint32{r >> 8, g >> 8, b >> 8})
	dark := New(file, true, false)
	r, g, b, _ = dark.Color(RoleBrand).RGBA()
	assert.Equal(t, [3]uint32{4, 5, 6}, [3]uint32{r >> 8, g >> 8, b >> 8})
	// a role with no file value and no borrowed one gets the built-in default
	assert.NotNil(t, light.Color(RoleAdded))
	for _, role := range Roles {
		assert.NotNil(t, New(config.Theme{}, true, false).Color(role), role)
	}
}

// TestEveryRoleHasABuiltInColourInBothModes is the one place both halves of the built-in colours are covered: no
// other test or golden varies the theme.
func TestEveryRoleHasABuiltInColourInBothModes(t *testing.T) {
	for _, r := range Roles {
		assert.NotEmpty(t, builtin[r].Light, "%s has no light colour", r)
		assert.NotEmpty(t, builtin[r].Dark, "%s has no dark colour", r)
	}
}

func TestEveryRoleIsAKnownThemeToken(t *testing.T) {
	for _, r := range Roles {
		_, ok := builtin[r]
		assert.True(t, ok, "no default for %s", r)
		found := false
		for _, tok := range config.ThemeTokens {
			found = found || tok == string(r)
		}
		assert.True(t, found, "config.ThemeTokens lacks %s", r)
	}
}

func TestADesignThemeFileResolvesEveryRoleFromTheFile(t *testing.T) {
	var sb strings.Builder
	sb.WriteString(`{"name":"t","base":"light","tokens":{`)
	want := map[Role][3]uint32{}
	for i, r := range Roles {
		if i > 0 {
			sb.WriteString(",")
		}
		v := uint32(i + 1)
		want[r] = [3]uint32{v, v + 1, v + 2}
		fmt.Fprintf(&sb, `"%s":"#%02x%02x%02x"`, r, v, v+1, v+2)
	}
	sb.WriteString("}}")
	path := filepath.Join(t.TempDir(), "theme.json")
	require.NoError(t, os.WriteFile(path, []byte(sb.String()), 0o600))
	file, warning := config.LoadTheme(path)
	assert.Empty(t, warning)
	for _, dark := range []bool{false, true} {
		th := New(file, dark, false)
		for r, w := range want {
			rr, g, b, _ := th.Color(r).RGBA()
			assert.Equal(t, w, [3]uint32{rr >> 8, g >> 8, b >> 8}, "%s dark=%v", r, dark)
		}
	}
}

func TestRoleNamesAreTheDesignsNames(t *testing.T) {
	var got []string
	for _, r := range Roles {
		got = append(got, string(r))
	}
	assert.Equal(t, []string{
		"bg", "bg-raised", "text-strong", "text", "text-secondary", "text-muted", "text-faint",
		"brand", "on-brand", "needs", "new", "mark", "done", "progress", "working", "blocked", "sentback", "external",
		"link", "code", "heading", "added", "removed", "modified", "error", "on-error", "cursor",
		"line-number", "syn-string", "syn-number", "syn-type", "diff-hunk", "bg-selected",
	}, got)
}

func TestNewDiffRolesFallBackWhenAThemeLacksThem(t *testing.T) {
	file := config.Theme{Tokens: map[string]config.ThemeColor{
		"text-faint": {Light: "#010101", Dark: "#010101"},
		"modified":   {Light: "#020202", Dark: "#020202"},
		"code":       {Light: "#030303", Dark: "#030303"},
		"link":       {Light: "#040404", Dark: "#040404"},
		"bg-raised":  {Light: "#050505", Dark: "#050505"},
	}}
	th := New(file, false, false)
	for role, want := range map[Role]uint32{RoleLineNumber: 1, RoleSynString: 2, RoleSynNumber: 3, RoleSynType: 4, RoleDiffHunk: 5} {
		r, g, b, _ := th.Color(role).RGBA()
		assert.Equal(t, [3]uint32{want, want, want}, [3]uint32{r >> 8, g >> 8, b >> 8}, role)
	}
}

func TestSelectedIsStrongTextOnTheSelectionBackground(t *testing.T) {
	th := New(config.Theme{Tokens: map[string]config.ThemeColor{"bg-selected": {Light: "#010203", Dark: "#040506"}}}, true, false)
	assert.Equal(t, lipgloss.NewStyle().Foreground(th.Color(RoleTextStrong)).Background(lipgloss.Color("#040506")).Render("x"), th.Selected().Render("x"))
	assert.Equal(t, lipgloss.Color(builtin[RoleBgSelected].Dark), New(config.Theme{}, true, false).Color(RoleBgSelected), "the built-in is the fallback")
	assert.Equal(t, lipgloss.NewStyle().Reverse(true).Render("x"), New(config.Theme{}, true, true).Selected().Render("x"))
}

func TestPlainThemePaintsNothing(t *testing.T) {
	th := New(config.Theme{}, false, true)
	assert.True(t, th.Plain())
	assert.Equal(t, "x", th.Fg(RoleBrand).Render("x"))
	assert.Equal(t, "x", th.Filled(RoleBrand, RoleOnBrand).UnsetBold().Render("x"))
}

func TestColourThemePaints(t *testing.T) {
	th := New(config.Theme{Base: "dark"}, true, false)
	assert.True(t, th.Dark())
	assert.Contains(t, th.Fg(RoleBrand).Render("x"), "\x1b[")
}
