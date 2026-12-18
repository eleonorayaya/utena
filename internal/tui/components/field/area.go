package field

import (
	"charm.land/bubbles/v2/textarea"
	tea "charm.land/bubbletea/v2"

	"github.com/eleonorayaya/utena/internal/tui/theme"
)

// Area is a multi-line field over a textarea.
type Area struct {
	base
	in textarea.Model
}

// NewArea is an unfocused multi-line field.
func NewArea(t *theme.Theme, o Options) *Area {
	f := &Area{base: base{opts: o, t: t}, in: textarea.New()}
	f.in.ShowLineNumbers = false
	f.in.Prompt = prompt
	f.in.SetHeight(4)
	text := t.Fg(theme.RoleText)
	f.in.SetStyles(textarea.Styles{
		Focused: textarea.StyleState{Text: text, CursorLine: text, Prompt: t.Fg(theme.RoleBrand), Placeholder: t.Fg(theme.RoleTextFaint)},
		Blurred: textarea.StyleState{Text: text, Prompt: t.Fg(theme.RoleTextFaint), Placeholder: t.Fg(theme.RoleTextFaint)},
		Cursor:  textarea.CursorStyle{Color: t.Color(theme.RoleCursor), Shape: tea.CursorBlock},
	})
	f.in.SetValue(o.Initial)
	return f
}

func (f *Area) Value() string      { return f.in.Value() }
func (f *Area) Focus()             { f.in.Focus() }
func (f *Area) Blur()              { f.in.Blur() }
func (f *Area) EnterSends() bool   { return false }
func (f *Area) Check() bool        { return f.check(f.Value()) }
func (f *Area) View() string       { return f.view(f.in.View()) }
func (f *Area) SetWidth(width int) { f.in.SetWidth(width) }

func (f *Area) Update(msg tea.Msg) tea.Cmd {
	var cmd tea.Cmd
	f.in, cmd = f.in.Update(msg)
	return cmd
}
