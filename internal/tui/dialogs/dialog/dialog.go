// Package dialog is the overlay that hosts content under a title: for now a form. It closes when the form
// sends or is cancelled.
package dialog

import (
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/eleonorayaya/utena/internal/tui/common"
	"github.com/eleonorayaya/utena/internal/tui/components/form"
	"github.com/eleonorayaya/utena/internal/tui/keymap"
	"github.com/eleonorayaya/utena/internal/tui/theme"
)

// chrome is the lines of the dialog that are not the form: the title, the actions and the blank line round each.
const chrome = 4

// Model is a dialog holding a form. OnSubmit makes the message the frame is sent with the form's values.
type Model struct {
	Title    string
	width    int
	form     *form.Model
	onSubmit func(values map[string]string) tea.Msg
}

// New is a dialog of the title holding f.
func New(title string, f *form.Model, onSubmit func(values map[string]string) tea.Msg) Model {
	return Model{Title: title, form: f, onSubmit: onSubmit}
}

// Keys are the keys of the form.
func (m Model) Keys() keymap.KeyMap { return m.form.Keys() }

// Update gives every message to the form and reads where the form is afterwards. A form that was sent closes the
// dialog and its values go on as the message OnSubmit makes; one that was cancelled only closes it. The form's
// command is the runtime's to run, so while the form is being edited (a paste, a cursor blink) it is returned
// as it is; once the form is done its command only says what the state already does.
func (m Model) Update(msg tea.Msg) (common.Overlay, tea.Cmd) {
	if s, ok := msg.(tea.WindowSizeMsg); ok {
		m.width = s.Width
		s.Height = max(s.Height-chrome, 1)
		msg = s
	}
	cmd := m.form.Update(msg)
	switch m.form.State() {
	case form.Sent:
		values := m.form.Values()
		return m, tea.Batch(common.CloseOverlay, func() tea.Msg { return m.onSubmit(values) })
	case form.Closed:
		return m, common.CloseOverlay
	}
	return m, cmd
}

// View draws the title, the form and under it the dialog's actions: send as the filled primary action and
// cancel as the key in muted text and then the label, each with the wording the form was given. Moving
// between fields is not an action of the dialog, so it is left to the key bar.
func (m Model) View(t *theme.Theme) string {
	short := m.form.Keys().ShortHelp()
	var actions []string
	for i, b := range []key.Binding{short[0], short[len(short)-1]} {
		h := b.Help()
		if i == 0 {
			actions = append(actions, t.Filled(theme.RoleBrand, theme.RoleOnBrand).Render(" "+h.Key+"  "+h.Desc+" "))
			continue
		}
		actions = append(actions, t.Fg(theme.RoleTextMuted).Render(h.Key)+"  "+t.Fg(theme.RoleText).Render(h.Desc))
	}
	title := m.Title
	if m.width > 0 {
		title = ansi.Truncate(title, m.width, "…")
	}
	return t.Bold(theme.RoleTextStrong).Render(title) + "\n\n" + m.form.View() + "\n\n" + strings.Join(actions, "   ")
}
