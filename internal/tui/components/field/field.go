// Package field is one input of a form: a label, an input and the reason the last check refused its value. Input
// is one line over a textinput, Area several lines over a textarea. Both draw with theme roles only.
package field

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/eleonorayaya/utena/internal/tui/theme"
)

// Field is what a form needs of an input.
type Field interface {
	Name() string               // the key of its value in form.Submitted
	Value() string              // what the input holds
	Focus()                     // gives the input the keys
	Blur()                      // takes them away
	SetWidth(width int)         // sizes the input to a line of width columns
	Check() bool                // runs Validate, keeps its error for View, says whether the value is accepted
	Update(msg tea.Msg) tea.Cmd // gives the message to the input and returns the command it asks for
	View() string               // the label, the input and the reason of a refusal
	Multiline() bool            // whether shift+enter and alt+enter are a new line in the input; enter sends the form either way
	AtEdge(down bool) bool      // whether j (down) or k (up) has no line left to move to in the field, so the form moves to the next or previous field; a one-line field always
	Normal() bool               // whether the field is in vim normal mode, where the form takes esc, enter and the keys that move between fields; a choice is always
	Rows() (want, floor int)    // the lines the input would fill with all its text shown, and the fewest it may be shown in
	SetRows(n int)              // shows n lines of the input, at least floor; one that has fewer lines of text scrolls
	SetNormal(on bool)          // puts the field in normal or insert mode, so a form carries the mode from one field to the next
}

// Options says what a field asks for.
type Options struct {
	Name     string             // the key of its value in form.Submitted
	Label    string             // the line above the input
	Initial  string             // the text the input starts with
	Validate func(string) error // refuses a value; nil accepts all
}

// indent is the margin of a value, where the bar of the focused field stands; bar is that bar.
const (
	indent = "  "
	bar    = "▎"
)

// base is what both kinds share.
type base struct {
	opts    Options
	t       *theme.Theme
	err     error
	focused bool
	width   int
}

// band puts the focused field's background band under s; an unfocused field or a plain theme has none.
func (b *base) band(s lipgloss.Style) lipgloss.Style {
	if !b.focused {
		return s
	}
	return b.raised(s)
}

// raised is s on the raised background; a plain theme has none.
func (b *base) raised(s lipgloss.Style) lipgloss.Style {
	if b.t.Plain() {
		return s
	}
	return s.Background(b.t.Color(theme.RoleBgRaised))
}

func (b *base) Name() string { return b.opts.Name }

// Rows and SetRows are for an input of one line, which never grows.
func (b *base) Rows() (want, floor int) { return 1, 1 }
func (b *base) SetRows(int)             {}

// check validates value and keeps the error.
func (b *base) check(value string) bool {
	b.err = nil
	if b.opts.Validate != nil {
		b.err = b.opts.Validate(value)
	}
	return b.err == nil
}

// view is the label on its own line, with the vim mode after it while the field is focused, the value lines under it and the error under them. A value line starts with
// the margin, or with the brand bar while the field is focused, and a focused field's lines are padded to the
// width so the band runs across it.
func (b *base) view(value, mode string) string {
	label := b.t.Fg(theme.RoleTextMuted).Render(b.opts.Label)
	if b.focused && mode != "" {
		label += "  " + b.t.Fg(theme.RoleTextFaint).Render(mode)
	}
	lines := []string{label}
	margin := indent
	if b.focused {
		margin = b.band(b.t.Fg(theme.RoleBrand)).Render(bar) + b.band(lipgloss.NewStyle()).Render(" ")
	}
	for _, l := range strings.Split(value, "\n") {
		if pad := b.width - ansi.StringWidth(l) - len(indent); b.focused && pad > 0 {
			l += b.band(lipgloss.NewStyle()).Render(strings.Repeat(" ", pad))
		}
		lines = append(lines, margin+l)
	}
	if b.err != nil {
		lines = append(lines, indent+b.t.Fg(theme.RoleError).Render(b.err.Error()))
	}
	return strings.Join(lines, "\n")
}
