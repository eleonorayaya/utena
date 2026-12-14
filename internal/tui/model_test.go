package tui

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/config"
)

type testPage struct{ got []string }

func (p *testPage) Title() string { return "Today" }
func (p *testPage) Keys() KeyMap {
	next, open, approve := Bind("n", "next", "n"), Bind("enter", "open", "enter"), Bind("a", "approve", "a")
	return PageKeys{Short: []key.Binding{next, open}, Full: [][]key.Binding{{next, open, approve}}}
}

func (p *testPage) View(c Context) string {
	return c.Theme.Fg(RoleText).Render(strings.Repeat("word ", 60))
}

func (p *testPage) Update(msg tea.Msg) (Page, tea.Cmd) {
	if k, ok := msg.(tea.KeyPressMsg); ok {
		p.got = append(p.got, k.String())
	}
	return p, nil
}

func sized(m *Model, w, h int) *Model {
	_, _ = m.Update(tea.WindowSizeMsg{Width: w, Height: h})
	return m
}

func press(m *Model, s string) tea.Cmd {
	var k tea.KeyPressMsg
	switch s {
	case "esc":
		k = tea.KeyPressMsg{Code: tea.KeyEscape}
	case "ctrl+c":
		k = tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}
	default:
		k = tea.KeyPressMsg{Code: rune(s[0]), Text: s}
	}
	_, cmd := m.Update(k)
	return cmd
}

func lines(m *Model) []string { return strings.Split(ansi.Strip(m.render()), "\n") }

func TestColumnWidth(t *testing.T) {
	assert.Equal(t, 100, ColumnWidth(210))
	assert.Equal(t, 100, ColumnWidth(108))
	assert.Equal(t, 92, ColumnWidth(100))
	assert.Equal(t, 38, ColumnWidth(46))
	assert.Equal(t, 20, ColumnWidth(24))
	assert.Equal(t, 10, ColumnWidth(10))
}

func TestFrameNeverOverflowsFrom46To210(t *testing.T) {
	for w := 46; w <= 210; w++ {
		for _, overlay := range []bool{false, true} {
			m := sized(New(Options{Root: &testPage{}}), w, 30)
			_, _ = m.Update(NeedMsg{N: 5})
			m.overlay = overlay
			ls := lines(m)
			require.Len(t, ls, 30, "w=%d", w)
			for _, l := range ls {
				require.LessOrEqual(t, ansi.StringWidth(l), w, "w=%d line %q", w, l)
			}
		}
	}
}

func TestColumnIsCentred(t *testing.T) {
	m := sized(New(Options{Root: &testPage{}}), 210, 20)
	_, _ = m.Update(NeedMsg{N: 5})
	first := lines(m)[0]
	assert.Equal(t, 55, len(first)-len(strings.TrimLeft(first, " ")))
	assert.Contains(t, first, "◆ 5 need you")
}

func TestHeaderShowsLocationAndCountOnlyWhenSomethingNeedsYou(t *testing.T) {
	m := sized(New(Options{Root: &testPage{}}), 100, 20)
	assert.Contains(t, lines(m)[0], "Today")
	assert.NotContains(t, lines(m)[0], "need you")
	_, _ = m.Update(NeedMsg{N: 3})
	assert.Contains(t, lines(m)[0], "◆ 3 need you")
}

func TestKeyBarShowsPageKeysAndMore(t *testing.T) {
	m := sized(New(Options{Root: &testPage{}}), 100, 20)
	ls := lines(m)
	bar := ls[len(ls)-1]
	assert.Contains(t, bar, "n next")
	assert.Contains(t, bar, "enter open")
	assert.Contains(t, bar, "? more")
	assert.NotContains(t, bar, "approve")
}

func TestQuestionMarkOpensAndClosesTheOverlay(t *testing.T) {
	p := &testPage{}
	m := sized(New(Options{Root: p, Warning: "theme.json: 2 values ignored"}), 100, 24)
	press(m, "?")
	body := strings.Join(lines(m), "\n")
	assert.Contains(t, body, "approve")
	assert.Contains(t, body, "quit")
	assert.Contains(t, body, "theme.json: 2 values ignored")
	press(m, "n")
	assert.Empty(t, p.got, "keys do not reach the page under the overlay")
	press(m, "esc")
	assert.False(t, m.overlay)
	press(m, "n")
	assert.Equal(t, []string{"n"}, p.got)
	press(m, "?")
	press(m, "?")
	assert.False(t, m.overlay)
}

func TestQuitKeys(t *testing.T) {
	m := sized(New(Options{}), 80, 20)
	for _, k := range []string{"q", "ctrl+c"} {
		cmd := press(m, k)
		require.NotNil(t, cmd, k)
		_, isQuit := cmd().(tea.QuitMsg)
		assert.True(t, isQuit, k)
	}
	press(m, "?")
	cmd := press(m, "q")
	require.NotNil(t, cmd)
}

type typing struct{ testPage }

func (typing) Capturing() bool { return true }
func (p *typing) Update(msg tea.Msg) (Page, tea.Cmd) {
	_, cmd := p.testPage.Update(msg)
	return p, cmd
}

func TestACapturingPageGetsQAndQuestionMark(t *testing.T) {
	p := &typing{}
	m := sized(New(Options{Root: p}), 80, 20)
	assert.Nil(t, press(m, "q"))
	press(m, "?")
	assert.False(t, m.overlay)
	assert.Equal(t, []string{"q", "?"}, p.got)
	cmd := press(m, "ctrl+c")
	require.NotNil(t, cmd)
}

func TestPushAndPop(t *testing.T) {
	m := sized(New(Options{}), 80, 20)
	_, _ = m.Update(PushMsg{Page: &testPage{}})
	assert.Contains(t, lines(m)[0], "Today")
	_, _ = m.Update(PopMsg{})
	assert.Contains(t, lines(m)[0], "utena")
	_, _ = m.Update(PopMsg{})
	assert.Len(t, m.pages, 1)
}

func TestTinyScreensDoNotPanic(t *testing.T) {
	for _, s := range [][2]int{{0, 0}, {1, 1}, {10, 3}, {20, 4}, {46, 5}} {
		m := sized(New(Options{Root: &testPage{}}), s[0], s[1])
		_ = m.render()
	}
}

var hexRE = regexp.MustCompile("#[0-9a-fA-F]{6}")

func TestNoColourLiteralOutsideTheDefaultTable(t *testing.T) {
	files, err := filepath.Glob("*.go")
	require.NoError(t, err)
	for _, f := range files {
		if f == "theme.go" || strings.HasSuffix(f, "_test.go") {
			continue
		}
		src, err := os.ReadFile(f)
		require.NoError(t, err)
		assert.Empty(t, hexRE.FindAllString(string(src), -1), f)
		assert.NotContains(t, string(src), "lipgloss.Color(", f)
	}
}

var sgrColourRE = regexp.MustCompile("\x1b\\[[0-9;]*[34]8;2;(\\d+);(\\d+);(\\d+)[;m]")

func TestEveryColourDrawnIsAThemeToken(t *testing.T) {
	file := config.Theme{Tokens: map[string]config.ThemeColor{"brand": {Light: "#010203", Dark: "#040506"}}}
	for _, dark := range []bool{false, true} {
		m := New(Options{Root: &testPage{}, Theme: file})
		m.termDark = dark
		m.retheme()
		sized(m, 100, 20)
		_, _ = m.Update(NeedMsg{N: 2})
		allowed := map[string]bool{}
		for _, r := range Roles {
			rr, g, b, _ := m.theme.Color(r).RGBA()
			allowed[strconv.Itoa(int(rr>>8))+","+strconv.Itoa(int(g>>8))+","+strconv.Itoa(int(b>>8))] = true
		}
		found := sgrColourRE.FindAllStringSubmatch(m.render(), -1)
		require.NotEmpty(t, found)
		for _, f := range found {
			assert.True(t, allowed[f[1]+","+f[2]+","+f[3]], "dark=%v colour %v", dark, f[1:])
		}
	}
}

func TestThemeFileOverridesAndMissingRolesFallBack(t *testing.T) {
	file := config.Theme{Tokens: map[string]config.ThemeColor{
		"brand": {Light: "#010203", Dark: "#040506"},
		"text":  {Light: "#111111", Dark: "#222222"},
	}}
	light := NewTheme(file, false, false)
	r, g, b, _ := light.Color(RoleBrand).RGBA()
	assert.Equal(t, [3]uint32{1, 2, 3}, [3]uint32{r >> 8, g >> 8, b >> 8})
	// needs and new follow brand when the file does not name them
	r, g, b, _ = light.Color(RoleNeeds).RGBA()
	assert.Equal(t, [3]uint32{1, 2, 3}, [3]uint32{r >> 8, g >> 8, b >> 8})
	dark := NewTheme(file, true, false)
	r, g, b, _ = dark.Color(RoleBrand).RGBA()
	assert.Equal(t, [3]uint32{4, 5, 6}, [3]uint32{r >> 8, g >> 8, b >> 8})
	// a role with no file value and no borrowed one gets the built-in default
	assert.NotNil(t, light.Color(RoleAdded))
	for _, role := range Roles {
		assert.NotNil(t, NewTheme(config.Theme{}, true, false).Color(role), role)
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

// TestADesignThemeFileResolvesEveryRoleFromTheFile loads a theme.json written with the design's role names
// (as the dotfiles template renders it) and checks no role falls back to a built-in colour.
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
		th := NewTheme(file, dark, false)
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
	}, got)
}

func TestNoColorPaintsNothing(t *testing.T) {
	m := sized(New(Options{Root: &testPage{}, NoColor: true}), 100, 20)
	_, _ = m.Update(NeedMsg{N: 2})
	out := m.render()
	assert.NotRegexp(t, "[34]8;[25];", out)
	assert.Contains(t, ansi.Strip(out), "◆ 2 need you")
}
