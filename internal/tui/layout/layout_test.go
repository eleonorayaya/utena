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
