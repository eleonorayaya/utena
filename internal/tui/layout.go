package tui

import (
	"strings"

	"github.com/eleonorayaya/utena/internal/tui/components/pane"
	"github.com/eleonorayaya/utena/internal/tui/layout"
)

const (
	maxColumn = 100
	minColumn = 20
	// chromeLines are the header, the blank line under it, the toast line above the key bar (blank without a
	// toast) and the key bar.
	chromeLines = 4
)

// ColumnWidth is the width of the one reading column: min(100, width-layout.Gutter), never wider than the screen.
// On a phone (layout.Narrow) it is the width less 3: one blank cell on the left, two on the right.
func ColumnWidth(width int) int {
	if layout.Narrow(width) {
		return max(width-3, 0)
	}
	c := min(maxColumn, width-layout.Gutter)
	if c < minColumn {
		c = min(width, minColumn)
	}
	return max(c, 0)
}

// BodyHeight is the lines left for a page under the header and above the key bar.
func BodyHeight(height int) int { return max(height-chromeLines, 0) }

// center indents every line of block so a column of width col sits in the middle of width.
func center(block string, col, width int) string {
	pad := strings.Repeat(" ", max((width-col)/2, 0))
	lines := strings.Split(block, "\n")
	for i, l := range lines {
		if l != "" {
			lines[i] = pad + layout.Fit(l, col)
		}
	}
	return strings.Join(lines, "\n")
}

func beside(left, right string, top int) string {
	l, r := strings.Split(left, "\n"), strings.Split(right, "\n")
	for i := range r {
		if j := i - top; j >= 0 && j < len(l) {
			r[i] = l[j] + r[i]
		} else {
			r[i] = strings.Repeat(" ", pane.Width) + r[i]
		}
	}
	return strings.Join(r, "\n")
}

// fitHeight cuts or pads block to exactly h lines.
func fitHeight(block string, h int) string {
	lines := strings.Split(block, "\n")
	if len(lines) > h {
		lines = lines[:h]
	}
	for len(lines) < h {
		lines = append(lines, "")
	}
	return strings.Join(lines, "\n")
}
