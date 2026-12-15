// Package header is the top line: where you are on the left and "◆ N need you" on the right, shown only when
// N is above 0. The location truncates first.
package header

import (
	"strconv"

	tea "charm.land/bubbletea/v2"

	"github.com/eleonorayaya/utena/internal/tui/layout"
	"github.com/eleonorayaya/utena/internal/tui/theme"
)

// Model is the header: set Title and Need, send it the size, ask for the View.
type Model struct {
	Title string
	Need  int
	width int
}

// New is a header for a location and a count.
func New(title string, need int) Model { return Model{Title: title, Need: need} }

// Update takes the width from a tea.WindowSizeMsg.
func (m Model) Update(msg tea.Msg) (Model, tea.Cmd) {
	if s, ok := msg.(tea.WindowSizeMsg); ok {
		m.width = s.Width
	}
	return m, nil
}

// View draws the header at most as wide as the last size it was given.
func (m Model) View(t *theme.Theme) string {
	left := t.Bold(theme.RoleTextStrong).Render(m.Title)
	right := ""
	if m.Need > 0 {
		right = t.Fg(theme.RoleNeeds).Render("◆") + t.Fg(theme.RoleTextSecondary).Render(" "+strconv.Itoa(m.Need)+" need you")
	}
	return layout.Spread(left, right, m.width)
}
