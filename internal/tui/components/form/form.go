// Package form is an inline form of one field: a title line, a one-line textinput or a multi-line textarea,
// and an error line when the value is refused. A page holds a *Model while the form is open, sends it every
// message and reads the result from the Submitted or Cancelled message that Update returns as a command.
package form

import (
	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textarea"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/eleonorayaya/utena/internal/tui/keymap"
	"github.com/eleonorayaya/utena/internal/tui/theme"
)

// Options says what the form asks for.
type Options struct {
	Tag       any                // comes back in Submitted and Cancelled, so a page can host several forms
	Title     string             // the line above the field
	Initial   string             // the text the field starts with
	Multiline bool               // a textarea, sent with ctrl+s; otherwise a textinput, sent with enter
	Validate  func(string) error // refuses a value: its error is shown and the form stays open; nil accepts all
}

// Submitted is the message of a form that was sent.
type Submitted struct {
	Tag   any
	Value string
}

// Cancelled is the message of a form that was closed with esc.
type Cancelled struct{ Tag any }

// Model is the form.
type Model struct {
	opts   Options
	t      *theme.Theme
	one    textinput.Model
	many   textarea.Model
	err    error
	submit key.Binding
	cancel key.Binding
}

// New is a form with its field focused.
func New(t *theme.Theme, o Options) *Model {
	m := &Model{opts: o, t: t, cancel: keymap.Bind("esc", "cancel", "esc")}
	text := t.Fg(theme.RoleText)
	prompt := t.Fg(theme.RoleBrand)
	hint := t.Fg(theme.RoleTextFaint)
	if o.Multiline {
		m.submit = keymap.Bind("ctrl+s", "send", "ctrl+s")
		m.many = textarea.New()
		m.many.ShowLineNumbers = false
		m.many.Prompt = "▌ "
		m.many.SetHeight(4)
		m.many.SetStyles(textarea.Styles{
			Focused: textarea.StyleState{Text: text, Prompt: prompt, Placeholder: hint},
			Cursor:  textarea.CursorStyle{Color: t.Color(theme.RoleCursor), Shape: tea.CursorBlock},
		})
		m.many.SetValue(o.Initial)
		m.many.Focus()
		return m
	}
	m.submit = keymap.Bind("enter", "send", "enter")
	m.one = textinput.New()
	m.one.Prompt = "▌ "
	m.one.SetStyles(textinput.Styles{
		Focused: textinput.StyleState{Text: text, Prompt: prompt, Placeholder: hint},
		Cursor:  textinput.CursorStyle{Color: t.Color(theme.RoleCursor), Shape: tea.CursorBlock},
	})
	m.one.SetValue(o.Initial)
	m.one.Focus()
	return m
}

// value is what the field holds.
func (m *Model) value() string {
	if m.opts.Multiline {
		return m.many.Value()
	}
	return m.one.Value()
}

// Update takes every message, not only keys, so a paste reaches the field. The submit key sends the value if
// Validate accepts it, esc cancels; the command it returns carries the result, or is what the field wants run.
func (m *Model) Update(msg tea.Msg) tea.Cmd {
	if k, ok := msg.(tea.KeyPressMsg); ok {
		switch {
		case key.Matches(k, m.cancel):
			return func() tea.Msg { return Cancelled{m.opts.Tag} }
		case key.Matches(k, m.submit):
			v := m.value()
			if m.opts.Validate != nil {
				if m.err = m.opts.Validate(v); m.err != nil {
					return nil
				}
			}
			return func() tea.Msg { return Submitted{m.opts.Tag, v} }
		}
	}
	var cmd tea.Cmd
	if m.opts.Multiline {
		m.many, cmd = m.many.Update(msg)
	} else {
		m.one, cmd = m.one.Update(msg)
	}
	return cmd
}

// View is the title, the field and, if the last send was refused, the reason.
func (m *Model) View() string {
	field := m.one.View()
	if m.opts.Multiline {
		field = m.many.View()
	}
	lines := []string{m.t.Fg(theme.RoleTextSecondary).Render(m.opts.Title), field}
	if m.err != nil {
		lines = append(lines, m.t.Fg(theme.RoleError).Render(m.err.Error()))
	}
	return lipgloss.JoinVertical(lipgloss.Left, lines...)
}

// Keys are the keys of the form, for the key bar.
func (m *Model) Keys() keymap.KeyMap {
	return keymap.PageKeys{Short: []key.Binding{m.submit, m.cancel}, Full: [][]key.Binding{{m.submit, m.cancel}}}
}
