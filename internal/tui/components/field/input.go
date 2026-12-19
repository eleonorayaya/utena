package field

import (
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"

	"github.com/eleonorayaya/utena/internal/tui/theme"
)

// Input is a one-line field over a textinput.
type Input struct {
	base
	in  textinput.Model
	vim *vim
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
	f.in.SetVirtualCursor(false)
	f.in.SetValue(o.Initial)
	f.vim = newVim(f, false)
	return f
}

func (f *Input) Value() string    { return f.in.Value() }
func (f *Input) Focus()           { f.focused = true; f.in.Focus() }
func (f *Input) Blur()            { f.focused = false; f.in.Blur(); f.vim.leaveVisual() }
func (f *Input) Multiline() bool  { return false }
func (f *Input) AtEdge(bool) bool { return true }
func (f *Input) Check() bool      { return f.check(f.Value()) }
func (f *Input) View() string {
	return f.view(f.selected(f.in.View(), f.vim, f.Cursor()), f.vim.label(), f.Cursor())
}
func (f *Input) Normal() bool      { return f.vim.idle() }
func (f *Input) SetNormal(on bool) { f.vim.setNormal(on) }
func (f *Input) Share(r *Register) { f.vim.reg = r }

// Cursor is the terminal cursor: a bar in insert mode, a block in normal mode; nil while unfocused.
func (f *Input) Cursor() *tea.Cursor { return shaped(f.in.Cursor(), f.vim.normal) }

func (f *Input) text() string       { return f.in.Value() }
func (f *Input) cursor() (int, int) { return 0, f.in.Position() }
func (f *Input) put(text string, _, col int) {
	f.in.SetValue(text)
	f.in.SetCursor(col)
}

func (f *Input) moveRow(bool) {}

func (f *Input) SetWidth(width int) {
	f.width = width
	f.in.SetWidth(max(width-len(indent)-1, 1))
}

func (f *Input) Update(msg tea.Msg) tea.Cmd {
	if f.focused && f.vim.update(msg) {
		return nil
	}
	var cmd tea.Cmd
	f.in, cmd = f.in.Update(msg)
	if f.vim.normal {
		f.vim.clamp()
	}
	return cmd
}
