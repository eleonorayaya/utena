// Package worklist is the page the TUI starts on: the open goals, each with its tasks under it.
package worklist

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/tui/common"
	"github.com/eleonorayaya/utena/internal/tui/components/field"
	"github.com/eleonorayaya/utena/internal/tui/components/form"
	"github.com/eleonorayaya/utena/internal/tui/dialogs/dialog"
	"github.com/eleonorayaya/utena/internal/tui/keymap"
	"github.com/eleonorayaya/utena/internal/tui/layout"
	"github.com/eleonorayaya/utena/internal/tui/store/work"
	"github.com/eleonorayaya/utena/internal/tui/theme"
)

// Page lists the open goals with their tasks. It holds the cursor, as an item ID.
type Page struct {
	keys   keys
	work   *work.Store
	theme  *theme.Theme
	sel    string
	width  int
	height int
}

// New is the work list page; it reads w and draws with t.
func New(w *work.Store, t *theme.Theme) *Page { return &Page{keys: defaultKeys(), work: w, theme: t} }

func (p *Page) Title() string { return "Work" }

func (p *Page) Keys() keymap.KeyMap {
	k := []key.Binding{p.keys.Down, p.keys.Up, p.keys.Open, p.keys.Needs, p.keys.NewGoal}
	return keymap.PageKeys{Short: k, Full: [][]key.Binding{k}}
}

// rows are the open goals, each followed by its open tasks.
func (p *Page) rows() []api.WorkItem {
	var out []api.WorkItem
	for _, g := range p.work.Items() {
		if g.Type != "goal" || g.Status == "closed" {
			continue
		}
		out = append(out, g)
		for _, it := range p.work.Items() {
			if it.Parent == g.ID && it.Status != "closed" {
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
func (p *Page) Init() tea.Cmd { return nil }

// newGoalDialog is the dialog of a new goal: a title, an optional description and acceptance, and the project,
// which starts as the selected item's and is a choice among the known ones when there is more than one.
func (p *Page) newGoalDialog(r []api.WorkItem) common.Overlay {
	var projects []string
	for _, it := range p.work.Items() {
		for _, pr := range it.Projects {
			if !slices.Contains(projects, pr) {
				projects = append(projects, pr)
			}
		}
	}
	slices.Sort(projects)
	var selected string
	if len(r) > 0 && len(r[p.cursor(r)].Projects) > 0 {
		selected = r[p.cursor(r)].Projects[0]
	}
	title := func(v string) error {
		if strings.TrimSpace(v) == "" {
			return errors.New("a title is needed")
		}
		return nil
	}
	fields := []field.Field{
		field.NewInput(p.theme, field.Options{Name: "title", Label: "Title", Validate: title}),
		field.NewArea(p.theme, field.Options{Name: "description", Label: "Description"}),
		field.NewArea(p.theme, field.Options{Name: "acceptance", Label: "Acceptance"}),
	}
	if len(projects) > 0 {
		fields = append(fields, field.NewChoice(p.theme, field.Options{Name: "project", Label: "Project", Initial: selected}, projects))
	}
	return dialog.New("New goal", form.New("new goal", fields...), func(v map[string]string) tea.Msg {
		return work.CreateMsg{Req: api.NewWorkRequest{Title: v["title"], Project: v["project"], Description: v["description"], Acceptance: v["acceptance"]}}
	})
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
			d := p.newGoalDialog(r)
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
	if err := p.work.Err(); err != nil {
		out = append(out, t.Fg(theme.RoleError).Render("Could not read the work list: "+err.Error()))
	}
	r := p.rows()
	switch {
	case !p.work.Loaded():
		if p.work.Err() == nil {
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
	return layout.Fit(fmt.Sprintf("%s%s%s  %s", mark, indent, title.Render(it.Title), t.Fg(theme.RoleTextMuted).Render(it.Status)), p.width)
}
