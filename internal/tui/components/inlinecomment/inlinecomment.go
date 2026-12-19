// Package inlinecomment is the editor of a comment drawn in the document itself: a bordered text area of a given
// width, to put under the lines the comment is on. Enter saves, shift+enter (alt+enter on a terminal that cannot tell
// it from enter) starts a new line and esc cancels. It knows nothing of what it comments on.
package inlinecomment

import (
	"strings"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textarea"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/eleonorayaya/utena/internal/tui/components/field"
	"github.com/eleonorayaya/utena/internal/tui/keymap"
	"github.com/eleonorayaya/utena/internal/tui/theme"
)

// State is where the editor is.
type State int

// The states of an editor: it takes keys until it is saved or cancelled.
const (
	Editing State = iota
	Saved
	Cancelled
)

const (
	minHeight = 3
	maxHeight = 8
	emptyText = "the comment is empty"
)

// Model is one editor.
type Model struct {
	t      *theme.Theme
	in     textarea.Model
	width  int
	state  State
	refuse string
	save   key.Binding
	cancel key.Binding
	line   key.Binding
	phone  bool // no esc: enter or b on an empty comment cancels
	back   key.Binding
	label  string
}

// New is an editor holding initial, drawn with t, in a box of width columns.
func New(t *theme.Theme, width int, initial string) *Model {
	m := &Model{
		t:      t,
		in:     textarea.New(),
		save:   keymap.Bind("enter", "save", "enter"),
		cancel: keymap.Bind("esc", "cancel", "esc"),
		line:   keymap.Bind("shift+enter", "newline", "shift+enter", "alt+enter"),
		back:   keymap.Bind("b", "cancel when empty", "b"),
	}
	m.in.ShowLineNumbers = false
	m.in.Prompt = ""
	text := t.Fg(theme.RoleText)
	m.in.SetStyles(textarea.Styles{
		Focused: textarea.StyleState{Text: text, CursorLine: text, Placeholder: t.Fg(theme.RoleTextFaint)},
		Blurred: textarea.StyleState{Text: text, Placeholder: t.Fg(theme.RoleTextFaint)},
		Cursor:  textarea.CursorStyle{Color: t.Color(theme.RoleCursor), Shape: tea.CursorBlock},
	})
	m.in.KeyMap.InsertNewline = key.NewBinding(key.WithKeys(m.line.Keys()...))
	m.in.SetVirtualCursor(false)
	m.in.SetValue(initial)
	m.in.Focus()
	m.SetWidth(width)
	return m
}

// SetPhone makes the editor one for a phone, which has no esc: enter on an empty comment cancels it instead of
// refusing, and so does b, which types a letter once there is text.
func (m *Model) SetPhone(on bool) { m.phone = on }

// SetLabel names what the comment is on, for the caption under the box ("lines 8-9"); the caption always ends
// with the keys that save and cancel.
func (m *Model) SetLabel(label string) { m.label = label }

// SetWidth sizes the box, borders included, to width columns.
func (m *Model) SetWidth(width int) {
	m.width = max(width, 4)
	m.in.SetWidth(m.width - 2)
	m.grow()
}

func (m *Model) grow() { m.in.SetHeight(min(max(m.in.LineCount(), minHeight), maxHeight)) }

// State is Editing until enter saved a comment that is not empty, and Saved or Cancelled after.
func (m *Model) State() State { return m.state }

// Body is the text of the comment, without the space around it.
func (m *Model) Body() string { return strings.TrimSpace(m.in.Value()) }

// Keys are the keys of the editor, for a key bar.
func (m *Model) Keys() []key.Binding {
	if m.phone {
		return []key.Binding{m.save, m.back}
	}
	return []key.Binding{m.save, m.line, m.cancel}
}

// Update gives a message to the editor. Enter saves, unless the comment is empty, which it refuses with a line
// under the box; esc cancels; everything else goes to the text area.
func (m *Model) Update(msg tea.Msg) tea.Cmd {
	if m.state != Editing {
		return nil
	}
	if k, ok := msg.(tea.KeyPressMsg); ok {
		switch {
		case key.Matches(k, m.save):
			if m.Body() == "" && m.phone {
				m.state = Cancelled
				return nil
			}
			if m.Body() == "" {
				m.refuse = emptyText
				return nil
			}
			m.state = Saved
			return nil
		case key.Matches(k, m.cancel), m.phone && m.Body() == "" && key.Matches(k, m.back):
			m.state = Cancelled
			return nil
		}
	}
	m.refuse = ""
	var cmd tea.Cmd
	m.in, cmd = m.in.Update(msg)
	m.grow()
	return cmd
}

// caption is the label, when there is one, then what enter and esc do; on a phone, which has no esc, b cancels while
// the comment is empty, so that is what it names then.
func (m *Model) caption() string {
	cancel := m.cancel.Help().Key + " cancel"
	if m.phone {
		cancel = m.back.Help().Key + " cancel"
	}
	parts := []string{m.save.Help().Key + " comment"}
	if !m.phone || m.Body() == "" {
		parts = append(parts, cancel)
	}
	if m.label != "" {
		parts = append([]string{m.label}, parts...)
	}
	return strings.Join(parts, " · ")
}

// Lines are the rows of the box, each exactly as wide as the box, under it the caption, and under that the reason
// of a refusal. Like a form field's, the cursor is marked in the row with field.Mark, for the root model to turn into
// the terminal's own cursor; it is always a bar, as the box has no normal mode (esc cancels).
func (m *Model) Lines() []string {
	edge := m.t.Fg(theme.RoleBrand)
	inner := m.width - 2
	out := []string{edge.Render("╭" + strings.Repeat("─", inner) + "╮")}
	cur := m.in.Cursor() // nil unless focused
	if cur != nil {
		cur.Shape, cur.Blink = tea.CursorBar, true
	}
	for y, l := range strings.Split(m.in.View(), "\n") {
		l = ansi.Truncate(l, inner, "")
		if cur != nil && cur.Y == y {
			l = ansi.Cut(l, 0, cur.X) + field.Mark(cur) + ansi.Cut(l, cur.X, ansi.StringWidth(l))
		}
		out = append(out, edge.Render("│")+l+strings.Repeat(" ", max(inner-ansi.StringWidth(l), 0))+edge.Render("│"))
	}
	out = append(out, edge.Render("╰"+strings.Repeat("─", inner)+"╯"))
	out = append(out, m.t.Fg(theme.RoleTextMuted).Render(ansi.Truncate(m.caption(), m.width, "…")))
	if m.refuse != "" {
		out = append(out, m.t.Fg(theme.RoleError).Render(m.refuse))
	}
	return out
}
