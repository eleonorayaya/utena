// Package today is the page the TUI starts on: what needs the person, the goals in progress, and the other open
// goals with their tasks.
package today

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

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
	"github.com/eleonorayaya/utena/internal/tui/components/status"
	"github.com/eleonorayaya/utena/internal/tui/dialogs/dialog"
	"github.com/eleonorayaya/utena/internal/tui/dialogs/newagent"
	"github.com/eleonorayaya/utena/internal/tui/dialogs/newgoal"
	"github.com/eleonorayaya/utena/internal/tui/format"
	"github.com/eleonorayaya/utena/internal/tui/keymap"
	"github.com/eleonorayaya/utena/internal/tui/layout"
	"github.com/eleonorayaya/utena/internal/tui/store/agents"
	"github.com/eleonorayaya/utena/internal/tui/store/projects"
	"github.com/eleonorayaya/utena/internal/tui/store/work"
	"github.com/eleonorayaya/utena/internal/tui/theme"
)

// Page is the Today page. It holds the cursor, as an item ID.
type Page struct {
	keys     keys
	work     *work.Store
	agents   *agents.Store
	projects *projects.Store
	theme    *theme.Theme
	host     string // the host the new-agent form starts on
	start    bool   // the goal being created gets an agent once it is made
	sel      string
	known    map[string]bool // the ids that needed me at the last read
	fresh    map[string]bool // those that arrived since, until selected
	marked   map[string]bool // the tasks marked for one action
	width    int
	height   int
}

// New is the Today page; it reads the stores and draws with t. host is the host the new-agent form starts on.
func New(w *work.Store, a *agents.Store, ps *projects.Store, host string, t *theme.Theme) *Page {
	return &Page{keys: defaultKeys(), work: w, agents: a, projects: ps, host: host, theme: t}
}

func (p *Page) Title() string { return "Today" }

// Keys: the key bar shows only the mark keys while rows are marked; ? shows every page key with them added.
func (p *Page) Keys() keymap.KeyMap {
	short := []key.Binding{p.keys.Down, p.keys.Up, p.keys.Open, p.keys.Next, p.keys.NewGoal, p.keys.Mark}
	full := short
	if p.ParentID() != "" {
		short = append(short, p.keys.Goal)
		full = short
	}
	if layout.Narrow(p.width) { // a phone has room for three keys
		open, next := p.keys.Open, p.keys.Next
		open.SetHelp("o", "open")
		next.SetHelp("n", "next")
		short = []key.Binding{next, open, p.keys.Approve}
		full = []key.Binding{p.keys.Down, p.keys.Up, open, p.keys.Next, p.keys.Approve, p.keys.NewGoal, p.keys.Mark}
	}
	n := len(p.marked)
	if n == 0 {
		return keymap.PageKeys{Short: short, Full: [][]key.Binding{full}}
	}
	approve, sendBack := p.keys.Approve, p.keys.SendBack
	approve.SetHelp("a", fmt.Sprintf("approve (%d marked)", n))
	sendBack.SetHelp("s", "send back")
	marks := []key.Binding{p.keys.Mark, approve, sendBack, p.keys.Clear}
	rest := slices.DeleteFunc(slices.Clone(full), func(b key.Binding) bool { return b.Help().Key == "a" })
	return keymap.PageKeys{Short: marks, Full: [][]key.Binding{slices.Concat(rest, marks[1:])}}
}

func (p *Page) Focused() bool { return false }

// Init asks for the projects the new-goal dialog offers.
func (p *Page) Init() tea.Cmd { return func() tea.Msg { return projects.ListMsg{} } }

// block is a header or one selectable item; draw gives its lines.
type block struct {
	id   string // empty for a header
	item api.WorkItem
	draw func(selected bool) []string
}

// blocks are the three sections: what needs the person, the goals in progress, and the other open goals with their tasks.
func (p *Page) blocks() (needs []block, all []block) {
	t := p.theme
	kids := map[string][]api.WorkItem{}
	for _, it := range p.work.Items() {
		kids[it.Parent] = append(kids[it.Parent], it)
	}
	goalTitle := func(id string) string { g, _ := p.work.Item(id); return g.Title }
	waiting := map[string]bool{}
	for _, it := range work.NeedsMe(*p.work) {
		waiting[it.ID] = true
		needs = append(needs, block{id: it.ID, item: it, draw: func(sel bool) []string { return p.needsRow(it, goalTitle(it.Parent), len(kids[it.ID]), sel) }})
	}
	var progress, rest []block
	for _, g := range p.work.Items() {
		if g.Type != "goal" || g.Status == "closed" || waiting[g.ID] {
			continue
		}
		if _, running := inProgress(kids[g.ID]); g.Status != "paused" && (g.Status == "in_progress" || running) {
			progress = append(progress, block{id: g.ID, item: g, draw: func(sel bool) []string { return p.progressRow(g, kids[g.ID], sel) }})
			continue
		}
		// A blank line sets one goal, with its tasks, apart from the one before it.
		gap := len(rest) > 0
		rest = append(rest, block{id: g.ID, item: g, draw: func(sel bool) []string {
			if gap {
				return []string{"", p.restRow(g, "", p.count(kids[g.ID]), sel)}
			}
			return []string{p.restRow(g, "", p.count(kids[g.ID]), sel)}
		}})
		for _, task := range graph.Order(kids[g.ID]) {
			if task.Status != "closed" && !waiting[task.ID] {
				rest = append(rest, block{id: task.ID, item: task, draw: func(sel bool) []string { return []string{p.restRow(task, "  ", "", sel)} }})
			}
		}
	}
	for _, s := range []struct {
		name string
		bs   []block
	}{{"Needs you", needs}, {"In progress", progress}, {"Open goals", rest}} {
		if len(s.bs) > 0 {
			// Two blank lines set a section apart, the first one too. The rows above a later section end in one.
			head, lead := row.Section(t, s.name), []string{"", ""}
			if len(all) > 0 {
				lead = []string{""}
			}
			all = append(all, block{draw: func(bool) []string { return append(slices.Clone(lead), head, "") }})
			all = append(all, s.bs...)
		}
	}
	return needs, all
}

// inProgress is the first task of the list that an agent is working on: in progress and not done.
func inProgress(tasks []api.WorkItem) (api.WorkItem, bool) {
	i := slices.IndexFunc(tasks, func(it api.WorkItem) bool { return it.Type != "goal" && it.Status == "in_progress" && !it.Done })
	if i < 0 {
		return api.WorkItem{}, false
	}
	return tasks[i], true
}

// ageGap is the cells kept between a title and the age or count at the right of its row.
const ageGap = 2

// spread puts right at the end of a row, with ageGap cells before it: the left cuts to an ellipsis to keep them.
func (p *Page) spread(left, right string) string {
	if right == "" {
		return layout.Fit(left, p.width)
	}
	return layout.Spread(layout.Fit(left, p.width-ansi.StringWidth(right)-ageGap), right, p.width)
}

func age(it api.WorkItem) string {
	if it.UpdatedAt == nil {
		return ""
	}
	return format.Age(time.Since(*it.UpdatedAt))
}

func (p *Page) needsRow(it api.WorkItem, goal string, tasks int, sel bool) []string {
	t := p.theme
	title := row.Title(t, sel, theme.RoleTextStrong)
	bar := row.Bar(t, sel)
	if p.marked[it.ID] {
		bar = row.Marked(t)
	}
	right := t.Fg(theme.RoleTextMuted).Render(age(it))
	if p.fresh[it.ID] {
		right = strings.TrimSpace(t.Fg(theme.RoleNew).Render("new") + "  " + right)
	}
	lead := bar + status.Needs.Glyph(t) + " "
	left := lead + row.WithID(t, title.Render(it.Title), it.ID, p.width-ansi.StringWidth(lead)-ansi.StringWidth(right)-ageGap)
	note := doneNote(work.DoneReason(it))
	if it.Type == "goal" {
		goal, note = "", fmt.Sprintf("All %d tasks done · add tasks or mark the goal done", tasks)
	}
	// The goal title follows the title when both fit, else it takes a line of its own, so a narrow screen shows it.
	// On a phone it always takes its own line, and the note wraps under it.
	narrow := layout.Narrow(p.width)
	var lines []string
	if goal != "" && !narrow {
		beside := left + "   " + t.Fg(theme.RoleTextMuted).Render(goal)
		if ansi.StringWidth(beside)+ageGap+ansi.StringWidth(right) <= p.width {
			left = beside
			goal = ""
		}
	}
	lines = append(lines, p.spread(left, right))
	if goal != "" {
		lines = append(lines, layout.Fit("    "+t.Fg(theme.RoleTextMuted).Render(goal), p.width))
	}
	if narrow {
		for _, l := range strings.Split(ansi.Wrap(note, p.width-6, ""), "\n") {
			if l != "" {
				lines = append(lines, "      "+t.Fg(theme.RoleTextSecondary).Render(l))
			}
		}
		return append(lines, "")
	}
	if note != "" {
		lines = append(lines, layout.Fit("    "+t.Fg(theme.RoleTextSecondary).Render(note), p.width))
	}
	return append(lines, "")
}

// doneNote is a "Done by ws.name: text" note as its text: the agent's name takes the room the text needs.
func doneNote(s string) string {
	if _, text, ok := strings.Cut(s, ": "); ok && strings.HasPrefix(s, "Done by ") {
		return text
	}
	return s
}

// count is how many of a goal's tasks are closed, as the right of its row.
func (p *Page) count(tasks []api.WorkItem) string {
	closed := 0
	for _, k := range tasks {
		if k.Status == "closed" {
			closed++
		}
	}
	return p.theme.Fg(theme.RoleTextMuted).Render(fmt.Sprintf("%d of %d", closed, len(tasks)))
}

func (p *Page) progressRow(g api.WorkItem, tasks []api.WorkItem, sel bool) []string {
	t := p.theme
	title := row.Title(t, sel, theme.RoleText)
	left := row.Bar(t, sel) + status.Progress.Glyph(t) + " " + title.Render(g.Title)
	lines := []string{p.spread(left, p.count(tasks))}
	if task, ok := inProgress(tasks); ok {
		line := "on " + task.Title
		if task.Assignee != "" {
			line = task.Assignee + " " + line
		}
		if a := age(task); a != "" {
			line += " · " + a
		}
		glyph := "  "
		if slices.ContainsFunc(agents.Blocked(*p.agents), func(a agents.Agent) bool { return a.Workspace+"."+a.Name == task.Assignee }) {
			glyph = status.Blocked.Glyph(t) + " "
		}
		lines = append(lines, layout.Fit("  "+glyph+t.Fg(theme.RoleTextMuted).Render(line), p.width))
	}
	return append(lines, "")
}

func (p *Page) restRow(it api.WorkItem, indent, right string, sel bool) string {
	t := p.theme
	kind, text, role := status.Of(*p.work, it), it.Title, theme.RoleText
	switch {
	case it.Status == "paused":
		kind, text, role = status.Paused, text+" · paused", theme.RoleTextFaint
	case indent != "":
		role = theme.RoleTextSecondary
	}
	if it.Type == "goal" && needsyou.Is(p.work, it.ID) {
		kind = status.Needs
	}
	return p.spread(row.Bar(t, sel)+indent+kind.Glyph(t)+" "+row.Title(t, sel, role).Render(text), right)
}

// cursor is the index of the selected item in ids; the first when the selected item is gone.
func (p *Page) cursor(ids []string) int { return max(slices.Index(ids, p.sel), 0) }

func ids(bs []block) []string {
	var out []string
	for _, b := range bs {
		if b.id != "" {
			out = append(out, b.id)
		}
	}
	return out
}

// sendBackMarked is what the reason dialog sends: the reason to send every marked task back with.
type sendBackMarked struct{ reason string }

// each is a command that sends one request per marked task, and clears the marks.
func (p *Page) each(request func(id string) tea.Msg) tea.Cmd {
	var cmds []tea.Cmd
	for _, id := range ids(p.markedItems()) {
		cmds = append(cmds, func() tea.Msg { return request(id) })
	}
	p.marked = nil
	return tea.Batch(cmds...)
}

// markedItems are the tasks that are marked and still await the person, in the order of the list.
func (p *Page) markedItems() []block {
	needs, _ := p.blocks()
	return slices.DeleteFunc(needs, func(b block) bool { return !p.marked[b.id] })
}

func (p *Page) sendBackDialog() common.Overlay {
	reason := field.NewInput(p.theme, field.Options{Name: "reason", Label: "Reason", Validate: func(s string) error {
		if strings.TrimSpace(s) == "" {
			return errors.New("a reason is needed")
		}
		return nil
	}})
	f := form.New("send back", reason).WithLabels("Send back", "Cancel")
	return dialog.New(fmt.Sprintf("Send back %d tasks", len(p.marked)), f, func(v map[string]string) tea.Msg {
		return sendBackMarked{reason: strings.TrimSpace(v["reason"])}
	})
}

func (p *Page) Update(msg tea.Msg) (common.Page, tea.Cmd) {
	switch msg := msg.(type) {
	case sendBackMarked:
		return p, p.each(func(id string) tea.Msg { return work.SendBackMsg{ID: id, Reason: msg.reason} })
	case tea.WindowSizeMsg:
		p.width, p.height = msg.Width, msg.Height
	case newgoal.Submitted:
		p.start = msg.Start
		return p, func() tea.Msg { return work.CreateMsg{Req: msg.Req} }
	case work.Created:
		p.sel = msg.ID
		if p.start {
			p.start = false
			o := newagent.New(p.theme, msg.ID, p.host)
			return p, func() tea.Msg { return common.ShowMsg{Overlay: o} }
		}
	case work.Listed:
		if msg.Err == nil {
			_, all := p.blocks()
			if list := ids(all); len(list) > 0 {
				p.sel = list[p.cursor(list)] // stays on its item when others sort before it
			}
			p.arrived()
			for id := range p.marked {
				if !slices.ContainsFunc(work.AwaitingMyApproval(*p.work), func(it api.WorkItem) bool { return it.ID == id }) {
					delete(p.marked, id)
				}
			}
		}
	case tea.KeyPressMsg:
		needs, all := p.blocks()
		list := ids(all)
		if key.Matches(msg, p.keys.NewGoal) {
			project := ""
			if len(list) > 0 {
				if cur := p.current(all, list); len(cur.Projects) > 0 {
					project = cur.Projects[0]
				}
			}
			d := newgoal.New(p.theme, p.projects.Names(), project)
			return p, func() tea.Msg { return common.ShowMsg{Overlay: d} }
		}
		if len(list) == 0 {
			return p, nil
		}
		i := p.cursor(list)
		switch {
		case key.Matches(msg, p.keys.Mark):
			if it := p.current(all, list); slices.ContainsFunc(needs, func(b block) bool { return b.id == it.ID }) && it.Type != "goal" {
				if p.marked == nil {
					p.marked = map[string]bool{}
				}
				if p.marked[it.ID] {
					delete(p.marked, it.ID)
				} else {
					p.marked[it.ID] = true
				}
			}
		case key.Matches(msg, p.keys.Clear):
			p.marked = nil
		case key.Matches(msg, p.keys.Approve) && len(p.marked) > 0:
			return p, p.each(func(id string) tea.Msg { return work.ApproveMsg{ID: id} })
		case key.Matches(msg, p.keys.Approve) && layout.Narrow(p.width): // only the phone key bar shows it
			if it := p.current(all, list); it.Type != "goal" && slices.ContainsFunc(needs, func(b block) bool { return b.id == it.ID }) {
				return p, func() tea.Msg { return work.ApproveMsg{ID: it.ID} }
			}
		case key.Matches(msg, p.keys.SendBack) && len(p.marked) > 0:
			d := p.sendBackDialog()
			return p, func() tea.Msg { return common.ShowMsg{Overlay: d} }
		case key.Matches(msg, p.keys.Down):
			p.selectID(list[min(i+1, len(list)-1)])
		case key.Matches(msg, p.keys.Up):
			p.selectID(list[max(i-1, 0)])
		case key.Matches(msg, p.keys.Next):
			if n := ids(needs); len(n) > 0 {
				p.selectID(n[(slices.Index(n, list[i])+1)%len(n)])
				it := p.current(all, list)
				return p, func() tea.Msg { return common.OpenMsg{Route: it.Type, ID: it.ID} }
			}
		case key.Matches(msg, p.keys.Goal):
			if g := p.current(all, list).Parent; g != "" {
				return p, common.OpenGoal(g)
			}
		case key.Matches(msg, p.keys.Open):
			it := p.current(all, list)
			return p, func() tea.Msg { return common.OpenMsg{Route: it.Type, ID: it.ID} }
		}
	}
	return p, nil
}

// ParentID is the goal of the selected item when it is a task, else nothing.
func (p *Page) ParentID() string {
	_, all := p.blocks()
	if list := ids(all); len(list) > 0 {
		return p.current(all, list).Parent
	}
	return ""
}

func (p *Page) selectID(id string) {
	p.sel = id
	delete(p.fresh, id)
}

// arrived marks what needs me now and did not at the last read; the first read marks nothing. A mark stays until
// the item is selected.
func (p *Page) arrived() {
	needs, _ := p.blocks()
	first := p.known == nil
	here, fresh := map[string]bool{}, map[string]bool{}
	for _, id := range ids(needs) {
		here[id] = true
		if !first && !p.known[id] || p.fresh[id] {
			fresh[id] = true
		}
	}
	p.known, p.fresh = here, fresh
}

func (p *Page) current(all []block, list []string) api.WorkItem {
	return all[slices.IndexFunc(all, func(b block) bool { return b.id == list[p.cursor(list)] })].item
}

func (p *Page) View() string {
	t := p.theme
	if !p.work.Loaded() {
		if p.work.Fetch().Err() == nil {
			return t.Fg(theme.RoleTextMuted).Render("Loading…")
		}
		return ""
	}
	_, all := p.blocks()
	list := ids(all)
	if len(list) == 0 {
		return t.Fg(theme.RoleTextMuted).Render("No open goals.")
	}
	cur := list[p.cursor(list)]
	lines := make([][]string, len(all))
	sel := 0
	for i, b := range all {
		lines[i] = b.draw(b.id == cur)
		if b.id == cur {
			sel = i
		}
	}
	// The selected item is the last one that fits: take the blocks above it while they fit the height.
	first, used := sel, len(lines[sel])
	for first > 0 && used+len(lines[first-1]) <= p.height {
		first--
		used += len(lines[first])
	}
	var out []string
	for _, l := range lines[first:] {
		out = append(out, l...)
	}
	return strings.Join(out, "\n")
}
