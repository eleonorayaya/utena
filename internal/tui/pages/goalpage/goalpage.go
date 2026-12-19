// Package goalpage is the page of one goal: its title, state, description and acceptance, then its tasks.
package goalpage

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/tui/common"
	"github.com/eleonorayaya/utena/internal/tui/components/field"
	"github.com/eleonorayaya/utena/internal/tui/components/form"
	"github.com/eleonorayaya/utena/internal/tui/components/graph"
	"github.com/eleonorayaya/utena/internal/tui/components/needsyou"
	"github.com/eleonorayaya/utena/internal/tui/components/row"
	"github.com/eleonorayaya/utena/internal/tui/components/scroll"
	"github.com/eleonorayaya/utena/internal/tui/dialogs/edit"
	"github.com/eleonorayaya/utena/internal/tui/dialogs/newagent"
	"github.com/eleonorayaya/utena/internal/tui/dialogs/newtask"
	"github.com/eleonorayaya/utena/internal/tui/keymap"
	"github.com/eleonorayaya/utena/internal/tui/layout"
	"github.com/eleonorayaya/utena/internal/tui/store/agents"
	"github.com/eleonorayaya/utena/internal/tui/store/artifacts"
	"github.com/eleonorayaya/utena/internal/tui/store/diff"
	"github.com/eleonorayaya/utena/internal/tui/store/work"
	"github.com/eleonorayaya/utena/internal/tui/theme"
)

// Page shows one goal and its tasks. It holds the goal's ID and the cursor, as a task ID.
type Page struct {
	keys   keys
	work   *work.Store
	art    *artifacts.Store
	agents *agents.Store
	theme  *theme.Theme
	id     string
	sel    string
	width  int
	host   string
	scroll scroll.Model
	cardAt int
	cardTo int
	form   *form.Model // the send-back reason of the selected task, while it is open
	asked  map[string]string
	counts map[ref][2]int
	full   bool            // the whole description shows, not its first lines
	open   map[string]bool // the folds of closed tasks that are expanded, by the ID of their first task
}

type ref struct {
	item, name string
	version    int
}

// New is the page of the goal with this ID; it reads w, art and a and draws with t. host is the host the new-agent form
// starts with.
func New(id string, w *work.Store, art *artifacts.Store, a *agents.Store, host string, t *theme.Theme) *Page {
	return &Page{keys: defaultKeys(), scroll: scroll.New(), id: id, work: w, art: art, agents: a, host: host, theme: t, asked: map[string]string{}, counts: map[ref][2]int{}, open: map[string]bool{}}
}

// listArtifacts asks for the artifacts of each task that has not been asked for since it last changed.
func (p *Page) listArtifacts() tea.Cmd {
	_, tasks, _ := p.goal()
	var cmds []tea.Cmd
	for _, t := range tasks {
		stamp := ""
		if t.UpdatedAt != nil {
			stamp = t.UpdatedAt.String()
		}
		if v, ok := p.asked[t.ID]; ok && v == stamp {
			continue
		}
		p.asked[t.ID] = stamp
		cmds = append(cmds, func() tea.Msg { return artifacts.ListMsg{Item: t.ID} })
	}
	return tea.Batch(cmds...)
}

// readDiffs asks for the body of the latest version of each diff artifact of the task; the store reads a version once.
func (p *Page) readDiffs(item string) tea.Cmd {
	var cmds []tea.Cmd
	for _, a := range p.art.Artifacts(item).Data {
		if diff.Is(a) {
			cmds = append(cmds, func() tea.Msg { return artifacts.ReadMsg{Item: item, Name: a.Name, Version: a.Version} })
		}
	}
	return tea.Batch(cmds...)
}

// diffSize is the lines added and removed in the latest diff of each repo of the task, summed. A version is counted
// once, when its body has been read; ok is false when no diff has been read.
func (p *Page) diffSize(item string) (added, removed int, ok bool) {
	for _, a := range p.art.Artifacts(item).Data {
		if !diff.Is(a) {
			continue
		}
		k := ref{item, a.Name, a.Version}
		n, seen := p.counts[k]
		if !seen {
			body := p.art.Body(item, a.Name, a.Version)
			if !body.Loaded || body.Err != nil {
				continue
			}
			for _, f := range diff.Parse(string(body.Data)) {
				x, y := f.Counts()
				n[0], n[1] = n[0]+x, n[1]+y
			}
			p.counts[k] = n
		}
		added, removed, ok = added+n[0], removed+n[1], true
	}
	return added, removed, ok
}

// Title is the goal's title, or its ID while the goal is not in the store.
func (p *Page) Title() string {
	if g, _, ok := p.goal(); ok && g.Title != "" {
		return g.Title
	}
	return p.id
}

func (p *Page) Keys() keymap.KeyMap {
	if p.form != nil {
		return p.form.Keys()
	}
	k := []key.Binding{p.keys.Down, p.keys.Up, p.keys.Open}
	if p.onFold() {
		k[2] = p.keys.Expand
	} else if p.onOpenRun() {
		k[2] = p.keys.Fold
	}
	if p.awaitingMe() {
		k = append(k, p.keys.Approve, p.keys.SendBack)
	}
	if b, u := p.neighbours(); b != "" || u != "" {
		k = append(k, p.keys.BlockedBy, p.keys.Unblocks)
	}
	k = append(k, p.keys.New, p.keys.Edit)
	if p.clamped() {
		k = append(k, p.keys.More)
	}
	if p.allDone() {
		k = append(k, p.keys.Done)
	}
	if p.canStartAgent() {
		k = append(k, p.keys.Agent)
	}
	k = append(k, p.scroll.Keys()...)
	k = append(k, p.keys.Back)
	return keymap.PageKeys{Short: k, Full: [][]key.Binding{k}}
}

// goal is the goal and its tasks, blockers first; ok is false when the store has no such goal.
func (p *Page) goal() (g api.WorkItem, tasks []api.WorkItem, ok bool) {
	g, ok = p.work.Item(p.id)
	for _, it := range p.work.Items() {
		if it.Parent == p.id {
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
// the first task; when the selected task is gone, the first task. On a fold of closed tasks it is the first of them.
func (p *Page) cursor(tasks []api.WorkItem) int {
	i := 0
	if p.sel == "" {
		i = max(slices.IndexFunc(tasks, func(t api.WorkItem) bool { return needsyou.Is(p.work, t.ID) }), 0)
	} else {
		i = max(slices.IndexFunc(tasks, func(t api.WorkItem) bool { return t.ID == p.sel }), 0)
	}
	lo, _ := p.span(tasks, i)
	return lo
}

// span is the first and last index of the tasks the cursor is on at index i: the closed tasks of a fold, or just i.
func (p *Page) span(tasks []api.WorkItem, i int) (lo, hi int) {
	for _, run := range graph.Folds(tasks, p.open) {
		if j := slices.Index(run, tasks[i].ID); j >= 0 {
			return i - j, i - j + len(run) - 1
		}
	}
	return i, i
}

// onFold reports whether the cursor is on a fold of closed tasks.
func (p *Page) onFold() bool {
	_, tasks, _ := p.goal()
	if len(tasks) == 0 {
		return false
	}
	lo, hi := p.span(tasks, p.cursor(tasks))
	return hi > lo
}

// onOpenRun reports whether the cursor is on the first task of a run of closed tasks that is expanded.
func (p *Page) onOpenRun() bool {
	_, tasks, _ := p.goal()
	if len(tasks) == 0 {
		return false
	}
	id := tasks[p.cursor(tasks)].ID
	return p.open[id] && slices.ContainsFunc(graph.Folds(tasks, nil), func(run []string) bool { return run[0] == id })
}

// canStartAgent is true for an open goal that is not assigned.
func (p *Page) canStartAgent() bool {
	g, _, ok := p.goal()
	return ok && g.Status != "closed" && g.Assignee == ""
}

// awaitingMe reports whether the selected task awaits the person's approval.
func (p *Page) awaitingMe() bool {
	_, tasks, _ := p.goal()
	if len(tasks) == 0 {
		return false
	}
	id := tasks[p.cursor(tasks)].ID
	return slices.ContainsFunc(work.AwaitingMyApproval(*p.work), func(it api.WorkItem) bool { return it.ID == id })
}

// neighbours are the IDs of the first task the selected one is blocked by and of the first it unblocks, in the order
// of the graph; empty when there is none. A task inside a fold is not one, and a fold has none.
func (p *Page) neighbours() (blockedBy, unblocks string) {
	_, tasks, _ := p.goal()
	if len(tasks) == 0 {
		return "", ""
	}
	i := p.cursor(tasks)
	if lo, hi := p.span(tasks, i); hi > lo {
		return "", ""
	}
	sel := tasks[i]
	for k, t := range tasks {
		if lo, hi := p.span(tasks, k); hi > lo {
			continue
		}
		if blockedBy == "" && slices.Contains(sel.After, t.ID) {
			blockedBy = t.ID
		}
		if unblocks == "" && slices.Contains(t.After, sel.ID) {
			unblocks = t.ID
		}
	}
	return blockedBy, unblocks
}

// Focused is true while the reason form is open.
func (p *Page) Focused() bool { return p.form.Focused() }
func (p *Page) Init() tea.Cmd { return p.listArtifacts() }

func (p *Page) Update(msg tea.Msg) (common.Page, tea.Cmd) {
	_, cmd := p.update(msg)
	p.layout()
	return p, cmd
}

func (p *Page) update(msg tea.Msg) (common.Page, tea.Cmd) {
	switch msg := msg.(type) {
	case work.Listed:
		return p, p.listArtifacts()
	case artifacts.Listed:
		return p, p.readDiffs(msg.Item)
	case common.BackMsg: // back from one of the tasks: its card is the selected one
		if _, tasks, _ := p.goal(); slices.ContainsFunc(tasks, func(t api.WorkItem) bool { return t.ID == msg.ID }) {
			p.sel = msg.ID
			p.scroll.Follow()
		}
	case work.Created:
		p.sel = msg.ID
		p.scroll.Follow()
	case work.Approved:
		if msg.Err == nil {
			p.sel = "" // the next task that needs the person
			p.scroll.Follow()
		}
	case form.Submitted:
		p.form = nil
		_, tasks, _ := p.goal()
		id := tasks[p.cursor(tasks)].ID
		return p, func() tea.Msg { return work.SendBackMsg{ID: id, Reason: strings.TrimSpace(msg.Values["reason"])} }
	case form.Cancelled:
		p.form = nil
	case tea.WindowSizeMsg:
		p.width = msg.Width
		p.scroll.Update(msg)
		if p.form != nil {
			return p, p.form.Update(msg)
		}
	case tea.KeyPressMsg:
		if p.form != nil { // with the form open every key goes to it
			return p, p.form.Update(msg)
		}
		if p.scroll.Update(msg) {
			return p, nil
		}
		if key.Matches(msg, p.keys.Approve) && p.awaitingMe() {
			_, tasks, _ := p.goal()
			id := tasks[p.cursor(tasks)].ID
			return p, func() tea.Msg { return work.ApproveMsg{ID: id} }
		}
		if key.Matches(msg, p.keys.SendBack) && p.awaitingMe() {
			_, tasks, _ := p.goal()
			p.form = form.New(nil, field.NewInput(p.theme, field.Options{Name: "reason", Label: "Send back " + tasks[p.cursor(tasks)].ID + " " + tasks[p.cursor(tasks)].Title + ": reason", Validate: func(s string) error {
				if strings.TrimSpace(s) == "" {
					return errors.New("a reason is needed")
				}
				return nil
			}})).WithLabels("Send back", "Cancel")
			p.scroll.Follow()
			return p, p.form.Update(tea.WindowSizeMsg{Width: p.width})
		}
		b, u := p.neighbours()
		if key.Matches(msg, p.keys.BlockedBy) && b != "" {
			p.sel = b
			return p, nil
		}
		if key.Matches(msg, p.keys.Unblocks) && u != "" {
			p.sel = u
			return p, nil
		}
		if key.Matches(msg, p.keys.New) {
			_, tasks, _ := p.goal()
			o := newtask.New(p.theme, p.id, slices.DeleteFunc(tasks, func(t api.WorkItem) bool { return t.Status == "closed" }))
			return p, func() tea.Msg { return common.ShowMsg{Overlay: o} }
		}
		if g, _, ok := p.goal(); ok && key.Matches(msg, p.keys.Edit) {
			o := edit.New(p.theme, g)
			return p, func() tea.Msg { return common.ShowMsg{Overlay: o} }
		}
		if key.Matches(msg, p.keys.More) && (p.full || p.clamped()) {
			p.full = !p.full
			return p, nil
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
		lo, hi := p.span(tasks, i)
		switch {
		case key.Matches(msg, p.keys.Down):
			j, _ := p.span(tasks, min(hi+1, len(tasks)-1))
			p.sel = tasks[j].ID
		case key.Matches(msg, p.keys.Up):
			j, _ := p.span(tasks, max(lo-1, 0))
			p.sel = tasks[j].ID
		case key.Matches(msg, p.keys.Open) && hi > lo:
			p.open[tasks[lo].ID] = true // the fold shows its tasks; the cursor stays on the first
		case key.Matches(msg, p.keys.Open) && p.onOpenRun():
			delete(p.open, tasks[i].ID) // the run folds again, the cursor stays on its first task
		case key.Matches(msg, p.keys.Open):
			id := tasks[i].ID
			return p, func() tea.Msg { return common.OpenMsg{Route: "task", ID: id} }
		}
	}
	return p, nil
}

// review opens the selected card into its acceptance and the action row while its task awaits the person; with the
// reason form open the row would offer keys that type into the field, so it goes.
func (p *Page) review(tasks []api.WorkItem) []graph.Option {
	if len(tasks) == 0 || p.form != nil || !p.awaitingMe() {
		return nil
	}
	t := tasks[p.cursor(tasks)]
	return []graph.Option{graph.Opened(graph.Review{ID: t.ID, Criteria: criteria(t.Acceptance), Approve: p.keys.Approve.Help().Key, SendBack: p.keys.SendBack.Help().Key, Opens: p.keys.Open.Help().Key})}
}

func (p *Page) View() string { return p.scroll.View() }

func (p *Page) layout() {
	body := p.body()
	_, tasks, _ := p.goal()
	sel := scroll.Selection{From: p.cardAt, To: p.cardTo}
	if len(tasks) > 0 {
		i := p.cursor(tasks)
		_, hi := p.span(tasks, i)
		sel.ID, sel.Last = tasks[i].ID, hi == len(tasks)-1
	}
	if p.form != nil {
		sel = scroll.Selection{ID: "form", From: p.cardAt, To: p.cardTo}
	}
	p.scroll.Layout(body, sel)
}

func (p *Page) body() string {
	p.cardAt, p.cardTo = 0, 0
	t := p.theme
	g, tasks, ok := p.goal()
	if !ok {
		return t.Fg(theme.RoleTextMuted).Render(layout.Fit("No goal "+p.id+".", p.width))
	}
	out := p.header(g, tasks)
	if p.allDone() {
		if layout.Narrow(p.width) {
			out = append(out, "", t.Fg(theme.RoleTextStrong).Render(fmt.Sprintf("All %d tasks done", len(tasks))),
				t.Filled(theme.RoleBrand, theme.RoleOnBrand).Render(" "+p.keys.Done.Help().Key+"  Mark goal done "),
				t.Fg(theme.RoleTextSecondary).Render(" "+p.keys.New.Help().Key+"  Add task"))
		} else {
			out = append(out, "", t.Fg(theme.RoleTextStrong).Render(fmt.Sprintf("All %d tasks done: d mark the goal done, t add a task", len(tasks))))
		}
	}
	var formAt, formTo int
	if p.form != nil {
		out = append(out, "")
		formAt = len(out) + 1
		out = append(out, p.form.View())
		formTo = formAt + strings.Count(p.form.View(), "\n")
	}
	out = append(out, "")
	if len(tasks) == 0 {
		out = append(out, t.Fg(theme.RoleTextMuted).Render("No tasks."))
	}
	if len(tasks) > 0 {
		drawn := graph.Draw(t, tasks, tasks[p.cursor(tasks)].ID, p.width, func(id string) bool { return needsyou.Is(p.work, id) }, func(id string) []string {
			var names []string
			for _, a := range p.art.Artifacts(id).Data {
				if !diff.Is(a) {
					names = append(names, a.Name)
				}
			}
			return names
		}, p.diffSize, append([]graph.Option{graph.Expanded(p.open)}, p.review(tasks)...)...)
		above := strings.Count(strings.Join(out, "\n"), "\n") + 1
		p.cardAt, p.cardTo = above, above
		first := true
		for i, l := range strings.Split(drawn, "\n") {
			if strings.HasPrefix(ansi.Strip(l), row.Mark) {
				if first {
					p.cardAt, first = above+i, false
				}
				p.cardTo = above + i
			}
		}
		out = append(out, drawn)
		out = append(out, p.acceptance(g, drawn)...)
	}
	if p.form != nil {
		p.cardAt, p.cardTo = formAt, formTo
	}
	return strings.Join(out, "\n")
}
