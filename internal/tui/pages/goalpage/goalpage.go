// Package goalpage is the page of one goal: its title, state, description and acceptance, then its tasks.
package goalpage

import (
	"errors"
	"slices"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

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

// Page shows one goal and its tasks. It holds the goal's ID and the cursor, as a task ID.
type Page struct {
	keys  keys
	work  *work.Store
	theme *theme.Theme
	id    string
	sel   string
	width int
}

// New is the page of the goal with this ID; it reads w and draws with t.
func New(id string, w *work.Store, t *theme.Theme) *Page {
	return &Page{keys: defaultKeys(), id: id, work: w, theme: t}
}

func (p *Page) Title() string { return "Goal " + p.id }

func (p *Page) Keys() keymap.KeyMap {
	k := []key.Binding{p.keys.Down, p.keys.Up, p.keys.Open, p.keys.New, p.keys.Back}
	return keymap.PageKeys{Short: k, Full: [][]key.Binding{k}}
}

// goal is the goal and its tasks in store order; ok is false when the store has no such goal.
func (p *Page) goal() (g api.WorkItem, tasks []api.WorkItem, ok bool) {
	for _, it := range p.work.Items() {
		switch {
		case it.ID == p.id:
			g, ok = it, true
		case it.Parent == p.id:
			tasks = append(tasks, it)
		}
	}
	return g, tasks, ok
}

// cursor is the index of the selected task; the first when the selected task is gone.
func (p *Page) cursor(tasks []api.WorkItem) int {
	return max(slices.IndexFunc(tasks, func(it api.WorkItem) bool { return it.ID == p.sel }), 0)
}

func (p *Page) Focused() bool { return false }

// newTask is the dialog that creates a task in this goal: the title is required, the description and the
// acceptance are not.
func (p *Page) newTask() common.Overlay {
	f := form.New("new task",
		field.NewInput(p.theme, field.Options{Name: "title", Label: "Title", Validate: func(s string) error {
			if strings.TrimSpace(s) == "" {
				return errors.New("the title is empty")
			}
			return nil
		}}),
		field.NewArea(p.theme, field.Options{Name: "description", Label: "Description"}),
		field.NewArea(p.theme, field.Options{Name: "acceptance", Label: "Acceptance"}),
	)
	return dialog.New("New task", f, func(v map[string]string) tea.Msg {
		return work.CreateMsg{Req: api.NewWorkRequest{
			Title:       strings.TrimSpace(v["title"]),
			Parent:      p.id,
			Description: v["description"],
			Acceptance:  v["acceptance"],
		}}
	})
}

func (p *Page) Update(msg tea.Msg) (common.Page, tea.Cmd) {
	switch msg := msg.(type) {
	case work.Created:
		p.sel = msg.ID
	case tea.WindowSizeMsg:
		p.width = msg.Width
	case tea.KeyPressMsg:
		if key.Matches(msg, p.keys.New) {
			o := p.newTask()
			return p, func() tea.Msg { return common.ShowMsg{Overlay: o} }
		}
		if key.Matches(msg, p.keys.Back) {
			return p, func() tea.Msg { return common.PopMsg{} }
		}
		_, tasks, _ := p.goal()
		if len(tasks) == 0 {
			return p, nil
		}
		i := p.cursor(tasks)
		switch {
		case key.Matches(msg, p.keys.Down):
			p.sel = tasks[min(i+1, len(tasks)-1)].ID
		case key.Matches(msg, p.keys.Up):
			p.sel = tasks[max(i-1, 0)].ID
		case key.Matches(msg, p.keys.Open):
			id := tasks[i].ID
			return p, func() tea.Msg { return common.OpenMsg{Route: "task", ID: id} }
		}
	}
	return p, nil
}

func (p *Page) View() string {
	t := p.theme
	g, tasks, ok := p.goal()
	if !ok {
		return t.Fg(theme.RoleTextMuted).Render(layout.Fit("No goal "+p.id+".", p.width))
	}
	out := []string{
		t.Bold(theme.RoleTextStrong).Render(layout.Fit(g.Title, p.width)),
		t.Fg(theme.RoleTextMuted).Render(layout.Fit(g.Status, p.width)),
	}
	for _, s := range []struct{ name, text string }{{"Description", g.Description}, {"Acceptance", g.Acceptance}} {
		if s.text != "" {
			out = append(out, "", t.Fg(theme.RoleTextMuted).Render(s.name), ansi.Wrap(s.text, p.width, ""))
		}
	}
	out = append(out, "", t.Fg(theme.RoleTextMuted).Render("Tasks"))
	if len(tasks) == 0 {
		out = append(out, t.Fg(theme.RoleTextMuted).Render("No tasks."))
	}
	i := p.cursor(tasks)
	for j, it := range tasks {
		mark, title := "  ", t.Fg(theme.RoleText)
		if j == i {
			mark, title = "▸ ", t.Bold(theme.RoleTextStrong)
		}
		line := layout.Spread(mark+title.Render(it.Title), t.Fg(theme.RoleTextMuted).Render(it.Status), p.width)
		out = append(out, line)
	}
	return strings.Join(out, "\n")
}
