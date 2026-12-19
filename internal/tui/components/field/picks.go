package field

import (
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/eleonorayaya/utena/internal/tui/theme"
)

// Pick is one thing a Picks field offers: the ID it gives back and the label it shows.
type Pick struct{ ID, Label string }

// Picks is a field that holds none, one or more of a fixed list; up and down move along it and space picks or
// unpicks.
type Picks struct {
	base
	picks  []Pick
	chosen map[string]bool
	at     int
}

// NewPicks is a field over picks, with none picked.
func NewPicks(t *theme.Theme, o Options, picks []Pick) *Picks {
	return &Picks{base: base{opts: o, t: t}, picks: picks, chosen: map[string]bool{}}
}

// Value is the IDs picked, in the order of the list, separated by commas ("" when none).
func (f *Picks) Value() string {
	var ids []string
	for _, p := range f.picks {
		if f.chosen[p.ID] {
			ids = append(ids, p.ID)
		}
	}
	return strings.Join(ids, ",")
}

func (f *Picks) Focus()             { f.focused = true }
func (f *Picks) Blur()              { f.focused = false }
func (f *Picks) SetWidth(width int) { f.width = width }
func (f *Picks) Multiline() bool    { return false }
func (f *Picks) AtEdge(bool) bool   { return true }
func (f *Picks) Check() bool        { return f.check(f.Value()) }
func (f *Picks) Normal() bool       { return true }
func (f *Picks) SetNormal(bool)     {}

func (f *Picks) Update(msg tea.Msg) tea.Cmd {
	if k, ok := msg.(tea.KeyPressMsg); ok && f.focused && len(f.picks) > 0 {
		switch k.String() {
		case "up":
			f.at = (f.at + len(f.picks) - 1) % len(f.picks)
		case "down":
			f.at = (f.at + 1) % len(f.picks)
		case "space":
			id := f.picks[f.at].ID
			f.chosen[id] = !f.chosen[id]
		}
	}
	return nil
}

// View is one line a pick, "[x]" before a picked one, and the mark of the cursor while focused.
func (f *Picks) View() string {
	lines := make([]string, len(f.picks))
	for i, p := range f.picks {
		box := "[ ] "
		if f.chosen[p.ID] {
			box = "[x] "
		}
		mark := ""
		if f.focused {
			mark = "  "
			if i == f.at {
				mark = "▸ "
			}
		}
		lines[i] = f.band(f.t.Fg(theme.RoleText)).Render(mark + box + p.Label)
	}
	if len(lines) == 0 {
		lines = append(lines, f.band(f.t.Fg(theme.RoleTextMuted)).Render("none"))
	}
	return f.view(strings.Join(lines, "\n"), "", nil)
}
