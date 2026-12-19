// Package taskpage is the page of one task: its goal, then the task itself.
package taskpage

import (
	"errors"
	"fmt"
	"regexp"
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
	"github.com/eleonorayaya/utena/internal/tui/components/scroll"
	"github.com/eleonorayaya/utena/internal/tui/components/status"
	"github.com/eleonorayaya/utena/internal/tui/dialogs/edit"
	"github.com/eleonorayaya/utena/internal/tui/keymap"
	"github.com/eleonorayaya/utena/internal/tui/layout"
	"github.com/eleonorayaya/utena/internal/tui/pages/diffpage"
	"github.com/eleonorayaya/utena/internal/tui/pages/readerpage"
	"github.com/eleonorayaya/utena/internal/tui/store/artifacts"
	"github.com/eleonorayaya/utena/internal/tui/store/comments"
	"github.com/eleonorayaya/utena/internal/tui/store/diff"
	"github.com/eleonorayaya/utena/internal/tui/store/work"
	"github.com/eleonorayaya/utena/internal/tui/theme"
)

// Page shows one task.
type Page struct {
	keys         keys
	work         *work.Store
	art          *artifacts.Store
	cmts         *comments.Store
	diff         *diff.Store
	theme        *theme.Theme
	id           string
	width        int
	height       int
	sel          int          // the selected attachment
	form         *form.Model  // the send-back reason, while it is open
	scroll       scroll.Model // the whole page, so the frame never cuts it
	selAt, selTo int          // the lines of the selected row, or of the open form
	notesOpen    bool         // every note of the activity in full, not clamped
}

// New is the page of the task with this ID; it reads w and a, hands c to the readers it opens and d to the diff, and draws with t.
func New(id string, w *work.Store, a *artifacts.Store, c *comments.Store, d *diff.Store, t *theme.Theme) *Page {
	return &Page{keys: defaultKeys(), scroll: scroll.New(), id: id, work: w, art: a, cmts: c, diff: d, theme: t}
}

// Title is the breadcrumb "Goal title › Task title"; the task's title alone when it has no goal in the store, and
// its ID while the task is not in the store.
func (p *Page) Title() string {
	items := p.work.Items()
	find := func(id string) (api.WorkItem, bool) {
		i := slices.IndexFunc(items, func(it api.WorkItem) bool { return it.ID == id })
		if i < 0 || items[i].Title == "" {
			return api.WorkItem{}, false
		}
		return items[i], true
	}
	task, ok := find(p.id)
	if !ok {
		return p.id
	}
	if goal, ok := find(task.Parent); ok {
		return goal.Title + " › " + task.Title
	}
	return task.Title
}

func (p *Page) Keys() keymap.KeyMap {
	if p.form != nil {
		return p.form.Keys()
	}
	k := []key.Binding{p.keys.Edit, p.keys.Back}
	if p.awaitingMe() {
		k = []key.Binding{p.keys.Approve, p.keys.SendBack, p.keys.Edit, p.keys.Back}
	}
	if p.ParentID() != "" {
		k = append([]key.Binding{p.keys.Goal}, k...)
	}
	if p.hasDiff() {
		k = append([]key.Binding{p.keys.Diff}, k...)
	}
	if p.next(true) != "" {
		k = append([]key.Binding{p.keys.Blocker}, k...)
	}
	if p.next(false) != "" {
		k = append([]key.Binding{p.keys.Unblocks}, k...)
	}
	if p.notesOpen || p.longNotes() {
		k = append([]key.Binding{p.keys.Notes}, k...)
	}
	if p.rows() > 0 {
		k = append([]key.Binding{p.keys.Open, p.keys.Down, p.keys.Up}, k...)
	}
	k = append(k, p.scroll.Keys()...)
	return keymap.PageKeys{Short: k, Full: [][]key.Binding{k}}
}

// Init asks for the task's attachments.
func (p *Page) Init() tea.Cmd { return func() tea.Msg { return artifacts.ListMsg{Item: p.id} } }

// Focused is true while the reason form is open.
func (p *Page) Focused() bool { return p.form.Focused() }

func (p *Page) Update(msg tea.Msg) (common.Page, tea.Cmd) {
	cmd := p.update(msg)
	p.layout()
	return p, cmd
}

func (p *Page) update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		p.width, p.height = msg.Width, msg.Height
		p.scroll.Update(msg)
		if p.form != nil {
			return p.form.Update(msg)
		}
		return nil
	case artifacts.Listed:
		if msg.Item == p.id && p.hasDiff() {
			return func() tea.Msg { return diff.FetchMsg{Item: p.id} }
		}
		return nil
	case form.Submitted:
		p.form = nil
		return func() tea.Msg { return work.SendBackMsg{ID: p.id, Reason: strings.TrimSpace(msg.Values["reason"])} }
	case work.Approved:
		if msg.ID == p.id && msg.Err == nil {
			return func() tea.Msg { return common.PopMsg{} }
		}
		return nil
	case form.Cancelled:
		p.form = nil
		return nil
	}
	if k, ok := msg.(tea.KeyPressMsg); ok && (p.form == nil || k.Code == tea.KeyPgUp || k.Code == tea.KeyPgDown) && p.scroll.Update(k) { // with the form open only pgup and pgdn scroll; every other key goes to it
		return nil
	}
	if p.form != nil {
		return p.form.Update(msg)
	}
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		switch {
		case key.Matches(msg, p.keys.Back):
			id := p.id
			return func() tea.Msg { return common.BackMsg{ID: id} }
		case key.Matches(msg, p.keys.Blocker), key.Matches(msg, p.keys.Unblocks):
			if id := p.next(key.Matches(msg, p.keys.Blocker)); id != "" {
				return p.moveTo(id)
			}
		case key.Matches(msg, p.keys.Down):
			p.sel = min(p.sel+1, max(p.rows()-1, 0))
		case key.Matches(msg, p.keys.Up):
			p.sel = max(p.sel-1, 0)
		case key.Matches(msg, p.keys.Open):
			if a := p.attachments(); p.sel < len(a) {
				page := readerpage.New(p.id, a[p.sel].Name, p.art, p.cmts, p.theme).WithParent(p.ParentID()).WithWork(p.work)
				return func() tea.Msg { return common.ShowPanelMsg{Page: page} }
			} else if p.hasDiff() && p.sel == len(a) {
				return p.openDiff
			}
		case key.Matches(msg, p.keys.Notes):
			p.notesOpen = !p.notesOpen
		case key.Matches(msg, p.keys.Goal):
			if g := p.ParentID(); g != "" {
				return common.OpenGoal(g)
			}
		case key.Matches(msg, p.keys.Edit):
			if i := slices.IndexFunc(p.work.Items(), func(it api.WorkItem) bool { return it.ID == p.id }); i >= 0 {
				o := edit.New(p.theme, p.work.Items()[i])
				return func() tea.Msg { return common.ShowMsg{Overlay: o} }
			}
		case key.Matches(msg, p.keys.Diff):
			if p.hasDiff() {
				return p.openDiff
			}
		case key.Matches(msg, p.keys.Approve):
			if p.awaitingMe() {
				return func() tea.Msg { return work.ApproveMsg{ID: p.id} }
			}
		case key.Matches(msg, p.keys.SendBack):
			if p.awaitingMe() {
				p.form = form.New(nil, field.NewInput(p.theme, field.Options{Name: "reason", Label: "Send back " + p.id + ": reason", Validate: func(s string) error {
					if strings.TrimSpace(s) == "" {
						return errors.New("a reason is needed")
					}
					return nil
				}})).WithLabels("Send back", "Cancel")
				p.scroll.Follow()
				return p.form.Update(tea.WindowSizeMsg{Width: p.width})
			}
		}
	}
	return nil
}

// tasks are the tasks of the task's goal, blockers first; none when the task has no goal.
func (p *Page) tasks() []api.WorkItem {
	var parent string
	for _, it := range p.work.Items() {
		if it.ID == p.id {
			parent = it.Parent
		}
	}
	if parent == "" {
		return nil
	}
	var out []api.WorkItem
	for _, it := range p.work.Items() {
		if it.Parent == parent {
			out = append(out, it)
		}
	}
	return graph.Order(out)
}

// next is the first task in the goal that this one is blocked by, or, when blocker is false, the first it unblocks;
// empty when there is none.
func (p *Page) next(blocker bool) string {
	tasks := p.tasks()
	i := slices.IndexFunc(tasks, func(t api.WorkItem) bool { return t.ID == p.id })
	if i < 0 {
		return ""
	}
	for _, t := range tasks {
		if t.ID != p.id && (blocker && slices.Contains(tasks[i].After, t.ID) || !blocker && slices.Contains(t.After, p.id)) {
			return t.ID
		}
	}
	return ""
}

// moveTo shows another task of the goal in this page, from its top, and asks for its attachments.
func (p *Page) moveTo(id string) tea.Cmd {
	p.id, p.sel, p.form, p.scroll, p.notesOpen = id, 0, nil, scroll.New(), false
	p.scroll.Update(tea.WindowSizeMsg{Width: p.width, Height: p.height})
	return p.Init()
}

// openDiff shows the diff in the side panel, or as a full page on a narrow terminal.
func (p *Page) openDiff() tea.Msg {
	return common.ShowPanelMsg{Page: diffpage.New(p.id, p.diff, p.theme).WithComments(p.cmts).WithParent(p.ParentID())}
}

// hasDiff reports whether the task has a diff artifact to show.
func (p *Page) hasDiff() bool { return slices.ContainsFunc(p.art.Artifacts(p.id).Data, diff.Is) }

// attachments are the task's artifacts that the reader opens: the diffs of its repos are not among them.
func (p *Page) attachments() []api.Artifact {
	return slices.DeleteFunc(slices.Clone(p.art.Artifacts(p.id).Data), diff.Is)
}

// rows is the number of selectable rows: the attachments, then the diff.
func (p *Page) rows() int {
	n := len(p.attachments())
	if p.hasDiff() {
		n++
	}
	return n
}

// diffRow is the row that opens the diff page: the lines added and removed and the files changed over all repos, once known.
func (p *Page) diffRow() string {
	if !p.diff.Of(p.id).Loaded {
		return "Diff"
	}
	add, del, files := p.diffCounts()
	s := fmt.Sprintf("+%d −%d · %d file", add, del, files)
	if files != 1 {
		s += "s"
	}
	return s
}

// diffCounts are the lines added and removed and the files changed over all repos of the task's diff.
func (p *Page) diffCounts() (add, del, files int) {
	for _, r := range p.diff.Of(p.id).Repos {
		for _, f := range r.Files {
			a, d := f.Counts()
			add, del, files = add+a, del+d, files+1
		}
	}
	return add, del, files
}

// ParentID is the goal of the task, once the work list has it.
func (p *Page) ParentID() string {
	i := slices.IndexFunc(p.work.Items(), func(it api.WorkItem) bool { return it.ID == p.id })
	if i < 0 {
		return ""
	}
	return p.work.Items()[i].Parent
}

func (p *Page) awaitingMe() bool {
	return slices.ContainsFunc(work.AwaitingMyApproval(*p.work), func(it api.WorkItem) bool { return it.ID == p.id })
}

func (p *Page) View() string { return p.scroll.View() }

func (p *Page) layout() {
	p.selAt, p.selTo = 0, 0
	body := p.body()
	var sel scroll.Selection
	switch {
	case p.form != nil:
		sel.ID = "form"
	case p.rows() > 0:
		sel.ID = fmt.Sprint(p.sel)
	}
	sel.From, sel.To = p.selAt, p.selTo
	p.scroll.Layout(body, sel)
}

func (p *Page) body() string {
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
	awaiting := p.awaitingMe()
	acceptance := task.Acceptance
	if awaiting {
		acceptance = "" // the approval block shows it
	}
	var out []string
	if goal.ID != "" {
		out = append(out, muted.Render(layout.Fit("Goal: "+goal.Title, p.width)))
		if d := clamp(goal.Description, p.width, goalDescriptionLines); d != "" {
			out = append(out, t.Fg(theme.RoleTextSecondary).Render(d))
		}
		out = append(out, graph.Compact(t, p.tasks(), p.id, p.width))
		if l := p.neighbours(task); l != "" && !layout.Narrow(p.width) {
			out = append(out, l)
		}
		out = append(out, t.Fg(theme.RoleTextFaint).Render(strings.Repeat("─", p.width)), "")
	}
	out = append(out, p.titleLine(task))
	if l := p.infoLine(task); l != "" {
		out = append(out, l)
	}
	if awaiting && p.form == nil {
		out = append(out, "", p.approval(task))
	}
	if p.form != nil {
		p.selAt = strings.Count(strings.Join(out, "\n"), "\n") + 2 // out has multi-line elements: count lines
		out = append(out, "", p.form.View())
		p.selTo = p.selAt + strings.Count(p.form.View(), "\n")
		if awaiting { // the form comes before a block with no height limit
			out = append(out, "", p.approval(task))
		}
	}
	{
		line := func(i int, name, info string) {
			mark, st := "  ", t.Fg(theme.RoleText)
			if i == p.sel {
				mark, st = "▸ ", t.Bold(theme.RoleTextStrong)
			}
			if i == p.sel && p.form == nil {
				p.selAt = strings.Count(strings.Join(out, "\n"), "\n") + 1
				p.selTo = p.selAt
			}
			out = append(out, layout.Fit(fmt.Sprintf("%s%s  %s", mark, st.Render(name), muted.Render(info)), p.width))
		}
		a := p.attachments()
		if len(a) > 0 {
			out = append(out, "", muted.Render("Attachments"))
		}
		for i, x := range a {
			line(i, x.Name, attachmentInfo(x))
		}
		if p.hasDiff() {
			out = append(out, "", muted.Render("Diff"))
			line(len(a), p.diffRow(), "")
		}
	}
	var blocking []string
	for _, it := range items {
		if slices.Contains(task.After, it.ID) {
			blocking = append(blocking, it.Title+" ("+it.Status+")")
		}
	}
	// The completion note shows once: in the approval block while it waits for me, else in its own section.
	// Every other note is activity.
	var completion string
	if done := work.DoneReason(task); done != "" && !awaiting {
		completion = strings.Join(append([]string{done}, task.Links...), "\n")
	}
	for _, s := range []struct{ name, text string }{
		{"Description", task.Description},
		{"Acceptance criteria", acceptance},
		{"Completion note", completion},
		{"Activity", p.activity(task)},
		{"Blocked by", strings.Join(blocking, "\n")},
	} {
		if s.text != "" {
			if s.name != "Activity" { // the activity is wrapped line by line already
				s.text = ansi.Wrap(s.text, p.width, "")
			}
			out = append(out, "", muted.Render(s.name), s.text)
		}
	}
	return strings.Join(out, "\n")
}

// noteLines is how many lines of a note the activity shows until the notes are opened.
const noteLines = 3

// note is one note of the item: its number as work show gives it, and its text.
type note struct {
	n    int
	text string
}

// notes are the item's notes in order but the completion note, which has its own place; each keeps its number.
func notes(task api.WorkItem) []note {
	lines := api.NoteLines(task.Notes)
	skip := -1
	if done := work.DoneReason(task); done != "" {
		skip = slices.Index(lines, done)
		for i := skip + 1; i < len(lines); i++ {
			if lines[i] == done {
				skip = i
			}
		}
	}
	var out []note
	for i, l := range lines {
		if i != skip {
			out = append(out, note{i + 1, l})
		}
	}
	return out
}

// longNotes reports whether a note is longer than the activity shows until it is opened.
func (p *Page) longNotes() bool {
	task, ok := p.task()
	if !ok {
		return false
	}
	for _, n := range notes(task) {
		if len(strings.Split(ansi.Wrap(n.text, max(p.width-len(fmt.Sprintf("%d. ", n.n)), 1), ""), "\n")) > noteLines {
			return true
		}
	}
	return false
}

// task is the page's task, when the store has it.
func (p *Page) task() (api.WorkItem, bool) {
	i := slices.IndexFunc(p.work.Items(), func(it api.WorkItem) bool { return it.ID == p.id })
	if i < 0 {
		return api.WorkItem{}, false
	}
	return p.work.Items()[i], true
}

// activity is one entry per line, wrapped under its own start: the creation and the close with the day and time the
// item has for them, and every note between them with its number (a note carries no date). A note is clamped to
// noteLines lines until the notes are opened.
func (p *Page) activity(task api.WorkItem) string {
	var lines []string
	add := func(prefix, text string, limit int) {
		w := max(p.width-ansi.StringWidth(prefix), 1)
		body := strings.Split(ansi.Wrap(text, w, ""), "\n")
		if limit > 0 && len(body) > limit {
			body = strings.Split(clamp(text, w, limit), "\n")
		}
		for i, l := range body {
			if i > 0 {
				prefix = strings.Repeat(" ", ansi.StringWidth(prefix))
			}
			lines = append(lines, prefix+l)
		}
	}
	stamp := func(t *time.Time) string { return t.Local().Format("Jan 2 15:04") + " " }
	if task.CreatedAt != nil {
		text := "Created"
		if task.Creator != "" {
			text += " by " + task.Creator
		}
		add(stamp(task.CreatedAt), text, 0)
	}
	limit := noteLines
	if p.notesOpen {
		limit = 0
	}
	for _, n := range notes(task) {
		add(fmt.Sprintf("%d. ", n.n), n.text, limit)
	}
	if task.Status == "closed" && task.ClosedAt != nil {
		text := "Closed"
		if task.CloseReason != "" {
			text += ": " + task.CloseReason
		}
		add(stamp(task.ClosedAt), text, 0)
	}
	return strings.Join(lines, "\n")
}

// goalDescriptionLines is how many lines of the goal's description the page shows.
const goalDescriptionLines = 3

// clamp wraps s to width and keeps its first n lines, ending the last with "…" when more follow.
func clamp(s string, width, n int) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	lines := strings.Split(ansi.Wrap(s, width, ""), "\n")
	if len(lines) <= n {
		return strings.Join(lines, "\n")
	}
	lines = lines[:n]
	lines[n-1] = layout.Fit(strings.TrimRight(lines[n-1], " ")+"…", width)
	return strings.Join(lines, "\n")
}

// titleLine is the task's title with its state, in words and the colour of its role, at the right.
func (p *Page) titleLine(task api.WorkItem) string {
	k := status.Of(*p.work, task)
	word := strings.ToUpper(k.Word()[:1]) + k.Word()[1:]
	var role theme.Role
	switch k {
	case status.Done:
		role = theme.RoleDone
	case status.Progress:
		role = theme.RoleProgress
	case status.Needs:
		role = theme.RoleNeeds
	case status.Blocked:
		role = theme.RoleBlocked
	default:
		role = theme.RoleTextMuted
	}
	w := ansi.StringWidth(word)
	title := row.WithID(p.theme, p.theme.Bold(theme.RoleTextStrong).Render(task.Title), task.ID, max(p.width-w-1, 1))
	gap := max(p.width-ansi.StringWidth(title)-w, 1)
	return title + strings.Repeat(" ", gap) + p.theme.Fg(role).Render(word)
}

var pullNumber = regexp.MustCompile(`/pull/(\d+)`)

// infoLine is the muted line under the title: "holder · reviewer REVIEWER · PR #N +A −D". A part the item has no data
// for is left out: no holder, no reviewer ("none" is no reviewer), no pull request link, no loaded diff with lines.
func (p *Page) infoLine(task api.WorkItem) string {
	var parts []string
	if task.Assignee != "" {
		parts = append(parts, task.Assignee)
	}
	if task.Approver != "" && task.Approver != "none" {
		parts = append(parts, "reviewer "+task.Approver)
	}
	var pr string
	for _, l := range task.Links {
		if m := pullNumber.FindStringSubmatch(l); m != nil {
			pr = "PR #" + m[1]
			break
		}
	}
	var counts string
	if p.diff.Of(p.id).Loaded {
		if add, del, _ := p.diffCounts(); add+del > 0 {
			counts = fmt.Sprintf("+%d −%d", add, del)
		}
	}
	if s := strings.TrimSpace(pr + " " + counts); s != "" {
		parts = append(parts, s)
	}
	if len(parts) == 0 {
		return ""
	}
	return p.theme.Fg(theme.RoleTextMuted).Render(layout.Fit(strings.Join(parts, " · "), p.width))
}

// neighbours is the line "blocked by TITLE  unblocks TITLE": the open tasks this one waits on and the tasks that wait on
// it, as the goal page's cards show them; empty when it has neither.
func (p *Page) neighbours(task api.WorkItem) string {
	tasks := p.tasks()
	var blocked, unblocks []string
	for _, x := range tasks {
		switch {
		case slices.Contains(graph.Waiting(tasks, task), x.ID):
			blocked = append(blocked, x.Title)
		case x.ID != task.ID && slices.Contains(x.After, task.ID):
			unblocks = append(unblocks, x.Title)
		}
	}
	muted, normal := p.theme.Fg(theme.RoleTextMuted), p.theme.Fg(theme.RoleText)
	var parts []string
	if len(blocked) > 0 {
		parts = append(parts, muted.Render("blocked by ")+normal.Render(strings.Join(blocked, ", ")))
	}
	if len(unblocks) > 0 {
		parts = append(parts, muted.Render("unblocks ")+normal.Render(strings.Join(unblocks, ", ")))
	}
	return layout.Fit(strings.Join(parts, "  "), p.width)
}

// approval is the block a task awaiting the person leads with: what was done and where to see it, what to check
// it against, and the keys.
func (p *Page) approval(task api.WorkItem) string {
	t := p.theme
	muted := t.Fg(theme.RoleTextMuted)
	out := []string{needsyou.Mark(t) + " " + row.WithID(t, t.Bold(theme.RoleTextStrong).Render("Waiting for your approval"), task.ID, p.width-2)}
	if r := work.DoneReason(task); r != "" {
		out = append(out, "", muted.Render("Completion note"), ansi.Wrap(r, p.width, ""))
	}
	for _, l := range task.Links {
		out = append(out, t.Fg(theme.RoleLink).Render(layout.Fit(l, p.width)))
	}
	if task.Acceptance != "" {
		out = append(out, "", muted.Render("Acceptance criteria"), ansi.Wrap(task.Acceptance, p.width, ""))
	}
	if p.form != nil { // a and s type into the field
		return strings.Join(out, "\n")
	}
	approve := t.Filled(theme.RoleBrand, theme.RoleOnBrand).Render(" " + p.keys.Approve.Help().Key + "  Approve ")
	sendBack := t.Fg(theme.RoleTextSecondary).Render(" " + p.keys.SendBack.Help().Key + "  Send back")
	if layout.Narrow(p.width) { // the phone stacks the two actions
		return strings.Join(append(out, "", approve, sendBack), "\n")
	}
	return strings.Join(append(out, "", layout.Fit(approve+"  "+sendBack, p.width)), "\n")
}

func attachmentInfo(a api.Artifact) string {
	info := fmt.Sprintf("v%d, %d B", a.Version, a.Size)
	if a.Versions != nil && *a.Versions > 1 {
		info = fmt.Sprintf("v%d of %d, %d B", a.Version, *a.Versions, a.Size)
	}
	return info
}
