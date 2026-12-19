package field

import (
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/eleonorayaya/utena/internal/tui/theme"
)

// selected is view, the editor's drawing of the text, with the open visual selection drawn highlighted. The theme
// has no selection role, so it is the brand colours, or reversed in a plain theme.
func (b *base) selected(view string, v *vim) string {
	if v.visual == 0 {
		return view
	}
	r, pos := v.load()
	lo, hi := v.span(r, pos)
	style := lipgloss.NewStyle().Reverse(true)
	if !b.t.Plain() {
		style = b.t.Fg(theme.RoleOnBrand).Background(b.t.Color(theme.RoleBrand))
	}
	return highlight(view, r, lo, hi, style)
}

// highlight draws the text r[lo:hi] in style inside view, which is the editor's drawing of r from its start. It
// finds each character of r in the rows of view in order, skipping the spaces a wrap leaves, so it follows the
// editor's own wrapping. It draws nothing when r does not match view: a view scrolled away from the start of r,
// say.
func highlight(view string, r []rune, lo, hi int, style lipgloss.Style) string {
	rows := strings.Split(view, "\n")
	plain := make([][]rune, len(rows))
	for y, l := range rows {
		plain[y] = []rune(ansi.Strip(l))
	}
	spans := make([][2]int, len(rows)) // per row the runes [a, b) that are selected; b == 0 when none
	y, x := 0, 0
	for p := 0; p < hi; p++ {
		c := r[p]
		if c == '\n' {
			y, x = y+1, 0
			continue
		}
		for y < len(rows) && c != ' ' && strings.TrimLeft(string(plain[y][min(x, len(plain[y])):]), " ") == "" && y+1 < len(rows) {
			y, x = y+1, 0 // the rest of the row is spaces: the character is on the next row
		}
		if y >= len(rows) {
			return view
		}
		for c != ' ' && x < len(plain[y]) && plain[y][x] == ' ' {
			x++
		}
		if x >= len(plain[y]) || plain[y][x] != c {
			if c == ' ' {
				continue // a wrap dropped it
			}
			return view
		}
		if p >= lo {
			if spans[y][1] == 0 {
				spans[y][0] = x
			}
			spans[y][1] = x + 1
		}
		x++
	}
	for y, sp := range spans {
		if sp[1] == 0 {
			continue
		}
		a, z := ansi.StringWidth(string(plain[y][:sp[0]])), ansi.StringWidth(string(plain[y][:sp[1]]))
		rows[y] = ansi.Cut(rows[y], 0, a) + style.Render(string(plain[y][sp[0]:sp[1]])) + ansi.Cut(rows[y], z, ansi.StringWidth(rows[y]))
	}
	return strings.Join(rows, "\n")
}
