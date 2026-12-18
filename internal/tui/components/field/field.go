// Package field is one input of a form: a label, a one-line textinput or a multi-line textarea, and the reason
// the last check refused its value. It draws with theme roles only.
package field

import (
	"charm.land/bubbles/v2/textarea"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/eleonorayaya/utena/internal/tui/theme"
)

// promptWidth is the width of the bar before the text.
const promptWidth = 2

const prompt = "▌ "

// Options says what the field asks for.
type Options struct {
	Name      string             // the key of its value in form.Submitted
	Label     string             // the line above the input
	Initial   string             // the text the input starts with
	Multiline bool               // a textarea; otherwise a textinput
	Validate  func(string) error // refuses a value; nil accepts all
}

// Model is the field.
type Model struct {
	opts Options
	t    *theme.Theme
	one  textinput.Model
	many textarea.Model
	err  error
}

// New is an unfocused field.
func New(t *theme.Theme, o Options) *Model {
	m := &Model{opts: o, t: t}
	text := t.Fg(theme.RoleText)
	bar := t.Fg(theme.RoleBrand)
	hint := t.Fg(theme.RoleTextFaint)
	color := t.Color(theme.RoleCursor)
	if o.Multiline {
		m.many = textarea.New()
		m.many.ShowLineNumbers = false
		m.many.Prompt = prompt
		m.many.SetHeight(4)
		m.many.SetStyles(textarea.Styles{
			Focused: textarea.StyleState{Text: text, CursorLine: text, Prompt: bar, Placeholder: hint},
			Blurred: textarea.StyleState{Text: text, Prompt: hint, Placeholder: hint},
			Cursor:  textarea.CursorStyle{Color: color, Shape: tea.CursorBlock},
		})
		m.many.SetValue(o.Initial)
		return m
	}
	m.one = textinput.New()
	m.one.Prompt = prompt
	m.one.SetStyles(textinput.Styles{
		Focused: textinput.StyleState{Text: text, Prompt: bar, Placeholder: hint},
		Blurred: textinput.StyleState{Text: text, Prompt: hint, Placeholder: hint},
		Cursor:  textinput.CursorStyle{Color: color, Shape: tea.CursorBlock},
	})
	m.one.SetValue(o.Initial)
	return m
}

// Name is the key of the field's value.
func (m *Model) Name() string { return m.opts.Name }

// Multiline is whether enter makes a new line in the field.
func (m *Model) Multiline() bool { return m.opts.Multiline }

// Value is what the input holds.
func (m *Model) Value() string {
	if m.opts.Multiline {
		return m.many.Value()
	}
	return m.one.Value()
}

// Focus gives the input the keys.
func (m *Model) Focus() {
	if m.opts.Multiline {
		m.many.Focus()
	} else {
		m.one.Focus()
	}
}

// Blur takes the keys away.
func (m *Model) Blur() {
	if m.opts.Multiline {
		m.many.Blur()
	} else {
		m.one.Blur()
	}
}

// SetWidth sizes the input to a line of width columns.
func (m *Model) SetWidth(width int) {
	if m.opts.Multiline {
		m.many.SetWidth(width)
	} else {
		m.one.SetWidth(max(width-promptWidth-1, 1))
	}
}

// Check runs Validate on the value, keeps its error for View, and says whether the value is accepted.
func (m *Model) Check() bool {
	m.err = nil
	if m.opts.Validate != nil {
		m.err = m.opts.Validate(m.Value())
	}
	return m.err == nil
}

// Update gives the message to the input and returns the command it asks for.
func (m *Model) Update(msg tea.Msg) tea.Cmd {
	var cmd tea.Cmd
	if m.opts.Multiline {
		m.many, cmd = m.many.Update(msg)
	} else {
		m.one, cmd = m.one.Update(msg)
	}
	return cmd
}

// View is the label, the input and, if the last check refused the value, the reason.
func (m *Model) View() string {
	in := m.one.View()
	if m.opts.Multiline {
		in = m.many.View()
	}
	lines := []string{m.t.Fg(theme.RoleTextSecondary).Render(m.opts.Label), in}
	if m.err != nil {
		lines = append(lines, m.t.Fg(theme.RoleError).Render(m.err.Error()))
	}
	return lipgloss.JoinVertical(lipgloss.Left, lines...)
}
