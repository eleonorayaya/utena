package errline

import (
	tea "charm.land/bubbletea/v2"

	"github.com/eleonorayaya/utena/internal/tui/layout"
	"github.com/eleonorayaya/utena/internal/tui/theme"
)

type Model struct{ width int }

func (m Model) Update(msg tea.Msg) (Model, tea.Cmd) {
	if s, ok := msg.(tea.WindowSizeMsg); ok {
		m.width = s.Width
	}
	return m, nil
}

func (m Model) View(t *theme.Theme, text string) string {
	if text == "" {
		return ""
	}
	line := t.Fg(theme.RoleError).Render(text) + t.Fg(theme.RoleTextMuted).Render("   r retry")
	return layout.Fit(line, m.width)
}
