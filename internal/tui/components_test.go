package tui

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"charm.land/bubbles/v2/key"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/config"
	"github.com/eleonorayaya/utena/internal/tui/keymap"
	"github.com/eleonorayaya/utena/internal/tui/theme"
)

func plain() *theme.Theme { return theme.New(config.Theme{}, false, true) }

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
	a, b := keymap.Bind("n", "next", "n"), keymap.Bind("a", "approve", "a")
	b.SetEnabled(false)
	assert.Equal(t, "n next   ? more", KeyBar{Keys: []key.Binding{a, b, keymap.Bind("?", "more", "?")}}.View(plain(), 40))
}

func TestKeyBarEndsInAnEllipsisWhenItDoesNotFit(t *testing.T) {
	keys := []key.Binding{keymap.Bind("n", "next thing that needs you", "n"), keymap.Bind("enter", "open it", "enter")}
	got := KeyBar{Keys: keys}.View(plain(), 30)
	assert.LessOrEqual(t, ansi.StringWidth(got), 30)
	assert.Contains(t, got, "…")
}

func TestHelpOverlayListsSectionsInOrderAndSkipsEmptyOnes(t *testing.T) {
	a, b := keymap.Bind("n", "next", "n"), keymap.Bind("a", "approve", "a")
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
	long := keymap.Bind("n", "a description that is much longer than the column can hold at all", "n")
	got := HelpOverlay{Sections: []HelpSection{{Title: "Keys", Groups: [][]key.Binding{{long}}}}, Warning: "a very long warning about the theme file that goes on"}.View(plain(), 30)
	for _, l := range splitLines(ansi.Strip(got)) {
		assert.LessOrEqual(t, ansi.StringWidth(l), 30, l)
	}
}

func splitLines(s string) []string { return regexp.MustCompile("\n").Split(s, -1) }

func TestADisabledPageKeyLeavesTheBarAndTheOverlay(t *testing.T) {
	p := &testPage{}
	m := sized(New(Options{Root: p, NoColor: true}), 100, 24)
	assert.Contains(t, lines(m)[23], "n next")
	assert.Equal(t, "n next   enter open   ? more", trimLeft(lines(m)[23]))
}

func trimLeft(s string) string { return regexp.MustCompile("^ +").ReplaceAllString(s, "") }

var inlineKeyRE = regexp.MustCompile("(\\.String\\(\\)\\s*(==|!=))|(switch[^\\n]*\\.String\\(\\))|(case \"[^\"]*\"[^\\n]*:\\s*//\\s*key)")

func TestNoKeyStringIsComparedInline(t *testing.T) {
	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		src, err := os.ReadFile(path)
		require.NoError(t, err)
		assert.Empty(t, inlineKeyRE.FindAllString(string(src), -1), path)
		return nil
	})
	require.NoError(t, err)
}
