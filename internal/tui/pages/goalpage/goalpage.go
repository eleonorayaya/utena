// Package goalpage is the page of one goal: its title, state, description and acceptance, then its tasks.
package goalpage

import (
	"fmt"
	"slices"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/tui/common"
	"github.com/eleonorayaya/utena/internal/tui/components/graph"
	"github.com/eleonorayaya/utena/internal/tui/components/needsyou"
	"github.com/eleonorayaya/utena/internal/tui/dialogs/edit"
	"github.com/eleonorayaya/utena/internal/tui/dialogs/newagent"
	"github.com/eleonorayaya/utena/internal/tui/dialogs/newtask"
	"github.com/eleonorayaya/utena/internal/tui/keymap"
	"github.com/eleonorayaya/utena/internal/tui/layout"
	"github.com/eleonorayaya/utena/internal/tui/store/agents"
	"github.com/eleonorayaya/utena/internal/tui/store/work"
	"github.com/eleonorayaya/utena/internal/tui/theme"
)

// Page shows one goal and its tasks. It holds the goal's ID and the cursor, as a task ID.
type Page struct {
	keys   keys
	work   *work.Store
	agents *agents.Store
	theme  *theme.Theme
	id     string
	sel    string
	width  int
	host   string
}

// New is the page of the goal with this ID; it reads w and a and draws with t. host is the host the new-agent form
// starts with.
func New(id string, w *work.Store, a *agents.Store, host string, t *theme.Theme) *Page {
	return &Page{keys: defaultKeys(), id: id, work: w, agents: a, host: host, theme: t}
}

// Title is the goal's title, or its ID while the goal is not in the store.
func (p *Page) Title() string {
	if g, _, ok := p.goal(); ok && g.Title != "" {
		return g.Title
	}
	return p.id
}

func (p *Page) Keys() keymap.KeyMap {
	k := []key.Binding{p.keys.Down, p.keys.Up, p.keys.Open, p.keys.New, p.keys.Edit}
	if p.allDone() {
		k = append(k, p.keys.Done)
	}
	if p.canStartAgent() {
		k = append(k, p.keys.Agent)
	}
	k = append(k, p.keys.Back)
	return keymap.PageKeys{Short: k, Full: [][]key.Binding{k}}
}

// goal is the goal and its tasks, blockers first; ok is false when the store has no such goal.
func (p *Page) goal() (g api.WorkItem, tasks []api.WorkItem, ok bool) {
	for _, it := range p.work.Items() {
		switch {
		case it.ID == p.id:
			g, ok = it, true
		case it.Parent == p.id:
			tasks = append(tasks, it)
		}
	}
	return g, graph.Order(tasks), ok
}

// allDone reports whether the goal is open and all its tasks are closed.
func (p *Page) allDone() bool {
	g, _, ok := p.goal()
	return ok && g.Status != "closed" && g.TasksClosed
}

// cursor is the index of the selected task. With none selected it is the first task that needs the person, else
// the first task; when the selected task is gone, the first task.
func (p *Page) cursor(tasks []api.WorkItem) int {
	if p.sel == "" {
		return max(slices.IndexFunc(tasks, func(t api.WorkItem) bool { return needsyou.Is(p.work, t.ID) }), 0)
	}
	return max(slices.IndexFunc(tasks, func(t api.WorkItem) bool { return t.ID == p.sel }), 0)
}

// canStartAgent is true for an open goal that is not assigned.
func (p *Page) canStartAgent() bool {
	g, _, ok := p.goal()
	return ok && g.Status != "closed" && g.Assignee == ""
}

func (p *Page) Focused() bool { return false }
func (p *Page) Init() tea.Cmd { return nil }

func (p *Page) Update(msg tea.Msg) (common.Page, tea.Cmd) {
	switch msg := msg.(type) {
	case work.Created:
		p.sel = msg.ID
	case work.Approved:
		if msg.Err == nil {
			p.sel = "" // the next task that needs the person
		}
	case tea.WindowSizeMsg:
		p.width = msg.Width
	case tea.KeyPressMsg:
		if key.Matches(msg, p.keys.New) {
			o := newtask.New(p.theme, p.id)
			return p, func() tea.Msg { return common.ShowMsg{Overlay: o} }
		}
		if g, _, ok := p.goal(); ok && key.Matches(msg, p.keys.Edit) {
			o := edit.New(p.theme, g)
			return p, func() tea.Msg { return common.ShowMsg{Overlay: o} }
		}
		if key.Matches(msg, p.keys.Done) && p.allDone() {
			return p, func() tea.Msg { return work.DoneMsg{ID: p.id} }
		}
		if key.Matches(msg, p.keys.Agent) && p.canStartAgent() {
			o := newagent.New(p.theme, p.id, p.host)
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
	if p.agents != nil && p.agents.Starting(p.id) {
		out = append(out, t.Fg(theme.RoleTextMuted).Render(layout.Fit("Starting an agent…", p.width)))
	}
	if n := needsyou.Tasks(p.work, p.id); n > 0 {
		out = append(out, needsyou.Count(t, n))
	}
	for _, s := range []struct{ name, text string }{{"Description", g.Description}, {"Acceptance", g.Acceptance}} {
		if s.text != "" {
			out = append(out, "", t.Fg(theme.RoleTextMuted).Render(s.name), ansi.Wrap(s.text, p.width, ""))
		}
	}
	if p.allDone() {
		out = append(out, "", t.Fg(theme.RoleTextStrong).Render(fmt.Sprintf("All %d tasks done: d mark the goal done, t add a task", len(tasks))))
	}
	out = append(out, "", t.Fg(theme.RoleTextMuted).Render("Tasks"))
	if len(tasks) == 0 {
		out = append(out, t.Fg(theme.RoleTextMuted).Render("No tasks."))
	}
	if len(tasks) > 0 {
		out = append(out, graph.Draw(t, tasks, tasks[p.cursor(tasks)].ID, p.width, func(id string) bool { return needsyou.Is(p.work, id) }))
	}
	return strings.Join(out, "\n")
}
