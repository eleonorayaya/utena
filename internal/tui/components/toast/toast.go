// Package toast is the line above the key bar: the toast of the toasts store, its error after it in the
// error colour. It is empty when there is no toast.
package toast

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/eleonorayaya/utena/internal/tui/layout"
	"github.com/eleonorayaya/utena/internal/tui/store/toasts"
	"github.com/eleonorayaya/utena/internal/tui/theme"
)

// Model is the toast line: send it the size, then ask for the View of the toasts store.
type Model struct{ width int }

// Update takes the width from a tea.WindowSizeMsg.
func (m Model) Update(msg tea.Msg) (Model, tea.Cmd) {
	if s, ok := msg.(tea.WindowSizeMsg); ok {
		m.width = s.Width
	}
	return m, nil
}

// View draws the toast, at most as wide as the last size it was given.
func (m Model) View(t *theme.Theme, s toasts.Store) string {
	var lines []string
	for _, n := range s.All() {
		line := t.Fg(theme.RoleText).Render(n.Text)
		if n.Err != nil {
			line += t.Fg(theme.RoleError).Render(": " + n.Err.Error())
		}
		lines = append(lines, line)
	}
	line := strings.Join(lines, "  ")
	if len(lines) > 1 && ansi.StringWidth(line) > m.width {
		line = fmt.Sprintf("%d failed: %s", len(lines), lines[0])
	}
	return layout.Fit(line, m.width)
}
