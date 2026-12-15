// Package header is the top line: where you are on the left and "◆ N need you" on the right, shown only when
// N is above 0. N is work.NeedYou of the work store it is given. The location truncates first.
package header

import (
	"strconv"

	tea "charm.land/bubbletea/v2"

	"github.com/eleonorayaya/utena/internal/tui/layout"
	"github.com/eleonorayaya/utena/internal/tui/store/work"
	"github.com/eleonorayaya/utena/internal/tui/theme"
)

// Model is the header: send it the size, then ask for the View of a location and the work store.
type Model struct{ width int }

// Update takes the width from a tea.WindowSizeMsg.
func (m Model) Update(msg tea.Msg) (Model, tea.Cmd) {
	if s, ok := msg.(tea.WindowSizeMsg); ok {
		m.width = s.Width
	}
	return m, nil
}

// View draws the location and the work store's need-you count, at most as wide as the last size it was given.
func (m Model) View(t *theme.Theme, title string, w work.Store) string {
	left := t.Bold(theme.RoleTextStrong).Render(title)
	right := ""
	if n := work.NeedYou(w); n > 0 {
		right = t.Fg(theme.RoleNeeds).Render("◆") + t.Fg(theme.RoleTextSecondary).Render(" "+strconv.Itoa(n)+" need you")
	}
	return layout.Spread(left, right, m.width)
}
