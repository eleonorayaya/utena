// Package keybar is the line of keys at the bottom: each key in text, its label muted, three spaces between.
// Disabled bindings are left out; a bar that does not fit ends in an ellipsis.
package keybar

import (
	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/eleonorayaya/utena/internal/tui/theme"
)

// Model is the key bar: set Keys, send it the size, ask for the View.
type Model struct {
	Keys  []key.Binding
	width int
}

// New is a key bar for the keys.
func New(keys ...key.Binding) Model { return Model{Keys: keys} }

// Update takes the width from a tea.WindowSizeMsg.
func (m Model) Update(msg tea.Msg) (Model, tea.Cmd) {
	if s, ok := msg.(tea.WindowSizeMsg); ok {
		m.width = s.Width
	}
	return m, nil
}

// View draws the bar at most as wide as the last size it was given.
func (m Model) View(t *theme.Theme) string {
	h := help.New()
	h.Styles = help.Styles{
		ShortKey:       t.Fg(theme.RoleText),
		ShortDesc:      t.Fg(theme.RoleTextMuted),
		ShortSeparator: lipgloss.NewStyle(),
		Ellipsis:       t.Fg(theme.RoleTextMuted),
	}
	h.ShortSeparator = "   "
	h.SetWidth(m.width)
	return h.ShortHelpView(m.Keys)
}
