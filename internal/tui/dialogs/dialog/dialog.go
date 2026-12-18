// Package dialog is the overlay that hosts content under a title: for now a form. It closes when the form
// sends or is cancelled.
package dialog

import (
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/eleonorayaya/utena/internal/tui/common"
	"github.com/eleonorayaya/utena/internal/tui/components/form"
	"github.com/eleonorayaya/utena/internal/tui/keymap"
	"github.com/eleonorayaya/utena/internal/tui/theme"
)

// Model is a dialog holding a form. OnSubmit makes the message the frame is sent with the form's values.
type Model struct {
	Title    string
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

// View draws the title, the form and under it the row of the form's keys: the first (send) as the filled
// primary action, the others as the key in muted text and then the label.
func (m Model) View(t *theme.Theme) string {
	var actions []string
	for i, b := range m.form.Keys().ShortHelp() {
		h := b.Help()
		if i == 0 {
			actions = append(actions, t.Filled(theme.RoleBrand, theme.RoleOnBrand).Render(" "+h.Key+"  "+h.Desc+" "))
			continue
		}
		actions = append(actions, t.Fg(theme.RoleTextMuted).Render(h.Key)+"  "+t.Fg(theme.RoleText).Render(h.Desc))
	}
	return t.Bold(theme.RoleTextStrong).Render(m.Title) + "\n\n" + m.form.View() + "\n\n" + strings.Join(actions, "   ")
}
