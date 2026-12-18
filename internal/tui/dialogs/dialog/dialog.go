// Package dialog is the overlay that hosts content under a title: for now a form. It closes when the form
// sends or is cancelled.
package dialog

import (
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

// Update gives every message to the form. When the form has sent or been cancelled the dialog closes, and a
// sent form's values go on as the message OnSubmit makes. Until then the form's own command (a paste, a cursor blink)
// is what the dialog asks the frame to run.
func (m Model) Update(msg tea.Msg) (common.Overlay, common.Action) {
	cmd := m.form.Update(msg)
	if m.form.Focused() {
		return m, common.Action{Cmd: cmd}
	}
	if s, ok := cmd().(form.Submitted); ok {
		return m, common.Action{Close: true, Msg: m.onSubmit(s.Values)}
	}
	return m, common.Action{Close: true}
}

// View draws the title and the form.
func (m Model) View(t *theme.Theme) string {
	return t.Bold(theme.RoleTextStrong).Render(m.Title) + "\n\n" + m.form.View()
}
