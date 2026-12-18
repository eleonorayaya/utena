package field

import (
	"charm.land/bubbles/v2/key"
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
	f.in.Prompt = ""
	f.in.SetHeight(4)
	text := t.Fg(theme.RoleText)
	raised := f.raised(text)
	f.in.SetStyles(textarea.Styles{
		Focused: textarea.StyleState{Base: raised, Text: raised, CursorLine: raised, EndOfBuffer: raised, Placeholder: f.raised(t.Fg(theme.RoleTextFaint))},
		Blurred: textarea.StyleState{Text: text, Placeholder: t.Fg(theme.RoleTextFaint)},
		Cursor:  textarea.CursorStyle{Color: t.Color(theme.RoleCursor), Shape: tea.CursorBlock},
	})
	// Enter belongs to the form, which sends on it. Shift+enter is what a terminal with the enhanced keyboard
	// protocol reports; alt+enter is the fallback for one that cannot tell it from enter.
	f.in.KeyMap.InsertNewline = key.NewBinding(key.WithKeys("shift+enter", "alt+enter"), key.WithHelp("shift+enter", "newline"))
	f.in.SetValue(o.Initial)
	return f
}

func (f *Area) Value() string   { return f.in.Value() }
func (f *Area) Focus()          { f.focused = true; f.in.Focus() }
func (f *Area) Blur()           { f.focused = false; f.in.Blur() }
func (f *Area) Multiline() bool { return true }
func (f *Area) Check() bool     { return f.check(f.Value()) }
func (f *Area) View() string    { return f.view(f.in.View()) }
func (f *Area) SetWidth(width int) {
	f.width = width
	f.in.SetWidth(max(width-len(indent), 1))
}

func (f *Area) Update(msg tea.Msg) tea.Cmd {
	var cmd tea.Cmd
	f.in, cmd = f.in.Update(msg)
	return cmd
}
