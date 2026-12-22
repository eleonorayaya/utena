// Package goalspage is the page of every goal: its state and how many of its tasks are closed. Closed goals show
// on a key, in a section of their own.
package goalspage

import (
	"fmt"
	"slices"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/tui/common"
	"github.com/eleonorayaya/utena/internal/tui/components/needsyou"
	"github.com/eleonorayaya/utena/internal/tui/components/row"
	"github.com/eleonorayaya/utena/internal/tui/components/status"
	"github.com/eleonorayaya/utena/internal/tui/dialogs/newagent"
	"github.com/eleonorayaya/utena/internal/tui/keymap"
	"github.com/eleonorayaya/utena/internal/tui/layout"
	"github.com/eleonorayaya/utena/internal/tui/store/work"
	"github.com/eleonorayaya/utena/internal/tui/theme"
)

// Page lists the goals. It holds the cursor, as a goal ID, and whether closed goals show.
type Page struct {
	keys   keys
	work   *work.Store
	theme  *theme.Theme
	host   string
	sel    string
	closed bool
	done   string // the last goal closed from here or its page; the list may still show it open
	width  int
	height int
}

// New is the page of the goals in w, drawn with t. host is the host the new-agent form starts with.
func New(w *work.Store, host string, t *theme.Theme) *Page {
	return &Page{keys: defaultKeys(), work: w, host: host, theme: t}
}

func (p *Page) Title() string { return "Goals" }

func (p *Page) Keys() keymap.KeyMap {
	closed := p.keys.Closed
	if p.closed {
		closed.SetHelp("c", "hide closed")
	}
	k := []key.Binding{p.keys.Down, p.keys.Up, p.keys.Open}
	if goals := p.goals(); len(goals) > 0 {
		g := goals[p.cursor(goals)]
		if canStartAgent(g) {
			k = append(k, p.keys.Agent)
		}
		if canClose(g) {
			k = append(k, p.keys.Close)
		}
	}
	k = append(k, closed, p.keys.Back)
	return keymap.PageKeys{Short: k, Full: [][]key.Binding{k}}
}

func (p *Page) Init() tea.Cmd { return nil }

func (p *Page) Focused() bool { return false }

// goals are the goals to list, each group in the order of the work list: the open ones, then the closed ones when
// asked for.
func (p *Page) goals() []api.WorkItem {
	var open, closed []api.WorkItem
	for _, it := range p.work.Items() {
		switch {
		case it.Type != "goal":
		case it.Status != "closed":
			open = append(open, it)
		case p.closed:
			closed = append(closed, it)
		}
	}
	return append(open, closed...)
}

// cursor is the index of the selected goal; the first when it is gone.
func (p *Page) cursor(goals []api.WorkItem) int {
	return max(slices.IndexFunc(goals, func(g api.WorkItem) bool { return g.ID == p.sel }), 0)
}

// canStartAgent is true for an open goal that is not assigned, as on the goal's own page.
func canStartAgent(g api.WorkItem) bool { return g.Status != "closed" && g.Assignee == "" }

// canClose is true for an open goal whose tasks are all closed, as on the goal's own page.
func canClose(g api.WorkItem) bool { return g.Status != "closed" && g.TasksClosed }

// closing reports whether a goal is being closed: an action on one is in flight, or the list has not been read again
// since one closed. A second press meant for that goal would act on the one the cursor went to.
func (p *Page) closing() bool {
	return slices.ContainsFunc(p.work.Items(), func(it api.WorkItem) bool {
		return it.Type == "goal" && (p.work.InFlight(it.ID) || it.ID == p.done && it.Status != "closed")
	})
}

func (p *Page) Update(msg tea.Msg) (common.Page, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		p.width, p.height = msg.Width, msg.Height
	case work.Completed:
		// The closed goal leaves the list when it is read again: the cursor goes to its neighbour, not to the top.
		if msg.Err != nil {
			return p, nil
		}
		p.done = msg.ID
		goals := p.goals()
		if i := p.cursor(goals); len(goals) > 1 && goals[i].ID == msg.ID {
			if i++; i == len(goals) {
				i -= 2
			}
			p.sel = goals[i].ID
		}
	case tea.KeyPressMsg:
		goals := p.goals()
		i := p.cursor(goals)
		switch {
		case key.Matches(msg, p.keys.Back):
			return p, func() tea.Msg { return common.PopMsg{} }
		case key.Matches(msg, p.keys.Closed):
			p.closed = !p.closed
			return p, nil
		case len(goals) == 0:
			return p, nil
		case key.Matches(msg, p.keys.Down):
			p.sel = goals[min(i+1, len(goals)-1)].ID
		case key.Matches(msg, p.keys.Up):
			p.sel = goals[max(i-1, 0)].ID
		case key.Matches(msg, p.keys.Open):
			return p, func() tea.Msg { return common.OpenMsg{Route: "goal", ID: goals[i].ID} }
		case key.Matches(msg, p.keys.Agent) && canStartAgent(goals[i]) && !p.closing():
			o := newagent.New(p.theme, goals[i].ID, p.host)
			return p, func() tea.Msg { return common.ShowMsg{Overlay: o} }
		case key.Matches(msg, p.keys.Close) && canClose(goals[i]) && !p.closing():
			return p, func() tea.Msg { return work.DoneMsg{ID: goals[i].ID} }
		}
	}
	return p, nil
}

func (p *Page) View() string {
	t := p.theme
	muted := t.Fg(theme.RoleTextMuted)
	if !p.work.Loaded() {
		return muted.Render("Loading…")
	}
	lines := []string{row.Section(t, p.Title()), "", ""}
	goals := p.goals()
	if len(goals) == 0 {
		return strings.Join(append(lines, muted.Render("No goals.")), "\n")
	}
	cur, at := p.cursor(goals), 0
	for i, g := range goals {
		if i > 0 {
			lines = append(lines, "")
		}
		if g.Status == "closed" && (i == 0 || goals[i-1].Status != "closed") {
			if i > 0 {
				lines = append(lines, "")
			}
			lines = append(lines, row.Section(t, "Closed"), "")
		}
		if i == cur {
			at = len(lines)
		}
		lines = append(lines, p.row(g, i == cur))
	}
	// The selected goal is the last one that fits: take the lines above it while they fit the height.
	first := max(at+1-max(p.height, 1), 0)
	return strings.Join(lines[first:], "\n")
}

func (p *Page) row(g api.WorkItem, sel bool) string {
	t := p.theme
	var closed, total int
	var running bool
	for _, it := range p.work.Items() {
		if it.Parent == g.ID {
			total++
			if it.Status == "closed" {
				closed++
			}
			running = running || it.Status == "in_progress" && !it.Done
		}
	}
	kind, role := status.Of(*p.work, g), theme.RoleText
	switch {
	case kind == status.Done:
	case needsyou.Is(p.work, g.ID):
		kind = status.Needs
	case g.Status == "paused":
		kind, role = status.Paused, theme.RoleTextFaint
	case kind == status.Open && running:
		kind = status.Progress
	}
	right := t.Fg(theme.RoleTextMuted).Render(fmt.Sprintf("%d of %d", closed, total))
	left := row.Bar(t, sel) + kind.Glyph(t) + " " + row.Title(t, sel, role).Render(g.Title)
	return layout.Spread(left, right, p.width)
}
