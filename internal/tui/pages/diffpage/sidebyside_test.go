package diffpage_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/tui/pages/diffpage"
	"github.com/eleonorayaya/utena/internal/tui/store/diff"
)

func hunk(lines ...diff.Line) []diff.Hunk { return []diff.Hunk{{Header: "@@ -1 +1 @@", Lines: lines}} }

func TestSideBySide_PairsRemovedAndAdded(t *testing.T) {
	rows := diffpage.SideBySide(hunk(
		diff.Line{Kind: diff.Context, Old: 1, New: 1, At: 2, Text: "keep"},
		diff.Line{Kind: diff.Del, Old: 2, At: 3, Text: "a"},
		diff.Line{Kind: diff.Del, Old: 3, At: 4, Text: "b"},
		diff.Line{Kind: diff.Add, New: 2, At: 5, Text: "c"},
		diff.Line{Kind: diff.Context, Old: 4, New: 3, At: 6, Text: "end"},
	), 80)
	require.Len(t, rows, 5) // header, context, two pairs, context
	require.Equal(t, "@@ -1 +1 @@", rows[0].Header)
	require.Equal(t, 1, rows[0].Height)

	require.Equal(t, []string{"keep"}, rows[1].Left.Text)
	require.Equal(t, []string{"keep"}, rows[1].Right.Text)
	require.Equal(t, 1, rows[1].Left.Num)
	require.Equal(t, 1, rows[1].Right.Num)

	require.Equal(t, diff.Del, rows[2].Left.Kind)
	require.Equal(t, 2, rows[2].Left.Num)
	require.Equal(t, 3, rows[2].Left.At)
	require.Equal(t, diff.Add, rows[2].Right.Kind)
	require.Equal(t, 2, rows[2].Right.Num)
	require.Equal(t, 5, rows[2].Right.At)

	require.Equal(t, []string{"b"}, rows[3].Left.Text)
	require.True(t, rows[3].Right.Blank(), "the unpaired side is blank")
	require.Equal(t, 4, rows[4].Left.Num)
	require.Equal(t, 3, rows[4].Right.Num)
}

func TestSideBySide_UnpairedRuns(t *testing.T) {
	rows := diffpage.SideBySide(hunk(
		diff.Line{Kind: diff.Add, New: 1, Text: "x"},
		diff.Line{Kind: diff.Add, New: 2, Text: "y"},
		diff.Line{Kind: diff.Del, Old: 1, Text: "z"},
	), 80)
	// added then removed are two runs: the adds have a blank left, then the removal has a blank right
	require.Len(t, rows, 4)
	require.True(t, rows[1].Left.Blank())
	require.Equal(t, 1, rows[1].Right.Num)
	require.True(t, rows[2].Left.Blank())
	require.Equal(t, 1, rows[3].Left.Num)
	require.True(t, rows[3].Right.Blank())
}

func TestSideBySide_WrapsEachSideAndReportsHeight(t *testing.T) {
	long := strings.Repeat("x", 100)
	rows := diffpage.SideBySide(hunk(
		diff.Line{Kind: diff.Del, Old: 1, Text: long},
		diff.Line{Kind: diff.Add, New: 1, Text: "short"},
	), 41) // a side is 20 cells: 4 number, space, sign, 14 of code
	r := rows[1]
	require.Len(t, r.Left.Text, 8) // 100 cells in rows of 14
	require.Equal(t, []string{"short"}, r.Right.Text)
	require.Equal(t, 8, r.Height, "as tall as the taller side")
	for _, s := range r.Left.Text {
		require.LessOrEqual(t, len(s), 14)
	}
}

func TestSideBySide_ExpandsTabsAndHeaderWraps(t *testing.T) {
	h := []diff.Hunk{{Header: strings.Repeat("h", 25), Lines: []diff.Line{{Kind: diff.Context, Old: 1, New: 1, Text: "\tx"}}}}
	rows := diffpage.SideBySide(h, 20)
	require.Equal(t, 2, rows[0].Height)
	require.Equal(t, "    x", diffpage.SideBySide(h, 41)[1].Left.Text[0])
}

func TestSideBySide_NoHunks(t *testing.T) {
	require.Empty(t, diffpage.SideBySide(nil, 80))
}
