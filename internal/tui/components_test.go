package tui

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/config"
)

func plain() *Theme { return NewTheme(config.Theme{}, false, true) }

func TestHeaderShowsTheLocationAndTheCountOnlyWhenAboveZero(t *testing.T) {
	th := plain()
	assert.Equal(t, "Today", ansi.Strip(Header{Title: "Today"}.View(th, 40)))
	assert.Equal(t, "Today                  ◆ 12 need you", ansi.Strip(Header{Title: "Today", Need: 12}.View(th, 36)))
}

func TestHeaderTruncatesTheLocationFirst(t *testing.T) {
	got := Header{Title: "A very long location indeed", Need: 3}.View(plain(), 24)
	assert.LessOrEqual(t, ansi.StringWidth(got), 24)
	assert.Contains(t, got, "◆ 3 need you")
	assert.Contains(t, got, "…")
}

func TestKeyBarListsKeysThenLabelsAndSkipsDisabledOnes(t *testing.T) {
	a, b := Bind("n", "next", "n"), Bind("a", "approve", "a")
	b.SetEnabled(false)
	assert.Equal(t, "n next   ? more", KeyBar{Keys: []key.Binding{a, b, Bind("?", "more", "?")}}.View(plain(), 40))
}

func TestKeyBarEndsInAnEllipsisWhenItDoesNotFit(t *testing.T) {
	keys := []key.Binding{Bind("n", "next thing that needs you", "n"), Bind("enter", "open it", "enter")}
	got := KeyBar{Keys: keys}.View(plain(), 30)
	assert.LessOrEqual(t, ansi.StringWidth(got), 30)
	assert.Contains(t, got, "…")
}

func TestHelpOverlayListsSectionsInOrderAndSkipsEmptyOnes(t *testing.T) {
	a, b := Bind("n", "next", "n"), Bind("a", "approve", "a")
	b.SetEnabled(false)
	got := ansi.Strip(HelpOverlay{
		Sections: []HelpSection{
			{Title: "Keys", Groups: [][]key.Binding{{a, b}}},
			{Title: "Nothing", Groups: nil},
			{Title: "Everywhere", Groups: DefaultGlobalKeys().FullHelp()},
		},
		Warning: "theme.json: 1 value ignored",
	}.View(plain(), 60))
	assert.Equal(t, "Keys\n\n  n       next\n\nEverywhere\n\n  ?       show or hide all keys\n  q       quit\n  ctrl+c  quit\n\n! theme.json: 1 value ignored", got)
}

func TestHelpOverlayFitsTheWidth(t *testing.T) {
	long := Bind("n", "a description that is much longer than the column can hold at all", "n")
	got := HelpOverlay{Sections: []HelpSection{{Title: "Keys", Groups: [][]key.Binding{{long}}}}, Warning: "a very long warning about the theme file that goes on"}.View(plain(), 30)
	for _, l := range splitLines(ansi.Strip(got)) {
		assert.LessOrEqual(t, ansi.StringWidth(l), 30, l)
	}
}

func splitLines(s string) []string { return regexp.MustCompile("\n").Split(s, -1) }

func TestGlobalKeysMatchTheirKeys(t *testing.T) {
	g := DefaultGlobalKeys()
	for msg, b := range map[tea.KeyPressMsg]key.Binding{
		{Code: '?', Text: "?"}:          g.Help,
		{Code: '?', Text: "?"} /*dup*/ : g.HelpClose,
		{Code: tea.KeyEscape}:           g.HelpClose,
		{Code: 'q', Text: "q"}:          g.Quit,
		{Code: 'c', Mod: tea.ModCtrl}:   g.ForceQuit,
	} {
		assert.True(t, key.Matches(msg, b), "%v", msg)
	}
	assert.False(t, key.Matches(tea.KeyPressMsg{Code: 'x', Text: "x"}, g.Help, g.HelpClose, g.Quit, g.ForceQuit))
}

func TestPageKeysAndNoKeys(t *testing.T) {
	a := Bind("n", "next", "n")
	k := PageKeys{Short: []key.Binding{a}, Full: [][]key.Binding{{a}}}
	assert.Len(t, k.ShortHelp(), 1)
	assert.Len(t, k.FullHelp(), 1)
	assert.Empty(t, NoKeys.ShortHelp())
	assert.Empty(t, NoKeys.FullHelp())
}

func TestADisabledPageKeyLeavesTheBarAndTheOverlay(t *testing.T) {
	p := &testPage{}
	m := sized(New(Options{Root: p, NoColor: true}), 100, 24)
	assert.Contains(t, lines(m)[23], "n next")
	assert.Equal(t, "n next   enter open   ? more", trimLeft(lines(m)[23]))
}

func trimLeft(s string) string { return regexp.MustCompile("^ +").ReplaceAllString(s, "") }

var inlineKeyRE = regexp.MustCompile("(\\.String\\(\\)\\s*(==|!=))|(switch[^\\n]*\\.String\\(\\))|(case \"[^\"]*\"[^\\n]*:\\s*//\\s*key)")

func TestNoKeyStringIsComparedInline(t *testing.T) {
	files, err := filepath.Glob("*.go")
	require.NoError(t, err)
	for _, f := range files {
		if len(f) > 8 && f[len(f)-8:] == "_test.go" {
			continue
		}
		src, err := os.ReadFile(f)
		require.NoError(t, err)
		assert.Empty(t, inlineKeyRE.FindAllString(string(src), -1), f)
	}
}
