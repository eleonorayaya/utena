// Package field is one input of a form: a label, an input and the reason the last check refused its value. Input
// is one line over a textinput, Area several lines over a textarea. Both draw with theme roles only.
package field

import (
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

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
	EnterSends() bool           // whether enter sends the form; otherwise it is a new line in the input
}

// Options says what a field asks for.
type Options struct {
	Name     string             // the key of its value in form.Submitted
	Label    string             // the line above the input
	Initial  string             // the text the input starts with
	Validate func(string) error // refuses a value; nil accepts all
}

// prompt is the bar before the text; promptWidth is its width.
const (
	prompt      = "▌ "
	promptWidth = 2
)

// base is what both kinds share.
type base struct {
	opts Options
	t    *theme.Theme
	err  error
}

func (b *base) Name() string { return b.opts.Name }

// check validates value and keeps the error.
func (b *base) check(value string) bool {
	b.err = nil
	if b.opts.Validate != nil {
		b.err = b.opts.Validate(value)
	}
	return b.err == nil
}

// view is the label, the drawn input and the error, one under the other.
func (b *base) view(input string) string {
	lines := []string{b.t.Fg(theme.RoleTextSecondary).Render(b.opts.Label), input}
	if b.err != nil {
		lines = append(lines, b.t.Fg(theme.RoleError).Render(b.err.Error()))
	}
	return lipgloss.JoinVertical(lipgloss.Left, lines...)
}
