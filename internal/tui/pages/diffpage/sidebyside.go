package diffpage

import (
	"strings"

	"github.com/eleonorayaya/utena/internal/tui/store/diff"
)

// numWidth is the cells of a line number on a side; the number, a space and the sign come before the code.
const numWidth = 4

// Cell is one side of a side-by-side row: a line of the old file on the left, or of the new file on the right.
// A cell with no Text is blank: the other side has a line and this one has none.
type Cell struct {
	Kind diff.Kind
	Num  int      // the line number in this side's file
	At   int      // the line in the diff text, which a comment anchors to
	Text []string // the line, tabs expanded and cut into rows of at most the code width; the rest of a line is its "↪" rows
}

// Blank reports whether the cell has no line.
func (c Cell) Blank() bool { return c.Text == nil }

// SideRow is one row of the side-by-side view: a hunk header across both sides, or a line on each side. It is as
// tall as the taller side.
type SideRow struct {
	Header      string // the hunk header's rows, joined, when the row is a hunk header; then Left and Right are blank
	Left, Right Cell
	Height      int // the screen rows the row takes, at least 1
}

// SideBySide lays the hunks out as side-by-side rows for a view width cells wide: a hunk header row, then its
// lines. A context line is on both sides; a run of removed lines is paired, row by row, with the run of added
// lines after it, and the side with fewer lines is blank for the rest. The two sides and the 1-cell gap between
// them share the width, and each side wraps its code on its own, so nothing is lost off the edge.
func SideBySide(hunks []diff.Hunk, width int) []SideRow {
	w := max((width-1)/2-numWidth-2, 1) // a side: number, space, sign, code
	cell := func(l diff.Line, n int) Cell {
		return Cell{Kind: l.Kind, Num: n, At: l.At, Text: wrap(strings.ReplaceAll(l.Text, "\t", "    "), w)}
	}
	var out []SideRow
	for _, h := range hunks {
		out = append(out, SideRow{Header: h.Header, Height: len(wrap(h.Header, width))})
		var del, add []diff.Line
		flush := func() {
			for i := range max(len(del), len(add)) {
				var r SideRow
				if i < len(del) {
					r.Left = cell(del[i], del[i].Old)
				}
				if i < len(add) {
					r.Right = cell(add[i], add[i].New)
				}
				r.Height = max(len(r.Left.Text), len(r.Right.Text), 1)
				out = append(out, r)
			}
			del, add = del[:0], add[:0]
		}
		for _, l := range h.Lines {
			switch l.Kind {
			case diff.Del:
				if len(add) > 0 { // a removed line after added ones starts a new run
					flush()
				}
				del = append(del, l)
			case diff.Add:
				add = append(add, l)
			default:
				flush()
				l, r := cell(l, l.Old), cell(l, l.New)
				out = append(out, SideRow{Left: l, Right: r, Height: max(len(l.Text), len(r.Text))})
			}
		}
		flush()
	}
	return out
}
