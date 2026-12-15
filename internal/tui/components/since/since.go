// Package since is the line under the page title that says what happened since the person was last here. On a
// narrow column it takes two lines.
package since

import (
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/eleonorayaya/utena/internal/tui/layout"
	"github.com/eleonorayaya/utena/internal/tui/theme"
)

// Model is the since line: send it the size, then ask for the View.
type Model struct{ width int }

// Update takes the width from a tea.WindowSizeMsg.
func (m Model) Update(msg tea.Msg) (Model, tea.Cmd) {
	if s, ok := msg.(tea.WindowSizeMsg); ok {
		m.width = s.Width
	}
	return m, nil
}

// View says when the person was last here and how many tasks were done and are blocked since.
func (m Model) View(t *theme.Theme, when string, done, blocked int) string {
	var parts []string
	if done > 0 {
		parts = append(parts, strconv.Itoa(done)+" done")
	}
	if blocked > 0 {
		parts = append(parts, strconv.Itoa(blocked)+" blocked")
	}
	head := t.Fg(theme.RoleTextMuted).Render("Since " + when)
	stats := t.Fg(theme.RoleTextMuted).Render("nothing new")
	if len(parts) > 0 {
		stats = t.Fg(theme.RoleText).Render(strings.Join(parts, " · "))
	}
	if layout.Narrow(m.width) {
		return head + "\n" + stats
	}
	return layout.Fit(head+"  "+stats, m.width)
}
