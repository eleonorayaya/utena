// Package errline is the line under the header: an error text and the key that retries. It is empty when it is
// given no text.
package errline

import (
	tea "charm.land/bubbletea/v2"

	"github.com/eleonorayaya/utena/internal/tui/layout"
	"github.com/eleonorayaya/utena/internal/tui/theme"
)

// Model is the error line: send it the size, then ask for the View of a text.
type Model struct{ width int }

// Update takes the width from a tea.WindowSizeMsg.
func (m Model) Update(msg tea.Msg) (Model, tea.Cmd) {
	if s, ok := msg.(tea.WindowSizeMsg); ok {
		m.width = s.Width
	}
	return m, nil
}

// View draws the text and "r retry", at most as wide as the last size it was given.
func (m Model) View(t *theme.Theme, text string) string {
	if text == "" {
		return ""
	}
	line := t.Fg(theme.RoleError).Render(text) + t.Fg(theme.RoleTextMuted).Render("   r retry")
	return layout.Fit(line, m.width)
}
