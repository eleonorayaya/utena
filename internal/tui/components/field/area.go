package field

import (
	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textarea"
	tea "charm.land/bubbletea/v2"

	"github.com/eleonorayaya/utena/internal/tui/theme"
)

// areaFloor is the fewest lines an Area shows, and areaMost the most it takes in.
const (
	areaFloor = 3
	areaMost  = 1000
)

// Area is a multi-line field over a textarea. It is as tall as its wrapped text, as the form lets it.
type Area struct {
	base
	in   textarea.Model
	vim  *vim
	want int // the lines the whole text takes when wrapped, at least areaFloor
}

// NewArea is an unfocused multi-line field.
func NewArea(t *theme.Theme, o Options) *Area {
	f := &Area{base: base{opts: o, t: t}, in: textarea.New()}
	f.in.ShowLineNumbers = false
	f.in.Prompt = ""
	f.in.DynamicHeight, f.in.MinHeight, f.in.MaxHeight = true, areaFloor, areaMost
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
	f.in.SetVirtualCursor(false)
	f.in.SetValue(o.Initial)
	f.vim = newVim(f, true)
	f.want = f.in.Height()
	return f
}

// Rows is the lines the text takes and the fewest it may be shown in.
func (f *Area) Rows() (want, floor int) { return f.want, areaFloor }

// SetRows shows n lines of the text and scrolls inside them when it is longer.
func (f *Area) SetRows(n int) { f.in.SetHeight(n) }

func (f *Area) Value() string   { return f.in.Value() }
func (f *Area) Focus()          { f.focused = true; f.in.Focus() }
func (f *Area) Blur()           { f.focused = false; f.in.Blur(); f.vim.leaveVisual() }
func (f *Area) Multiline() bool { return true }
func (f *Area) Check() bool     { return f.check(f.Value()) }
func (f *Area) View() string {
	return f.view(f.selected(f.in.View(), f.vim, f.Cursor()), f.vim.label(), f.Cursor())
}

// AtEdge is whether the cursor is on the first (k) or last (j) displayed row of the text.
func (f *Area) AtEdge(down bool) bool {
	li := f.in.LineInfo()
	if down {
		return f.in.Line() == f.in.LineCount()-1 && li.RowOffset+1 >= li.Height
	}
	return f.in.Line() == 0 && li.RowOffset == 0
}
func (f *Area) Normal() bool      { return f.vim.idle() }
func (f *Area) SetNormal(on bool) { f.vim.setNormal(on) }
func (f *Area) Share(r *Register) { f.vim.reg = r }

// Cursor is the terminal cursor: a bar in insert mode, a block in normal mode; nil while unfocused.
func (f *Area) Cursor() *tea.Cursor { return shaped(f.in.Cursor(), f.vim.normal) }

func (f *Area) text() string       { return f.in.Value() }
func (f *Area) cursor() (int, int) { return f.in.Line(), f.in.Column() }

// moveRow moves by a displayed row, as the textarea does, not by a logical line.
func (f *Area) moveRow(down bool) {
	if down {
		f.in.CursorDown()
	} else {
		f.in.CursorUp()
	}
}

// put sets the text and walks the cursor down to its row, which the textarea has no call for.
func (f *Area) put(text string, row, col int) {
	f.in.SetValue(text)
	f.in.MoveToBegin()
	for i := 0; f.in.Line() < row && i < len(text)+row; i++ {
		f.in.CursorDown()
	}
	f.in.SetCursorColumn(col)
}

func (f *Area) SetWidth(width int) {
	f.width = width
	f.in.SetWidth(max(width-len(indent), 1))
	f.want = f.in.Height()
}

func (f *Area) Update(msg tea.Msg) tea.Cmd {
	if f.focused && f.vim.update(msg) {
		return nil
	}
	var cmd tea.Cmd
	f.in, cmd = f.in.Update(msg)
	f.want = f.in.Height()
	if f.vim.normal {
		f.vim.clamp()
	}
	return cmd
}
