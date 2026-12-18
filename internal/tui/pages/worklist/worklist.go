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
	"github.com/eleonorayaya/utena/internal/tui/keymap"
	"github.com/eleonorayaya/utena/internal/tui/layout"
	"github.com/eleonorayaya/utena/internal/tui/store/work"
	"github.com/eleonorayaya/utena/internal/tui/theme"
)

// Page lists the open goals with their tasks. It holds the cursor, as an item ID, and the form for a new goal
// while one is open.
type Page struct {
	form   *form.Model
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

// Capturing is true while the new-goal form is open, so q and ? reach it.
func (p *Page) Capturing() bool { return p.form.Focused() }

func (p *Page) Keys() keymap.KeyMap {
	if p.form.Focused() {
		return p.form.Keys()
	}
	k := []key.Binding{p.keys.Down, p.keys.Up, p.keys.Open, p.keys.NewGoal}
	return keymap.PageKeys{Short: k, Full: [][]key.Binding{k}}
}

// rows are the open goals, each followed by its tasks.
func (p *Page) rows() []api.WorkItem {
	var out []api.WorkItem
	for _, g := range p.work.Items() {
		if g.Type != "goal" || g.Status == "closed" {
			continue
		}
		out = append(out, g)
		for _, it := range p.work.Items() {
			if it.Parent == g.ID {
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

// newGoalForm is the form of a new goal; the project starts as the selected item's.
func (p *Page) newGoalForm(r []api.WorkItem) *form.Model {
	var project string
	if len(r) > 0 {
		if ps := r[p.cursor(r)].Projects; len(ps) > 0 {
			project = ps[0]
		}
	}
	needed := func(what string) func(string) error {
		return func(v string) error {
			if strings.TrimSpace(v) == "" {
				return errors.New(what + " is needed")
			}
			return nil
		}
	}
	f := form.New("goal",
		field.NewInput(p.theme, field.Options{Name: "title", Label: "Title", Validate: needed("a title")}),
		field.NewArea(p.theme, field.Options{Name: "description", Label: "Description"}),
		field.NewArea(p.theme, field.Options{Name: "acceptance", Label: "Acceptance"}),
		field.NewInput(p.theme, field.Options{Name: "project", Label: "Project", Initial: project, Validate: needed("a project")}),
	)
	f.Update(tea.WindowSizeMsg{Width: p.width, Height: p.height})
	return f
}

func (p *Page) Update(msg tea.Msg) (common.Page, tea.Cmd) {
	if sz, ok := msg.(tea.WindowSizeMsg); ok {
		p.width, p.height = sz.Width, sz.Height
	}
	if created, ok := msg.(work.Created); ok {
		p.sel = created.ID
		return p, nil
	}
	if p.form.Focused() {
		cmd := p.form.Update(msg)
		return p, cmd
	}
	switch msg := msg.(type) {
	case form.Cancelled:
		p.form = nil
	case form.Submitted:
		p.form = nil
		return p, func() tea.Msg {
			v := msg.Values
			return work.CreateMsg{Req: api.NewWorkRequest{Title: v["title"], Project: v["project"], Description: v["description"], Acceptance: v["acceptance"]}}
		}
	case tea.KeyPressMsg:
		r := p.rows()
		if key.Matches(msg, p.keys.NewGoal) {
			p.form = p.newGoalForm(r)
			return p, nil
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
	if p.form.Focused() {
		return p.form.View()
	}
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
