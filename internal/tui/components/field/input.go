package field

import (
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"

	"github.com/eleonorayaya/utena/internal/tui/theme"
)

// Input is a one-line field over a textinput.
type Input struct {
	base
	in textinput.Model
}

// NewInput is an unfocused one-line field.
func NewInput(t *theme.Theme, o Options) *Input {
	f := &Input{base: base{opts: o, t: t}, in: textinput.New()}
	f.in.Prompt = ""
	f.in.SetStyles(textinput.Styles{
		Focused: textinput.StyleState{Text: f.raised(t.Fg(theme.RoleText)), Placeholder: f.raised(t.Fg(theme.RoleTextFaint))},
		Blurred: textinput.StyleState{Text: t.Fg(theme.RoleText), Placeholder: t.Fg(theme.RoleTextFaint)},
		Cursor:  textinput.CursorStyle{Color: t.Color(theme.RoleCursor), Shape: tea.CursorBlock},
	})
	f.in.SetValue(o.Initial)
	return f
}

func (f *Input) Value() string    { return f.in.Value() }
func (f *Input) Focus()           { f.focused = true; f.in.Focus() }
func (f *Input) Blur()            { f.focused = false; f.in.Blur() }
func (f *Input) EnterSends() bool { return true }
func (f *Input) Check() bool      { return f.check(f.Value()) }
func (f *Input) View() string     { return f.view(f.in.View()) }

func (f *Input) SetWidth(width int) {
	f.width = width
	f.in.SetWidth(max(width-len(indent)-1, 1))
}

func (f *Input) Update(msg tea.Msg) tea.Cmd {
	var cmd tea.Cmd
	f.in, cmd = f.in.Update(msg)
	return cmd
}
