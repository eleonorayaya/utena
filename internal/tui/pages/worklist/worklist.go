// Package worklist is the page the TUI starts on: the open goals, with their tasks under them when shown (hidden at first).
package worklist

import (
	"fmt"
	"slices"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/tui/common"
	"github.com/eleonorayaya/utena/internal/tui/components/graph"
	"github.com/eleonorayaya/utena/internal/tui/components/needsyou"
	"github.com/eleonorayaya/utena/internal/tui/dialogs/newgoal"
	"github.com/eleonorayaya/utena/internal/tui/keymap"
	"github.com/eleonorayaya/utena/internal/tui/layout"
	"github.com/eleonorayaya/utena/internal/tui/store/projects"
	"github.com/eleonorayaya/utena/internal/tui/store/work"
	"github.com/eleonorayaya/utena/internal/tui/theme"
)

// Page lists the open goals with their tasks. It holds the cursor, as an item ID.
type Page struct {
	keys     keys
	work     *work.Store
	projects *projects.Store
	theme    *theme.Theme
	sel      string
	tasks    bool // whether the tasks under each goal are listed
	width    int
	height   int
}

// New is the work list page; it reads w and draws with t.
func New(w *work.Store, ps *projects.Store, t *theme.Theme) *Page {
	return &Page{keys: defaultKeys(), work: w, projects: ps, theme: t}
}

func (p *Page) Title() string { return "Work" }

func (p *Page) Keys() keymap.KeyMap {
	k := []key.Binding{p.keys.Down, p.keys.Up, p.keys.Open, p.keys.Needs, p.keys.NewGoal, p.keys.Tasks}
	return keymap.PageKeys{Short: k, Full: [][]key.Binding{k}}
}

// rows are the open goals, each followed by its open tasks when p.tasks is set, in the order of the goal page.
func (p *Page) rows() []api.WorkItem {
	var out []api.WorkItem
	for _, g := range p.work.Items() {
		if g.Type != "goal" || g.Status == "closed" {
			continue
		}
		out = append(out, g)
		if !p.tasks {
			continue
		}
		var kids []api.WorkItem
		for _, it := range p.work.Items() {
			if it.Parent == g.ID {
				kids = append(kids, it)
			}
		}
		// Order sees the closed tasks too, so a task waiting on one still sorts as the goal page does.
		for _, it := range graph.Order(kids) {
			if it.Status != "closed" {
				out = append(out, it)
			}
		}
	}
	return out
}

// cursor is the index of the selected row; the first row when the selected item is gone.
func (p *Page) cursor(r []api.WorkItem) int {
	return max(slices.IndexFunc(r, func(it api.WorkItem) bool { return it.ID == p.sel }), 0)
}

func (p *Page) Focused() bool { return false }

// Init asks for the projects the new-goal dialog offers.
func (p *Page) Init() tea.Cmd { return func() tea.Msg { return projects.ListMsg{} } }

// project is the first project of the selected item, or "".
func (p *Page) project(r []api.WorkItem) string {
	if len(r) > 0 && len(r[p.cursor(r)].Projects) > 0 {
		return r[p.cursor(r)].Projects[0]
	}
	return ""
}

func (p *Page) Update(msg tea.Msg) (common.Page, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		p.width, p.height = msg.Width, msg.Height
	case work.Created:
		p.sel = msg.ID
	case tea.KeyPressMsg:
		if key.Matches(msg, p.keys.Needs) {
			return p, func() tea.Msg { return common.OpenMsg{Route: "needs"} }
		}
		r := p.rows()
		if key.Matches(msg, p.keys.NewGoal) {
			d := newgoal.New(p.theme, p.projects.Names(), p.project(r))
			return p, func() tea.Msg { return common.ShowMsg{Overlay: d} }
		}
		if len(r) == 0 {
			return p, nil
		}
		i := p.cursor(r)
		switch {
		case key.Matches(msg, p.keys.Down):
			p.sel = r[min(i+1, len(r)-1)].ID
		case key.Matches(msg, p.keys.Up):
			p.sel = r[max(i-1, 0)].ID
		case key.Matches(msg, p.keys.Tasks):
			p.tasks = !p.tasks
		case key.Matches(msg, p.keys.Open):
			it := r[i]
			return p, func() tea.Msg { return common.OpenMsg{Route: it.Type, ID: it.ID} }
		}
	}
	return p, nil
}

func (p *Page) View() string {
	t := p.theme
	var out []string
	r := p.rows()
	switch {
	case !p.work.Loaded():
		if p.work.Fetch().Err() == nil {
			out = append(out, t.Fg(theme.RoleTextMuted).Render("Loading…"))
		}
		return strings.Join(out, "\n")
	case len(r) == 0:
		return strings.Join(append(out, t.Fg(theme.RoleTextMuted).Render("No open goals.")), "\n")
	}
	i := p.cursor(r)
	first := max(i-max(p.height-len(out), 1)+1, 0)
	for j := first; j < len(r); j++ {
		out = append(out, p.row(t, r[j], j == i))
	}
	return strings.Join(out, "\n")
}

func (p *Page) row(t *theme.Theme, it api.WorkItem, selected bool) string {
	mark, indent, title := "  ", "", t.Fg(theme.RoleText)
	if it.Type != "goal" {
		indent = "  "
		title = t.Fg(theme.RoleTextSecondary)
	}
	if selected {
		mark, title = "▸ ", t.Bold(theme.RoleTextStrong)
	}
	left := fmt.Sprintf("%s%s%s  %s", mark, indent, title.Render(it.Title), t.Fg(theme.RoleTextMuted).Render(it.Status))
	if needsyou.Is(p.work, it.ID) {
		return layout.Spread(left, needsyou.Mark(t), p.width) // the left is cut first, so the mark stays
	}
	return layout.Fit(left, p.width)
}
