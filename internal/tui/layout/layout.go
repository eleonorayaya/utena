// Package layout is the width arithmetic of the TUI: fitting text to a width, spreading two pieces to the ends
// of a line, padding, and the one breakpoint where a page stacks what sits side by side. Pure functions; it
// imports nothing from internal/tui.
package layout

import (
	"strings"

	"github.com/charmbracelet/x/ansi"
)

// NarrowWidth is the column width under which a page stacks what sits side by side (the phone layout).
const NarrowWidth = 52

// Narrow reports whether a column of this width is the narrow (phone) layout.
func Narrow(width int) bool { return width < NarrowWidth }

const (
	Gutter        = 8
	PanelMinWidth = 140
	PanelGap      = 3
)

func PanelWide(width int) bool { return width >= PanelMinWidth }

func Split(total int) (left, right int) {
	usable := max(total-PanelGap, 0)
	left = usable * 55 / 100
	return left, usable - left
}

func SideBySide(left, right string, leftWidth, rightWidth int, divider string) string {
	l, r := strings.Split(left, "\n"), strings.Split(right, "\n")
	n := max(len(l), len(r))
	out := make([]string, n)
	for i := range out {
		var a, b string
		if i < len(l) {
			a = l[i]
		}
		if i < len(r) {
			b = r[i]
		}
		a = Fit(a, leftWidth)
		out[i] = a + strings.Repeat(" ", max(leftWidth-ansi.StringWidth(a), 0)) + divider + Fit(b, rightWidth)
	}
	return strings.Join(out, "\n")
}

// Fit cuts s to at most w cells, ending in an ellipsis when it had to cut.
func Fit(s string, w int) string {
	if ansi.StringWidth(s) <= w {
		return s
	}
	return ansi.Truncate(s, w, "…")
}

// Clamp is s wrapped to w cells and cut to its first n lines, the last ending in an ellipsis when more follow; cut
// reports whether more follow. With n of 0 every line stays.
func Clamp(s string, w, n int) (lines []string, cut bool) {
	lines = strings.Split(ansi.Wrap(s, w, ""), "\n")
	if n <= 0 || len(lines) <= n {
		return lines, false
	}
	lines = lines[:n]
	lines[n-1] = Fit(strings.TrimRight(lines[n-1], " ")+"…", w)
	return lines, true
}

// Spread puts left and right at the two ends of a line w wide; the left truncates first.
func Spread(left, right string, w int) string {
	if right == "" {
		return Fit(left, w)
	}
	rw := ansi.StringWidth(right)
	if rw >= w {
		return Fit(right, w)
	}
	left = Fit(left, w-rw-1)
	gap := w - ansi.StringWidth(left) - rw
	return left + strings.Repeat(" ", max(gap, 0)) + right
}

// PadRight pads s with spaces to w cells; a string already w wide or more gets one space after it.
func PadRight(s string, w int) string {
	if n := w - ansi.StringWidth(s); n > 0 {
		return s + strings.Repeat(" ", n)
	}
	return s + " "
}
