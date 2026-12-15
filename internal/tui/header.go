package tui

import (
	"strconv"

	"github.com/eleonorayaya/utena/internal/tui/layout"
	"github.com/eleonorayaya/utena/internal/tui/theme"
)

// Header is the top line: where you are on the left and "◆ N need you" on the right, shown only when N is
// above 0. The location truncates first.
type Header struct {
	Title string
	Need  int
}

// View draws the header at most width cells wide.
func (h Header) View(t *theme.Theme, width int) string {
	left := t.Bold(theme.RoleTextStrong).Render(h.Title)
	right := ""
	if h.Need > 0 {
		right = t.Fg(theme.RoleNeeds).Render("◆") + t.Fg(theme.RoleTextSecondary).Render(" "+strconv.Itoa(h.Need)+" need you")
	}
	return layout.Spread(left, right, width)
}
