// Package taskpage is the page of one task: its goal, then the task itself.
package taskpage

import (
	"slices"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/tui/common"
	"github.com/eleonorayaya/utena/internal/tui/keymap"
	"github.com/eleonorayaya/utena/internal/tui/layout"
	"github.com/eleonorayaya/utena/internal/tui/store/work"
	"github.com/eleonorayaya/utena/internal/tui/theme"
)

// Page shows one task.
type Page struct {
	keys  keys
	id    string
	width int
	// awaiting is whether the caller can approve this task, as of the last View; Keys shows approve only then.
	awaiting bool
}

// New is the page of the task with this ID.
func New(id string) *Page { return &Page{keys: defaultKeys(), id: id} }

func (p *Page) Title() string { return "Task " + p.id }

func (p *Page) Keys() keymap.KeyMap {
	k := []key.Binding{p.keys.Back}
	if p.awaiting {
		k = []key.Binding{p.keys.Approve, p.keys.Back}
	}
	return keymap.PageKeys{Short: k, Full: [][]key.Binding{k}}
}

func (p *Page) Update(msg tea.Msg, c common.Context) (common.Page, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		p.width = msg.Width
	case tea.KeyPressMsg:
		switch {
		case key.Matches(msg, p.keys.Back):
			return p, func() tea.Msg { return common.PopMsg{} }
		case key.Matches(msg, p.keys.Approve):
			if p.awaitingMe(c) {
				return p, func() tea.Msg { return common.ApproveMsg{ID: p.id} }
			}
		}
	}
	return p, nil
}

func (p *Page) awaitingMe(c common.Context) bool {
	return slices.ContainsFunc(work.AwaitingMyApproval(c.Work), func(it api.WorkItem) bool { return it.ID == p.id })
}

func (p *Page) View(c common.Context) string {
	p.awaiting = p.awaitingMe(c)
	t := c.Theme
	muted := t.Fg(theme.RoleTextMuted)
	var task, goal api.WorkItem
	var found bool
	items := c.Work.Items()
	if i := slices.IndexFunc(items, func(it api.WorkItem) bool { return it.ID == p.id }); i >= 0 {
		task, found = items[i], true
	}
	if !found {
		return muted.Render(layout.Fit("No task "+p.id+".", p.width))
	}
	if i := slices.IndexFunc(items, func(it api.WorkItem) bool { return it.ID == task.Parent }); i >= 0 {
		goal = items[i]
	}
	var out []string
	if goal.ID != "" {
		out = append(out, muted.Render(layout.Fit("Goal: "+goal.Title, p.width)), "")
	}
	out = append(out, t.Bold(theme.RoleTextStrong).Render(layout.Fit(task.Title, p.width)), muted.Render(layout.Fit(task.Status, p.width)))
	var blocking []string
	for _, it := range items {
		if slices.Contains(task.After, it.ID) {
			blocking = append(blocking, it.ID+" "+it.Title+" ("+it.Status+")")
		}
	}
	for _, s := range []struct{ name, text string }{
		{"Description", task.Description},
		{"Acceptance", task.Acceptance},
		{"Notes", task.Notes},
		{"Blocked by", strings.Join(blocking, "\n")},
	} {
		if s.text != "" {
			out = append(out, "", muted.Render(s.name), ansi.Wrap(s.text, p.width, ""))
		}
	}
	return strings.Join(out, "\n")
}
