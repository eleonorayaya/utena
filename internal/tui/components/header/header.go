// Package header is the top line: "utena" in the brand colour, then where you are (a page's title, a breadcrumb
// of titles joined by " › "), and "◆ N need you" on the right (just "◆ N" on a phone, layout.Narrow), shown only when N is above 0. N is work.NeedYou of
// the work store it is given. The left side truncates first.
package header

import (
	"strconv"

	tea "charm.land/bubbletea/v2"

	"github.com/eleonorayaya/utena/internal/tui/components/needsyou"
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

// View draws the brand, the location and the work store's need-you count, at most as wide as the last size it was given.
func (m Model) View(t *theme.Theme, title string, w work.Store) string {
	left := t.Bold(theme.RoleBrand).Render("utena")
	if title != "" {
		left += "  " + t.Bold(theme.RoleTextStrong).Render(title)
	}
	right := ""
	if n := work.NeedYou(w); n > 0 {
		right = needsyou.Count(t, n)
		if layout.Narrow(m.width) {
			right = needsyou.Mark(t) + " " + t.Fg(theme.RoleTextStrong).Render(strconv.Itoa(n))
		}
	}
	return layout.Spread(left, right, m.width)
}
