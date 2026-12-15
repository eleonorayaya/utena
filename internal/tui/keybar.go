package tui

import (
	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/key"
	"charm.land/lipgloss/v2"
	"github.com/eleonorayaya/utena/internal/tui/theme"
)

// KeyBar is the line of keys at the bottom: each key in text, its label muted, three spaces between. Disabled
// bindings are left out; a bar that does not fit ends in an ellipsis.
type KeyBar struct {
	Keys []key.Binding
}

// View draws the bar at most width cells wide.
func (k KeyBar) View(t *theme.Theme, width int) string {
	h := help.New()
	h.Styles = help.Styles{
		ShortKey:       t.Fg(theme.RoleText),
		ShortDesc:      t.Fg(theme.RoleTextMuted),
		ShortSeparator: lipgloss.NewStyle(),
		Ellipsis:       t.Fg(theme.RoleTextMuted),
	}
	h.ShortSeparator = "   "
	h.SetWidth(width)
	return h.ShortHelpView(k.Keys)
}
