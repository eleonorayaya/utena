// Package keybar is the line of keys at the bottom: the short keys of the key maps it is given, each key in
// text, its label muted, three spaces between. Disabled bindings are left out; a bar that does not fit ends in an
// ellipsis. A status text, when there is one, sits at the right in the error colour.
package keybar

import (
	"github.com/charmbracelet/x/ansi"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/eleonorayaya/utena/internal/tui/keymap"
	"github.com/eleonorayaya/utena/internal/tui/layout"
	"github.com/eleonorayaya/utena/internal/tui/theme"
)

// Model is the key bar: send it the size, then ask for the View of the key maps.
type Model struct{ width int }

// Update takes the width from a tea.WindowSizeMsg.
func (m Model) Update(msg tea.Msg) (Model, tea.Cmd) {
	if s, ok := msg.(tea.WindowSizeMsg); ok {
		m.width = s.Width
	}
	return m, nil
}

// View draws the short keys of each key map in turn, at most as wide as the last size it was given.
func (m Model) View(t *theme.Theme, status string, maps ...keymap.KeyMap) string {
	var keys []key.Binding
	for _, km := range maps {
		keys = append(keys, km.ShortHelp()...)
	}
	h := help.New()
	h.Styles = help.Styles{
		ShortKey:       t.Fg(theme.RoleText),
		ShortDesc:      t.Fg(theme.RoleTextMuted),
		ShortSeparator: lipgloss.NewStyle(),
		Ellipsis:       t.Fg(theme.RoleTextMuted),
	}
	h.ShortSeparator = "   "
	right := ""
	if status != "" {
		right = t.Fg(theme.RoleError).Render(status)
	}
	w0 := m.width
	if right != "" {
		w0 -= ansi.StringWidth(right) + 1
	}
	h.SetWidth(max(w0, 0))
	return layout.Spread(h.ShortHelpView(keys), right, m.width)
}
