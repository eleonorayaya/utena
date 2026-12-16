// Package taskpage is the page of one task in its goal: the goal, what blocks the task and what it blocks, then the
// task itself.
package taskpage

import (
	"cmp"
	"slices"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/tui/common"
	"github.com/eleonorayaya/utena/internal/tui/keymap"
	"github.com/eleonorayaya/utena/internal/tui/layout"
	"github.com/eleonorayaya/utena/internal/tui/theme"
)

// Page shows one task. < and > move to the goal's previous and next task.
type Page struct {
	keys  keys
	id    string
	width int
}

// New is the page of the task with this ID.
func New(id string) *Page { return &Page{keys: defaultKeys(), id: id} }

func (p *Page) Title() string { return "Task " + p.id }

func (p *Page) Keys() keymap.KeyMap {
	k := []key.Binding{p.keys.Prev, p.keys.Next, p.keys.Back}
	return keymap.PageKeys{Short: k, Full: [][]key.Binding{k}}
}

// find is the task, its goal (zero when the store has none) and the goal's tasks in store order.
func (p *Page) find(c common.Context) (task, goal api.WorkItem, siblings []api.WorkItem, ok bool) {
	items := c.Work.Items()
	i := slices.IndexFunc(items, func(it api.WorkItem) bool { return it.ID == p.id })
	if i < 0 {
		return task, goal, nil, false
	}
	task = items[i]
	for _, it := range items {
		switch {
		case it.ID == task.Parent:
			goal = it
		case task.Parent != "" && it.Parent == task.Parent:
			siblings = append(siblings, it)
		}
	}
	return task, goal, siblings, true
}

func (p *Page) Update(msg tea.Msg, c common.Context) (common.Page, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		p.width = msg.Width
	case tea.KeyPressMsg:
		switch {
		case key.Matches(msg, p.keys.Back):
			id := p.id
			return p, func() tea.Msg { return common.PopMsg{ID: id} }
		case key.Matches(msg, p.keys.Prev), key.Matches(msg, p.keys.Next):
			_, _, siblings, _ := p.find(c)
			i := slices.IndexFunc(siblings, func(it api.WorkItem) bool { return it.ID == p.id })
			if key.Matches(msg, p.keys.Prev) {
				i--
			} else {
				i++
			}
			if i >= 0 && i < len(siblings) {
				p.id = siblings[i].ID
			}
		}
	}
	return p, nil
}

func (p *Page) View(c common.Context) string {
	t := c.Theme
	muted := t.Fg(theme.RoleTextMuted)
	task, goal, _, ok := p.find(c)
	if !ok {
		return muted.Render(layout.Fit("No task "+p.id+".", p.width))
	}
	var out []string
	section := func(name, text string) {
		if text != "" {
			out = append(out, "", muted.Render(name), ansi.Wrap(text, p.width, ""))
		}
	}
	if goal.ID != "" {
		out = append(out, muted.Render(layout.Fit("Goal: "+goal.Title, p.width)))
		if goal.Description != "" {
			out = append(out, ansi.Wrap(goal.Description, p.width, ""))
		}
		out = append(out, "")
	}
	out = append(out, t.Bold(theme.RoleTextStrong).Render(layout.Fit(task.Title, p.width)), muted.Render(layout.Fit(task.Status, p.width)))
	var blocking, blocked []string
	for _, it := range c.Work.Items() {
		if slices.Contains(task.After, it.ID) {
			blocking = append(blocking, it.ID+" "+it.Title+" ("+it.Status+")")
		}
		if slices.Contains(it.After, task.ID) {
			blocked = append(blocked, it.ID+" "+it.Title+" ("+it.Status+")")
		}
	}
	section("Blocked by", strings.Join(blocking, "\n"))
	section("Unblocks", strings.Join(blocked, "\n"))
	section("Description", task.Description)
	section("Acceptance", task.Acceptance)
	// While a task is in review its completion note is in Notes; once closed, the close reason is.
	section("Completion note", cmp.Or(task.CloseReason, task.Notes))
	var activity []string
	for _, a := range []struct {
		what string
		at   *time.Time
	}{{"Created", task.CreatedAt}, {"Updated", task.UpdatedAt}, {"Closed", task.ClosedAt}} {
		if a.at != nil {
			activity = append(activity, a.what+" "+a.at.Format("2006-01-02 15:04"))
		}
	}
	section("Activity", strings.Join(activity, "\n"))
	return strings.Join(out, "\n")
}
