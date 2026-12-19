// Package taskpage is the page of one task: its goal, then the task itself.
package taskpage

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
	"github.com/eleonorayaya/utena/internal/tui/components/needsyou"
	"github.com/eleonorayaya/utena/internal/tui/components/scroll"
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
	sel          int          // the selected attachment
	form         *form.Model  // the send-back reason, while it is open
	scroll       scroll.Model // the whole page, so the frame never cuts it
	selAt, selTo int          // the lines of the selected row, or of the open form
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
		p.width = msg.Width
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
	if k, ok := msg.(tea.KeyPressMsg); ok && p.form == nil && p.scroll.Update(k) { // with the form open every key goes to it
		return nil
	}
	if p.form != nil {
		return p.form.Update(msg)
	}
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		switch {
		case key.Matches(msg, p.keys.Back):
			return func() tea.Msg { return common.PopMsg{} }
		case key.Matches(msg, p.keys.Down):
			p.sel = min(p.sel+1, max(p.rows()-1, 0))
		case key.Matches(msg, p.keys.Up):
			p.sel = max(p.sel-1, 0)
		case key.Matches(msg, p.keys.Open):
			if a := p.attachments(); p.sel < len(a) {
				page := readerpage.New(p.id, a[p.sel].Name, p.art, p.cmts, p.theme).WithParent(p.ParentID())
				return func() tea.Msg { return common.ShowPanelMsg{Page: page} }
			} else if p.hasDiff() && p.sel == len(a) {
				return p.openDiff
			}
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
				p.form = form.New(nil, field.NewInput(p.theme, field.Options{Name: "reason", Label: "Send back: reason", Validate: func(s string) error {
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

// openDiff shows the diff in the side panel, or as a full page on a narrow terminal.
func (p *Page) openDiff() tea.Msg {
	return common.ShowPanelMsg{Page: diffpage.New(p.id, p.diff, p.theme).WithParent(p.ParentID())}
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

// diffRow is the row that opens the diff page: Diff, with the lines added and removed over all repos once known.
func (p *Page) diffRow() string {
	s := "Diff"
	var add, del int
	for _, r := range p.diff.Of(p.id).Repos {
		for _, f := range r.Files {
			a, d := f.Counts()
			add, del = add+a, del+d
		}
	}
	if p.diff.Of(p.id).Loaded {
		s += fmt.Sprintf(" +%d −%d", add, del)
	}
	return s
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
	if awaiting && p.form == nil {
		out = append(out, p.approval(task), "")
	}
	if goal.ID != "" {
		out = append(out, muted.Render(layout.Fit("Goal: "+goal.Title, p.width)), "")
	}
	out = append(out, t.Bold(theme.RoleTextStrong).Render(layout.Fit(task.Title, p.width)), muted.Render(layout.Fit(task.Status, p.width)))
	if p.form != nil {
		p.selAt = len(out) + 1
		out = append(out, "", p.form.View())
		p.selTo = p.selAt + strings.Count(p.form.View(), "\n")
		if awaiting { // the form comes before a block with no height limit
			out = append(out, "", p.approval(task))
		}
	}
	if a := p.attachments(); p.rows() > 0 {
		out = append(out, "", muted.Render("Attachments"))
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
		for i, x := range a {
			line(i, x.Name, attachmentInfo(x))
		}
		if p.hasDiff() {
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
	// Every other note is activity, each set apart by a blank line.
	notes := api.NoteLines(task.Notes)
	var completion string
	if done := work.DoneReason(task); done != "" {
		notes = slices.Delete(notes, slices.Index(notes, done), slices.Index(notes, done)+1)
		if !awaiting {
			completion = strings.Join(append([]string{done}, task.Links...), "\n")
		}
	}
	for _, s := range []struct{ name, text string }{
		{"Description", task.Description},
		{"Acceptance", acceptance},
		{"Completion note", completion},
		{"Activity", strings.Join(notes, "\n\n")},
		{"Blocked by", strings.Join(blocking, "\n")},
	} {
		if s.text != "" {
			out = append(out, "", muted.Render(s.name), ansi.Wrap(s.text, p.width, ""))
		}
	}
	return strings.Join(out, "\n")
}

// approval is the block a task awaiting the person leads with: what was done and where to see it, what to check
// it against, and the keys.
func (p *Page) approval(task api.WorkItem) string {
	t := p.theme
	muted := t.Fg(theme.RoleTextMuted)
	out := []string{needsyou.Mark(t) + " " + t.Bold(theme.RoleTextStrong).Render("Waiting for your approval")}
	if r := work.DoneReason(task); r != "" {
		out = append(out, ansi.Wrap(r, p.width, ""))
	}
	for _, l := range task.Links {
		out = append(out, t.Fg(theme.RoleLink).Render(layout.Fit(l, p.width)))
	}
	if task.Acceptance != "" {
		out = append(out, "", muted.Render("Acceptance"), ansi.Wrap(task.Acceptance, p.width, ""))
	}
	if p.form != nil { // a and s type into the field
		return strings.Join(out, "\n")
	}
	row := t.Filled(theme.RoleBrand, theme.RoleOnBrand).Render(" "+p.keys.Approve.Help().Key+"  Approve ") +
		t.Fg(theme.RoleTextSecondary).Render("   "+p.keys.SendBack.Help().Key+"  Send back")
	return strings.Join(append(out, "", layout.Fit(row, p.width)), "\n")
}

func attachmentInfo(a api.Artifact) string {
	info := fmt.Sprintf("v%d, %d B", a.Version, a.Size)
	if a.Versions != nil && *a.Versions > 1 {
		info = fmt.Sprintf("v%d of %d, %d B", a.Version, *a.Versions, a.Size)
	}
	return info
}
