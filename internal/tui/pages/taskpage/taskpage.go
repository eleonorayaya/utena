// Package taskpage is the page of one task: its goal, then the task itself.
package taskpage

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
	"github.com/eleonorayaya/utena/internal/tui/keymap"
	"github.com/eleonorayaya/utena/internal/tui/layout"
	"github.com/eleonorayaya/utena/internal/tui/store/work"
	"github.com/eleonorayaya/utena/internal/tui/theme"
)

// Page shows one task.
type Page struct {
	keys  keys
	work  *work.Store
	theme *theme.Theme
	id    string
	width int
	form  *form.Model // the send-back reason, while it is open
}

// New is the page of the task with this ID; it reads w and draws with t.
func New(id string, w *work.Store, t *theme.Theme) *Page {
	return &Page{keys: defaultKeys(), id: id, work: w, theme: t}
}

func (p *Page) Title() string { return "Task " + p.id }

func (p *Page) Keys() keymap.KeyMap {
	if p.form != nil {
		return p.form.Keys()
	}
	k := []key.Binding{p.keys.Back}
	if p.awaitingMe() {
		k = []key.Binding{p.keys.Approve, p.keys.SendBack, p.keys.Back}
	}
	return keymap.PageKeys{Short: k, Full: [][]key.Binding{k}}
}

// Focused is true while the reason form is open.
func (p *Page) Focused() bool { return p.form.Focused() }

func (p *Page) Update(msg tea.Msg) (common.Page, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		p.width = msg.Width
		if p.form != nil {
			return p, p.form.Update(msg)
		}
		return p, nil
	case form.Submitted:
		p.form = nil
		return p, func() tea.Msg { return work.SendBackMsg{ID: p.id, Reason: strings.TrimSpace(msg.Values["reason"])} }
	case form.Cancelled:
		p.form = nil
		return p, nil
	}
	if p.form != nil {
		return p, p.form.Update(msg)
	}
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		switch {
		case key.Matches(msg, p.keys.Back):
			return p, func() tea.Msg { return common.PopMsg{} }
		case key.Matches(msg, p.keys.Approve):
			if p.awaitingMe() {
				return p, func() tea.Msg { return work.ApproveMsg{ID: p.id} }
			}
		case key.Matches(msg, p.keys.SendBack):
			if p.awaitingMe() {
				p.form = form.New(nil, field.NewInput(p.theme, field.Options{Name: "reason", Label: "Send back: reason", Validate: func(s string) error {
					if strings.TrimSpace(s) == "" {
						return errors.New("a reason is needed")
					}
					return nil
				}}))
				return p, p.form.Update(tea.WindowSizeMsg{Width: p.width})
			}
		}
	}
	return p, nil
}

func (p *Page) awaitingMe() bool {
	return slices.ContainsFunc(work.AwaitingMyApproval(*p.work), func(it api.WorkItem) bool { return it.ID == p.id })
}

func (p *Page) View() string {
	t := p.theme
	muted := t.Fg(theme.RoleTextMuted)
	var task, goal api.WorkItem
	var found bool
	items := p.work.Items()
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
	if p.form != nil {
		out = append(out, "", p.form.View())
	}
	return strings.Join(out, "\n")
}
