package tui

import "strconv"

// Header is the top line: where you are on the left and "◆ N need you" on the right, shown only when N is
// above 0. The location truncates first.
type Header struct {
	Title string
	Need  int
}

// View draws the header at most width cells wide.
func (h Header) View(t *Theme, width int) string {
	left := t.Bold(RoleTextStrong).Render(h.Title)
	right := ""
	if h.Need > 0 {
		right = t.Fg(RoleNeeds).Render("◆") + t.Fg(RoleTextSecondary).Render(" "+strconv.Itoa(h.Need)+" need you")
	}
	return spread(left, right, width)
}
