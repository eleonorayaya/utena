package tui

import (
	"strings"

	"github.com/charmbracelet/x/ansi"
)

const (
	maxColumn = 100
	minColumn = 20
	// chromeLines are the header, the blank line under it, the blank line above the key bar and the key bar.
	chromeLines = 4
)

// ColumnWidth is the width of the one reading column: min(100, width-8), never wider than the screen.
func ColumnWidth(width int) int {
	c := min(maxColumn, width-8)
	if c < minColumn {
		c = min(width, minColumn)
	}
	return max(c, 0)
}

// BodyHeight is the lines left for a page under the header and above the key bar.
func BodyHeight(height int) int { return max(height-chromeLines, 0) }

func fit(s string, w int) string {
	if ansi.StringWidth(s) <= w {
		return s
	}
	return ansi.Truncate(s, w, "…")
}

// spread puts left and right at the two ends of a line w wide; the left truncates first.
func spread(left, right string, w int) string {
	if right == "" {
		return fit(left, w)
	}
	rw := ansi.StringWidth(right)
	if rw >= w {
		return fit(right, w)
	}
	left = fit(left, w-rw-1)
	gap := w - ansi.StringWidth(left) - rw
	return left + strings.Repeat(" ", max(gap, 0)) + right
}

// center indents every line of block so a column of width col sits in the middle of width.
func center(block string, col, width int) string {
	pad := strings.Repeat(" ", max((width-col)/2, 0))
	lines := strings.Split(block, "\n")
	for i, l := range lines {
		if l != "" {
			lines[i] = pad + fit(l, col)
		}
	}
	return strings.Join(lines, "\n")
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
