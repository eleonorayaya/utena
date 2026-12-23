package layout

import (
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
)

func TestFitCutsWithAnEllipsisAndLeavesShortTextAlone(t *testing.T) {
	assert.Equal(t, "short", Fit("short", 10))
	assert.Equal(t, "exact", Fit("exact", 5))
	assert.Equal(t, "abcd…", Fit("abcdefgh", 5))
	assert.Equal(t, 5, ansi.StringWidth(Fit("日本語日本語", 5)))
}

func TestClampKeepsTheFirstLinesAndMarksTheCut(t *testing.T) {
	for _, tc := range []struct {
		name string
		s    string
		n    int
		want []string
		cut  bool
	}{
		{"as many lines as fit", "one two three", 3, []string{"one", "two", "three"}, false},
		{"more lines than fit", "one two three", 2, []string{"one", "two…"}, true},
		{"a full last line gives a cell to the ellipsis", "one three four", 2, []string{"one", "thre…"}, true},
		{"no limit", "one two three", 0, []string{"one", "two", "three"}, false},
	} {
		lines, cut := Clamp(tc.s, 5, tc.n)
		assert.Equal(t, tc.want, lines, tc.name)
		assert.Equal(t, tc.cut, cut, tc.name)
	}
}

func TestSpreadPutsTheTwoPiecesAtTheEnds(t *testing.T) {
	assert.Equal(t, "left      right", Spread("left", "right", 15))
	assert.Equal(t, "left", Spread("left", "", 15))
}

func TestSpreadTruncatesTheLeftFirst(t *testing.T) {
	got := Spread("a very long left side", "right", 15)
	assert.Equal(t, 15, ansi.StringWidth(got))
	assert.Contains(t, got, "…")
	assert.Equal(t, "right", got[len(got)-5:])
}

func TestSpreadKeepsOnlyTheRightWhenItFillsTheLine(t *testing.T) {
	assert.Equal(t, "a long right piece", Spread("left", "a long right piece", 18))
	assert.Equal(t, "a long right…", Spread("left", "a long right piece", 13))
}

func TestPanelWideFrom140(t *testing.T) {
	assert.False(t, PanelWide(139))
	assert.True(t, PanelWide(140))
}

func TestSplitGivesTheLeftSideMoreAndKeepsTheGap(t *testing.T) {
	l, r := Split(132)
	assert.Equal(t, 132-PanelGap, l+r)
	assert.Greater(t, l, r)
}

func TestSideBySideFitsEachSideAndPadsTheLeft(t *testing.T) {
	got := SideBySide("ab\ncd", "xyz", 4, 2, "|")
	assert.Equal(t, "ab  |x…\ncd  |", got)
}

func TestPadRight(t *testing.T) {
	assert.Equal(t, "ab    ", PadRight("ab", 6))
	assert.Equal(t, "abcdef ", PadRight("abcdef", 6))
}

func TestNarrowIsTheOneBreakpoint(t *testing.T) {
	assert.True(t, Narrow(38))
	assert.True(t, Narrow(NarrowWidth-1))
	assert.False(t, Narrow(NarrowWidth))
	assert.False(t, Narrow(100))
}
