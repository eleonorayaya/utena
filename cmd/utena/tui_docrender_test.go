package main

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/config"
)

const tuiDocSample = "# Login discovery plan\n\nThe client finds the login server from the server address, so a user types\none value instead of two.\n\n## Rules\n\n- The server address is the only required setting.\n- A path in the address is kept; the login server is looked up from its host.\n- The stricter of the two bypass lists wins.\n\n## Settings\n\n| Name | Meaning | Default | Notes |\n|---|---|---|---|\n| server | the address a user types | required | a host, or a host and a path, long enough to run past an 80-column screen |\n| bypass | hosts that skip the lookup | none | the stricter list wins |\n\n## Lookup\n\n    host := hostOf(address)\n\nSee [the notes](https://example.invalid/notes).\n"

func TestDocRender_ATabIsExpandedToFourColumnStops(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "a   b", cleanDoc([]byte("a\tb")))
	assert.Equal(t, "ab  c", cleanDoc([]byte("ab\tc")))
	assert.Equal(t, "abcd    e", cleanDoc([]byte("abcd\te")))
	assert.Equal(t, "    x\n  y", cleanDoc([]byte("\tx\n  y")))
	assert.Equal(t, "w\xc3\xafde    x", cleanDoc([]byte("w\xc3\xafde\tx")))
	assert.Equal(t, "a\nb", cleanDoc([]byte("a\r\nb")))
}

func TestDocRender_CleanRenderedKeepsOnlyTextAndSGR(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "a link b", cleanRendered("a \x1b]8;id=1;https://x.invalid\alink\x1b]8;;\a b"))
	assert.Equal(t, "a link b", cleanRendered("a \x1b]8;;https://x.invalid\x1b\\link\x1b]8;;\x1b\\ b"))
	assert.Equal(t, "\x1b[1mbold\x1b[m\x1b[38;2;1;2;3mx\x1b[m", cleanRendered("\x1b[1mbold\x1b[m\x1b[38;2;1;2;3mx\x1b[m"))
	assert.Equal(t, "a[2J b", cleanRendered("a\x1b[2J b"))
	assert.Equal(t, "a  c", cleanRendered("a \x1b]0;title\a c"))
	assert.Equal(t, "ab\tc\nd", cleanRendered("a\x07b\tc\x7f\nd\xc2\x9b"))
	assert.Equal(t, "a", cleanRendered("a\x1b]8;;unterminated"))
	assert.Equal(t, "a\nafter", cleanRendered("a\x1b]0;unterminated\nafter"))
	assert.Equal(t, "abcde", cleanRendered("a\xe2\x80\xaeb\xe2\x81\xa6c\xe2\x80\x8ed\xd8\x9ce"))
}

func TestDocRender_ATrimmedLineKeepsItsStyleClosed(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "word\x1b[m", trimTail("word\x1b[31m   \x1b[m"))
	assert.Equal(t, "word", trimTail("word   "))
	assert.Equal(t, "\x1b[1mword\x1b[m", trimTail("\x1b[1mword\x1b[m \x1b[m"))
	assert.Equal(t, "", trimTail("  "))
}

func TestDocRender_UsesThePaletteColoursAndNoBackground(t *testing.T) {
	t.Parallel()

	lines, err := renderDoc(tuiDocSample, 100, newPalette(config.Theme{Tokens: map[string]config.ThemeColor{"text": {Dark: "#c0caf5", Light: "#222222"}}}, true, false))
	require.NoError(t, err)
	joined := strings.Join(lines, "\n")
	assert.Contains(t, joined, "38;2;")
	assert.NotContains(t, joined, "48;")
	assert.NotContains(t, joined, "\x1b]8")
	for _, l := range lines {
		assert.Equal(t, l, trimTail(l))
		assert.LessOrEqual(t, ansi.StringWidth(l), 100)
	}
}

func TestDocRender_TableCellsAreNotDrawnInTheFaintColour(t *testing.T) {
	t.Parallel()

	theme := config.Theme{Tokens: map[string]config.ThemeColor{"faint": {Dark: "#010203", Light: "#010203"}}}
	lines, err := renderDoc(tuiDocSample, 100, newPalette(theme, true, false))
	require.NoError(t, err)
	assert.NotContains(t, strings.Join(lines, "\n"), "38;2;1;2;3")
}

func TestDocRender_NoColorUsesTheNoTTYStyleWithNoEscapeCodes(t *testing.T) {
	t.Parallel()

	lines, err := renderDoc(tuiDocSample, 100, newPalette(config.Theme{Tokens: map[string]config.ThemeColor{"text": {Dark: "#c0caf5", Light: "#222222"}}}, true, true))
	require.NoError(t, err)
	joined := strings.Join(lines, "\n")
	assert.NotContains(t, joined, "\x1b")
	assert.Contains(t, joined, "# Login discovery plan")
	assert.Contains(t, joined, "• The server address")
}

func TestDocRender_WrapsTheTextToTheWidth(t *testing.T) {
	t.Parallel()

	for _, w := range []int{40, 60, 80} {
		lines, err := renderDoc(tuiDocSample, w, newPalette(config.Theme{Tokens: map[string]config.ThemeColor{"text": {Dark: "#c0caf5", Light: "#222222"}}}, true, true))
		require.NoError(t, err)
		for _, l := range lines {
			assert.LessOrEqual(t, ansi.StringWidth(l), w, "width %d: %q", w, l)
		}
	}
}
