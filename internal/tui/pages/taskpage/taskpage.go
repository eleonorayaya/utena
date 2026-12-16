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
	// reason is what is typed for a send back; sending is true while the field is open.
	reason  string
	sending bool
}

// New is the page of the task with this ID.
func New(id string) *Page { return &Page{keys: defaultKeys(), id: id} }

func (p *Page) Title() string { return "Task " + p.id }

// Capturing is true while the reason is being typed, so q and ? reach the field.
func (p *Page) Capturing() bool { return p.sending }

func (p *Page) Keys(c common.Context) keymap.KeyMap {
	k := []key.Binding{p.keys.Back}
	switch {
	case p.sending:
		k = []key.Binding{p.keys.Send, p.keys.Cancel}
	case p.awaitingMe(c):
		k = []key.Binding{p.keys.Approve, p.keys.SendBack, p.keys.Back}
	}
	return keymap.PageKeys{Short: k, Full: [][]key.Binding{k}}
}

func (p *Page) Update(msg tea.Msg, c common.Context) (common.Page, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		p.width = msg.Width
	case tea.KeyPressMsg:
		if p.sending {
			return p, p.typeReason(msg)
		}
		switch {
		case key.Matches(msg, p.keys.Back):
			return p, func() tea.Msg { return common.PopMsg{} }
		case key.Matches(msg, p.keys.Approve):
			if p.awaitingMe(c) {
				return p, func() tea.Msg { return work.ApproveMsg{ID: p.id} }
			}
		case key.Matches(msg, p.keys.SendBack):
			p.sending = p.awaitingMe(c)
		}
	}
	return p, nil
}

func (p *Page) awaitingMe(c common.Context) bool {
	return slices.ContainsFunc(work.AwaitingMyApproval(c.Work), func(it api.WorkItem) bool { return it.ID == p.id })
}

// typeReason takes a key for the reason field: enter sends a non-empty reason, esc closes the field.
func (p *Page) typeReason(msg tea.KeyPressMsg) tea.Cmd {
	switch {
	case key.Matches(msg, p.keys.Cancel):
		p.sending, p.reason = false, ""
	case key.Matches(msg, p.keys.Send):
		reason := strings.TrimSpace(p.reason)
		if reason == "" {
			return nil
		}
		p.sending, p.reason = false, ""
		return func() tea.Msg { return work.SendBackMsg{ID: p.id, Reason: reason} }
	case msg.Code == tea.KeyBackspace:
		if r := []rune(p.reason); len(r) > 0 {
			p.reason = string(r[:len(r)-1])
		}
	default:
		p.reason += msg.Text
	}
	return nil
}

func (p *Page) View(c common.Context) string {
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
	if p.sending {
		out = append(out, "", layout.Fit("Send back: "+p.reason+"▌", p.width))
	}
	return strings.Join(out, "\n")
}
