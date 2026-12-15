// Package itemrow is one item of a list in two lines: a state glyph, the title and a meta text at the right, then
// the line that matters under the title. The selected row has a bar at its left and a bold title.
package itemrow

import (
	tea "charm.land/bubbletea/v2"

	"github.com/eleonorayaya/utena/internal/tui/components/status"
	"github.com/eleonorayaya/utena/internal/tui/layout"
	"github.com/eleonorayaya/utena/internal/tui/theme"
)

// Row is what a row shows.
type Row struct {
	Lead     status.Kind
	Title    string
	Meta     string
	Sub      status.Kind
	Line     string
	Selected bool
}

// Model is the row component: send it the size, then ask for the View of a row.
type Model struct{ width int }

// Update takes the width from a tea.WindowSizeMsg.
func (m Model) Update(msg tea.Msg) (Model, tea.Cmd) {
	if s, ok := msg.(tea.WindowSizeMsg); ok {
		m.width = s.Width
	}
	return m, nil
}

// View draws the two lines of r, none wider than the last size it was given.
func (m Model) View(t *theme.Theme, r Row) string {
	bar, title := " ", t.Fg(theme.RoleText)
	if r.Selected {
		bar, title = t.Fg(theme.RoleBrand).Render("▍"), t.Bold(theme.RoleTextStrong)
	}
	first := layout.Spread(status.View(t, r.Lead)+" "+title.Render(r.Title), t.Fg(theme.RoleTextMuted).Render(r.Meta), m.width-2)
	second := layout.Fit("  "+status.View(t, r.Sub)+" "+t.Fg(theme.RoleTextMuted).Render(r.Line), m.width-2)
	return bar + " " + first + "\n  " + second
}
