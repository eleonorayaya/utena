// Package needs is the Needs you page: the tasks waiting for the person's approval and the goals with all tasks done, a task with its goal under it.
package needs

import (
	"slices"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/tui/common"
	"github.com/eleonorayaya/utena/internal/tui/keymap"
	"github.com/eleonorayaya/utena/internal/tui/layout"
	"github.com/eleonorayaya/utena/internal/tui/store/work"
	"github.com/eleonorayaya/utena/internal/tui/theme"
)

// Page lists the tasks awaiting the caller's approval. It holds the cursor, as an item ID.
type Page struct {
	keys   keys
	work   *work.Store
	theme  *theme.Theme
	sel    string
	known  map[string]bool // the IDs the page has listed
	fresh  map[string]bool // the IDs that arrived after the first list and have not been selected yet
	width  int
	height int
}

// New is the Needs you page; it reads w and draws with t.
func New(w *work.Store, t *theme.Theme) *Page { return &Page{keys: defaultKeys(), work: w, theme: t} }

func (p *Page) Title() string { return "Needs you" }

func (p *Page) Keys() keymap.KeyMap {
	k := []key.Binding{p.keys.Down, p.keys.Up, p.keys.Open, p.keys.Next, p.keys.Back}
	return keymap.PageKeys{Short: k, Full: [][]key.Binding{k}}
}

func (p *Page) Focused() bool { return false }
func (p *Page) Init() tea.Cmd { return nil }

// cursor is the index of the selected row; the first row when the selected item is gone.
func (p *Page) cursor(r []api.WorkItem) int {
	return max(slices.IndexFunc(r, func(it api.WorkItem) bool { return it.ID == p.sel }), 0)
}

// arrived pins the selection to its item, so rows arriving above do not move it, marks the rows that were not in
// the page before (none on the first list), and forgets the marks of rows that left.
func (p *Page) arrived(r []api.WorkItem) {
	if len(r) > 0 {
		p.sel = r[p.cursor(r)].ID
	}
	first := p.known == nil
	here := map[string]bool{}
	fresh := map[string]bool{}
	for _, it := range r {
		here[it.ID] = true
		if !first && !p.known[it.ID] || p.fresh[it.ID] {
			fresh[it.ID] = true
		}
	}
	delete(fresh, p.sel)
	p.known, p.fresh = here, fresh
}

func open(it api.WorkItem) tea.Cmd {
	return func() tea.Msg { return common.OpenMsg{Route: it.Type, ID: it.ID} }
}

func (p *Page) Update(msg tea.Msg) (common.Page, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		p.width, p.height = msg.Width, msg.Height
	case work.Listed:
		if msg.Err == nil {
			p.arrived(work.NeedsMe(*p.work))
		}
	case tea.KeyPressMsg:
		if key.Matches(msg, p.keys.Back) {
			return p, func() tea.Msg { return common.PopMsg{} }
		}
		r := work.NeedsMe(*p.work)
		if len(r) == 0 {
			return p, nil
		}
		i := p.cursor(r)
		switch {
		case key.Matches(msg, p.keys.Down):
			p.sel = r[min(i+1, len(r)-1)].ID
			delete(p.fresh, p.sel)
		case key.Matches(msg, p.keys.Up):
			p.sel = r[max(i-1, 0)].ID
			delete(p.fresh, p.sel)
		case key.Matches(msg, p.keys.Open):
			return p, open(r[i])
		case key.Matches(msg, p.keys.Next):
			next := r[(i+1)%len(r)]
			p.sel = next.ID
			delete(p.fresh, p.sel)
			return p, open(next)
		}
	}
	return p, nil
}

func (p *Page) View() string {
	t := p.theme
	var out []string
	r := work.NeedsMe(*p.work)
	switch {
	case !p.work.Loaded():
		if p.work.Fetch().Err() == nil {
			out = append(out, t.Fg(theme.RoleTextMuted).Render("Loading…"))
		}
		return strings.Join(out, "\n")
	case len(r) == 0:
		return strings.Join(append(out, t.Fg(theme.RoleTextMuted).Render("Nothing needs you.")), "\n")
	}
	i := p.cursor(r)
	// The selected row is the last one that fits: take rows above it while their lines fit the height.
	first, used := i, len(p.row(t, r[i], true))
	for first > 0 && used+len(p.row(t, r[first-1], false)) <= p.height {
		first--
		used += len(p.row(t, r[first], false))
	}
	for j := first; j < len(r); j++ {
		out = append(out, p.row(t, r[j], j == i)...)
	}
	return strings.Join(out, "\n")
}

// row is the item's title line and, for a task, under it the title of its goal: two lines, or one for a goal.
func (p *Page) row(t *theme.Theme, it api.WorkItem, selected bool) []string {
	mark, title := "  ", t.Fg(theme.RoleText)
	if selected {
		mark, title = "▸ ", t.Bold(theme.RoleTextStrong)
	}
	head := mark + title.Render(it.Title)
	if p.fresh[it.ID] {
		head += "  " + t.Fg(theme.RoleNew).Render("new")
	}
	lines := []string{layout.Fit(head, p.width)}
	if g := p.goal(it); g != "" {
		lines = append(lines, layout.Fit("  "+t.Fg(theme.RoleTextMuted).Render(g), p.width))
	}
	return lines
}

func (p *Page) goal(it api.WorkItem) string {
	for _, g := range p.work.Items() {
		if g.ID == it.Parent {
			return g.Title
		}
	}
	return ""
}
