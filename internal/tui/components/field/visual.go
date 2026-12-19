package field

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/eleonorayaya/utena/internal/tui/theme"
)

// selected is view, the editor's drawing of the text, with the open visual selection drawn highlighted. The theme
// has no selection role, so it is the brand colours, or reversed in a plain theme.
func (b *base) selected(view string, v *vim, cur *tea.Cursor) string {
	if v.visual == 0 || cur == nil {
		return view
	}
	r, pos := v.load()
	lo, hi := v.span(r, pos)
	style := lipgloss.NewStyle().Reverse(true)
	if !b.t.Plain() {
		style = b.t.Fg(theme.RoleOnBrand).Background(b.t.Color(theme.RoleBrand))
	}
	return highlight(view, r, lo, hi, pos, cur, style)
}

// highlight draws the text r[lo:hi] in style inside view, which is the editor's drawing of part of r with the
// cursor cur on r[pos]. From the cursor it finds each character of r in the rows of view, forward and back,
// skipping the spaces a wrap leaves, so it follows the editor's own wrapping and scrolling. It draws the part
// of the selection that the view shows, and stops at the first character it cannot find.
func highlight(view string, r []rune, lo, hi, pos int, cur *tea.Cursor, style lipgloss.Style) string {
	rows := strings.Split(view, "\n")
	plain := make([][]rune, len(rows))
	for y, l := range rows {
		plain[y] = []rune(ansi.Strip(l))
	}
	if cur.Y < 0 || cur.Y >= len(rows) {
		return view
	}
	x := 0
	for x < len(plain[cur.Y]) && ansi.StringWidth(string(plain[cur.Y][:x])) < cur.X {
		x++
	}
	if pos < len(r) && r[pos] != '\n' && x < len(plain[cur.Y]) && plain[cur.Y][x] != r[pos] && plain[cur.Y][x] != ' ' {
		return view // the cursor is not on its character (an input draws it as a blank when it has scrolled past the window): the view is not in step with the text
	}
	spans := make([][2]int, len(rows)) // per row the runes [a, b) that are selected; b == 0 when none
	mark := func(p, y, x int) {
		if p < lo || p >= hi {
			return
		}
		if spans[y][1] == 0 {
			spans[y] = [2]int{x, x + 1}
		}
		spans[y] = [2]int{min(spans[y][0], x), max(spans[y][1], x+1)}
	}
	walk(plain, r, pos, 1, cur.Y, x, mark)
	walk(plain, r, pos-1, -1, cur.Y, x, mark)
	for y, sp := range spans {
		if sp[1] == 0 {
			continue
		}
		a, z := ansi.StringWidth(string(plain[y][:sp[0]])), ansi.StringWidth(string(plain[y][:sp[1]]))
		rows[y] = ansi.Cut(rows[y], 0, a) + style.Render(string(plain[y][sp[0]:sp[1]])) + ansi.Cut(rows[y], z, ansi.StringWidth(rows[y]))
	}
	return strings.Join(rows, "\n")
}

// walk finds r[p], r[p+d], ... (d is 1 or -1) in the rows of plain, starting between the runes of row y at x, and
// calls at with the row and rune index of each it finds. A character is found after skipping spaces, which are
// padding or what a wrap left; a space is found only right where it should be. It stops at a character it
// cannot find, or at the end of the view.
func walk(plain [][]rune, r []rune, p, d, y, x int, at func(p, y, x int)) {
	for ; p >= 0 && p < len(r); p += d {
		c := r[p]
		if c == '\n' {
			if y += d; y < 0 || y >= len(plain) {
				return
			}
			x = 0
			if d < 0 {
				x = len(plain[y])
			}
			continue
		}
		for {
			i := x // the rune this character would be
			if d < 0 {
				i = x - 1
			}
			for c != ' ' && i >= 0 && i < len(plain[y]) && plain[y][i] == ' ' {
				i, x = i+d, x+d
			}
			if i >= 0 && i < len(plain[y]) && plain[y][i] == c {
				at(p, y, i)
				x += d
				break
			}
			if c == ' ' {
				break // a wrap dropped it
			}
			if y+d < 0 || y+d >= len(plain) || (d > 0 && i < len(plain[y])) || (d < 0 && i >= 0) {
				return
			}
			y += d
			x = 0
			if d < 0 {
				x = len(plain[y])
			}
		}
	}
}
