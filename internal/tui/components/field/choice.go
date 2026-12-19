package field

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/eleonorayaya/utena/internal/tui/theme"
)

// Choice is a field that holds one of a fixed list; left and right move between them.
type Choice struct {
	base
	choices []string
	at      int
}

// NewChoice is a field over choices (none is allowed: its value is then "", for Validate to refuse), starting on o.Initial or else the first.
func NewChoice(t *theme.Theme, o Options, choices []string) *Choice {
	return &Choice{base: base{opts: o, t: t}, choices: choices, at: max(slices.Index(choices, o.Initial), 0)}
}

func (f *Choice) Value() string {
	if len(f.choices) == 0 {
		return ""
	}
	return f.choices[f.at]
}

func (f *Choice) Focus()             { f.focused = true }
func (f *Choice) Blur()              { f.focused = false }
func (f *Choice) SetWidth(width int) { f.width = width }
func (f *Choice) Multiline() bool    { return false }
func (f *Choice) AtEdge(bool) bool   { return true }
func (f *Choice) Check() bool        { return f.check(f.Value()) }
func (f *Choice) Normal() bool       { return true }
func (f *Choice) SetNormal(bool)     {}

func (f *Choice) Update(msg tea.Msg) tea.Cmd {
	if k, ok := msg.(tea.KeyPressMsg); ok && f.focused && len(f.choices) > 1 {
		switch k.String() {
		case "left":
			f.at = (f.at + len(f.choices) - 1) % len(f.choices)
		case "right":
			f.at = (f.at + 1) % len(f.choices)
		}
	}
	return nil
}

func (f *Choice) View() string {
	text := f.Value()
	if text == "" {
		text = "none"
	}
	if f.focused && len(f.choices) > 1 {
		text = "◂ " + text + " ▸"
	}
	return f.view(f.band(f.t.Fg(theme.RoleText)).Render(text), "", nil)
}
