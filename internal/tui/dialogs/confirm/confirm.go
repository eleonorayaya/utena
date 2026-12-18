// Package confirm is the overlay that asks yes or no before an action, and shows the command that does the same.
package confirm

import (
	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/eleonorayaya/utena/internal/tui/common"
	"github.com/eleonorayaya/utena/internal/tui/keymap"
	"github.com/eleonorayaya/utena/internal/tui/theme"
)

var (
	yes = keymap.Bind("y", "yes", "y", "enter")
	no  = keymap.Bind("n", "no", "n", "esc")
)

// Model asks Question and shows Command. Yes closes it and sends the message it was made with; no and esc close
// it and send nothing.
type Model struct {
	Question string
	Command  string
	OnYes    tea.Msg
	width    int
}

// New is the confirm of the question and its command; yes sends onYes.
func New(question, command string, onYes tea.Msg) Model {
	return Model{Question: question, Command: command, OnYes: onYes}
}

// Keys are the keys of the key bar while the overlay is open.
func (m Model) Keys() keymap.KeyMap { return keymap.PageKeys{Short: []key.Binding{yes, no}} }

// Update takes the width from a tea.WindowSizeMsg and answers the keys; every other key is swallowed.
func (m Model) Update(msg tea.Msg) (common.Overlay, common.Action) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
	case tea.KeyPressMsg:
		switch {
		case key.Matches(msg, yes):
			return m, common.Action{Close: true, Msg: m.OnYes}
		case key.Matches(msg, no):
			return m, common.Action{Close: true}
		}
	}
	return m, common.Action{}
}

// View draws the question and the command, wrapped to the width.
func (m Model) View(t *theme.Theme) string {
	w := max(m.width-2, 1)
	return t.Bold(theme.RoleTextStrong).Render(ansi.Wrap(m.Question, m.width, "")) + "\n\n" +
		t.Fg(theme.RoleTextSecondary).Render("Same as:") + "\n" +
		t.Fg(theme.RoleCode).Render(ansi.Wrap("  "+m.Command, w+2, ""))
}
