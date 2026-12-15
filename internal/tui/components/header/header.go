// Package header is the top line: where you are on the left; on the right "✦ what's new" while something is
// unread and "◆ N need you" when N is above 0. N is work.NeedYou of the work store it is given. The location
// truncates first.
package header

import (
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/eleonorayaya/utena/internal/tui/dialogs/news"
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

// View draws the location, the what's-new hint while newsSeen is not the ID of the current release, and the
// work store's need-you count, at most as wide as the last size it was given.
func (m Model) View(t *theme.Theme, title string, w work.Store, newsSeen string) string {
	left := t.Bold(theme.RoleTextStrong).Render(title)
	var right []string
	if newsSeen != news.Notes.ID {
		right = append(right, t.Fg(theme.RoleNew).Render("✦")+t.Fg(theme.RoleTextSecondary).Render(" what’s new"))
	}
	if n := work.NeedYou(w); n > 0 {
		right = append(right, t.Fg(theme.RoleNeeds).Render("◆")+t.Fg(theme.RoleTextSecondary).Render(" "+strconv.Itoa(n)+" need you"))
	}
	return layout.Spread(left, strings.Join(right, "  "), m.width)
}
