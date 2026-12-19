// Package goalspage is the page of every goal: its state, how many of its tasks are closed, and a mark when it
// needs the person. Closed goals show on a key.
package goalspage

import (
	"fmt"
	"slices"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/tui/common"
	"github.com/eleonorayaya/utena/internal/tui/components/needsyou"
	"github.com/eleonorayaya/utena/internal/tui/components/row"
	"github.com/eleonorayaya/utena/internal/tui/components/status"
	"github.com/eleonorayaya/utena/internal/tui/keymap"
	"github.com/eleonorayaya/utena/internal/tui/layout"
	"github.com/eleonorayaya/utena/internal/tui/store/work"
	"github.com/eleonorayaya/utena/internal/tui/theme"
)

// Page lists the goals. It holds the cursor, as a goal ID, and whether closed goals show.
type Page struct {
	keys   keys
	work   *work.Store
	theme  *theme.Theme
	sel    string
	closed bool
	width  int
	height int
}

// New is the page of the goals in w, drawn with t.
func New(w *work.Store, t *theme.Theme) *Page {
	return &Page{keys: defaultKeys(), work: w, theme: t}
}

func (p *Page) Title() string { return "Goals" }

func (p *Page) Keys() keymap.KeyMap {
	closed := p.keys.Closed
	if p.closed {
		closed.SetHelp("c", "hide closed")
	}
	k := []key.Binding{p.keys.Down, p.keys.Up, p.keys.Open, closed, p.keys.Back}
	return keymap.PageKeys{Short: k, Full: [][]key.Binding{k}}
}

func (p *Page) Init() tea.Cmd { return nil }

func (p *Page) Focused() bool { return false }

// goals are the goals to list, in the order of the work list: closed ones only when asked for.
func (p *Page) goals() []api.WorkItem {
	return slices.DeleteFunc(slices.Clone(p.work.Items()), func(it api.WorkItem) bool {
		return it.Type != "goal" || it.Status == "closed" && !p.closed
	})
}

// cursor is the index of the selected goal; the first when it is gone.
func (p *Page) cursor(goals []api.WorkItem) int {
	return max(slices.IndexFunc(goals, func(g api.WorkItem) bool { return g.ID == p.sel }), 0)
}

func (p *Page) Update(msg tea.Msg) (common.Page, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		p.width, p.height = msg.Width, msg.Height
	case tea.KeyPressMsg:
		goals := p.goals()
		i := p.cursor(goals)
		switch {
		case key.Matches(msg, p.keys.Back):
			return p, func() tea.Msg { return common.PopMsg{} }
		case key.Matches(msg, p.keys.Closed):
			p.closed = !p.closed
			return p, nil
		case len(goals) == 0:
			return p, nil
		case key.Matches(msg, p.keys.Down):
			p.sel = goals[min(i+1, len(goals)-1)].ID
		case key.Matches(msg, p.keys.Up):
			p.sel = goals[max(i-1, 0)].ID
		case key.Matches(msg, p.keys.Open):
			return p, func() tea.Msg { return common.OpenMsg{Route: "goal", ID: goals[i].ID} }
		}
	}
	return p, nil
}

func (p *Page) View() string {
	t := p.theme
	muted := t.Fg(theme.RoleTextMuted)
	if !p.work.Loaded() {
		return muted.Render("Loading…")
	}
	goals := p.goals()
	if len(goals) == 0 {
		return muted.Render("No goals.")
	}
	cur := p.cursor(goals)
	lines := make([]string, len(goals))
	for i, g := range goals {
		lines[i] = p.row(g, i == cur)
	}
	// The selected goal is the last one that fits: take the rows above it while they fit the height.
	first := max(cur+1-max(p.height, 1), 0)
	return strings.Join(lines[first:], "\n")
}

func (p *Page) row(g api.WorkItem, sel bool) string {
	t := p.theme
	kind, role := status.Of(*p.work, g), theme.RoleText
	if g.Status == "paused" {
		kind, role = status.Paused, theme.RoleTextFaint
	}
	var closed, total int
	for _, it := range p.work.Items() {
		if it.Parent == g.ID {
			total++
			if it.Status == "closed" {
				closed++
			}
		}
	}
	right := t.Fg(theme.RoleTextMuted).Render(fmt.Sprintf("%d of %d", closed, total))
	if needsyou.Is(p.work, g.ID) {
		right = needsyou.Mark(t) + " " + right
	}
	left := row.Bar(t, sel) + kind.Glyph(t) + " " + row.Title(t, sel, role).Render(g.Title)
	return layout.Spread(left, right, p.width)
}
