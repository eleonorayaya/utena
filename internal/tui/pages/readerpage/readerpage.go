// Package readerpage is the page that reads one version of an artifact: the bytes scroll in a viewport, markdown
// rendered by glamour.
package readerpage

import (
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"charm.land/glamour/v2"
	"charm.land/glamour/v2/styles"
	"github.com/charmbracelet/x/ansi"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/tui/common"
	"github.com/eleonorayaya/utena/internal/tui/components/row"
	"github.com/eleonorayaya/utena/internal/tui/keymap"
	"github.com/eleonorayaya/utena/internal/tui/layout"
	"github.com/eleonorayaya/utena/internal/tui/store/artifacts"
	"github.com/eleonorayaya/utena/internal/tui/store/comments"
	"github.com/eleonorayaya/utena/internal/tui/store/work"
	"github.com/eleonorayaya/utena/internal/tui/theme"
)

// versionPair is a version and the one before it.
type versionPair struct{ version, prev int }

// Page reads one artifact of one item, at one of its versions: the latest until the person switches.
type Page struct {
	keys      keys
	art       *artifacts.Store
	cmts      *comments.Store
	work      *work.Store // for the titles of the item and its goal; nil when the page was not given it
	theme     *theme.Theme
	item      string
	name      string
	version   int // 0 until the versions arrive
	width     int
	height    int
	rend      *glamour.TermRenderer // for the width and style it was built for
	rendFor   renderKey
	view      viewport.Model
	lineMode  bool  // the source with line numbers, to comment on
	cur       int   // the line under the cursor, from 1
	anchor    int   // where a range started, 0 for none
	rowOf     []int // the row of the viewport each line starts at
	diff      func(old, cur []string) map[int]bool
	marked    map[int]bool // the lines the previous version does not have, for markedFor
	markedFor versionPair
	edit      *editor
	unfolded  map[int]bool // the resolved threads shown in full, by number
	editEnd   int          // the last row of the editor in the viewport
	parent    string       // the goal of the item, when the page was opened from its task
	chosen    bool         // the person pressed v or esc on this version: its mode is theirs
	decided   bool         // the comments of this version have arrived and set its mode
	toLines   bool         // open threads arrived and the body has not, so line mode waits for it
	cache     struct {     // the units of the version on the page, for the width and style they were drawn in
		key   unitKey
		units []unit
	}
}

// New is the page of the artifact with this name on the item; it reads a and c and draws with t.
func New(item, name string, a *artifacts.Store, c *comments.Store, t *theme.Theme) *Page {
	return &Page{diff: lineDiff, keys: defaultKeys(), art: a, cmts: c, theme: t, item: item, name: name, view: viewport.New()}
}

// WithParent gives the page the goal of its item, which u and g p open.
func (p *Page) WithParent(goal string) *Page {
	p.parent = goal
	return p
}

// WithWork gives the page the work list it names the item and its goal from: the title block and the breadcrumb.
func (p *Page) WithWork(w *work.Store) *Page {
	p.work = w
	return p
}

// ParentID is the goal given by WithParent.
func (p *Page) ParentID() string { return p.parent }

// Title is the breadcrumb "Goal › Task › file"; the file name alone when the page has no work list or the task is
// not in it, and without the goal when the goal is not.
func (p *Page) Title() string {
	task, goal, ok := p.names()
	switch {
	case !ok:
		return p.name
	case goal == "":
		return task + " › " + p.name
	}
	return goal + " › " + task + " › " + p.name
}

// names are the titles of the item and of its goal; ok is false when the item is not in the work list, and the
// goal is empty when it is not.
func (p *Page) names() (task, goal string, ok bool) {
	if p.work == nil {
		return "", "", false
	}
	items := p.work.Items()
	find := func(id string) (string, bool) {
		i := slices.IndexFunc(items, func(it api.WorkItem) bool { return it.ID == id })
		if i < 0 || items[i].Title == "" {
			return "", false
		}
		return items[i].Title, true
	}
	if task, ok = find(p.item); !ok {
		return "", "", false
	}
	if i := slices.IndexFunc(items, func(it api.WorkItem) bool { return it.ID == p.item }); items[i].Parent != "" {
		goal, _ = find(items[i].Parent)
	}
	return task, goal, true
}

func (p *Page) Keys() keymap.KeyMap {
	if p.lineMode {
		if p.edit != nil {
			k := p.edit.m.Keys()
			return keymap.PageKeys{Short: k, Full: [][]key.Binding{k}}
		}
		if p.phone() {
			k := []key.Binding{p.keys.Down, p.keys.Up, p.keys.Comment, p.keys.Edit, p.keys.Delete, p.keys.Reply, p.keys.Resolve, p.keys.Expand, p.keys.Review, p.keys.PhoneBack}
			return keymap.PageKeys{Short: []key.Binding{p.keys.Down, p.keys.Up, p.keys.Comment, p.keys.Review, p.keys.PhoneBack}, Full: [][]key.Binding{k}}
		}
		k := []key.Binding{p.keys.Down, p.keys.Up, p.keys.Mark, p.keys.Comment, p.keys.Edit, p.keys.Delete, p.keys.Reply, p.keys.Resolve, p.keys.Expand, p.keys.Review, p.keys.Back}
		if p.parent != "" {
			k = append([]key.Binding{p.keys.Goal}, k...) // first: a narrow key bar cuts keys from its end
		}
		return keymap.PageKeys{Short: k, Full: [][]key.Binding{k}}
	}
	k := []key.Binding{p.keys.Back, p.keys.Older, p.keys.Newer, p.keys.Select, p.keys.Review}
	if p.parent != "" {
		k = append([]key.Binding{p.keys.Goal}, k...)
	}
	return keymap.PageKeys{Short: k, Full: [][]key.Binding{k}}
}

// Init asks for the versions of the artifact.
func (p *Page) Init() tea.Cmd {
	return func() tea.Msg { return artifacts.VersionsMsg{Item: p.item, Name: p.name} }
}

func (p *Page) Focused() bool { return p.lineMode }

func (p *Page) Update(msg tea.Msg) (common.Page, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		p.width, p.height = msg.Width, msg.Height
		p.view.SetWidth(msg.Width)
		p.autoLines()
		p.fill()
		return p, nil
	case comments.Listed:
		if msg.Ref == p.ref() && msg.Err == nil && !p.decided {
			p.decided, p.toLines = true, p.open() > 0
		}
		p.autoLines()
		if p.lineMode {
			p.fill()
		}
		p.resize()
		return p, nil
	case artifacts.VersionsListed, artifacts.BodyRead:
		var cmd tea.Cmd
		if v := p.versions(); p.version == 0 && len(v) > 0 {
			cmd = p.show(v[len(v)-1].Version)
		}
		p.autoLines()
		p.fill()
		return p, cmd
	case tea.PasteMsg:
		if p.edit != nil {
			cmd := p.edit.m.Update(msg)
			p.fill()
			return p, cmd
		}
	case tea.KeyPressMsg:
		if p.edit == nil && p.parent != "" && key.Matches(msg, p.keys.Goal) {
			return p, common.OpenGoal(p.parent)
		}
		if p.lineMode {
			return p.lineKey(msg)
		}
		switch {
		case key.Matches(msg, p.keys.Select):
			if src, ok := p.source(); ok {
				p.anchor, p.chosen = 0, true
				p.fill()
				p.cur = p.firstOnScreen(src)
				p.lineMode = true
				p.fill()
			}
			return p, nil
		case key.Matches(msg, p.keys.Review):
			return p, p.review()
		case p.back(msg):
			return p, func() tea.Msg { return common.PopMsg{} }
		case key.Matches(msg, p.keys.Older):
			return p, p.step(-1)
		case key.Matches(msg, p.keys.Newer):
			return p, p.step(1)
		}
	}
	var cmd tea.Cmd
	p.view, cmd = p.view.Update(msg)
	return p, cmd
}

func (p *Page) versions() []api.Artifact { return p.art.VersionsOf(p.item, p.name).Data }

// step moves to the previous or next version, if there is one.
func (p *Page) step(d int) tea.Cmd {
	v := p.versions()
	i := slices.IndexFunc(v, func(a api.Artifact) bool { return a.Version == p.version }) + d
	if p.version == 0 || i < 0 || i >= len(v) {
		return nil
	}
	cmd := p.show(v[i].Version)
	p.fill()
	return cmd
}

// show makes version n the one on the page and reads it.
func (p *Page) show(n int) tea.Cmd {
	p.version, p.cur, p.anchor = n, 1, 0
	p.view.GotoTop()
	p.chosen, p.decided, p.toLines = false, false, false
	read := func() tea.Msg { return artifacts.ReadMsg{Item: p.item, Name: p.name, Version: n} }
	list := func() tea.Msg { return comments.ListMsg{Ref: p.ref()} }
	cmds := []tea.Cmd{read, list}
	if prev, ok := p.previous(); ok {
		cmds = append(cmds, func() tea.Msg { return artifacts.ReadMsg{Item: p.item, Name: p.name, Version: prev} })
	}
	return tea.Batch(cmds...)
}

// phone is the layout under layout.NarrowWidth, the one every page stacks at: the version opens in line mode, a line
// is the unit to comment on (no ranges, no line numbers), and b goes back, as a phone has no esc.
func (p *Page) phone() bool { return p.width > 0 && layout.Narrow(p.width) }

// back reports whether msg goes back: esc, or b on a phone.
func (p *Page) back(msg tea.KeyPressMsg) bool {
	return key.Matches(msg, p.keys.Back) || p.phone() && key.Matches(msg, p.keys.PhoneBack)
}

// autoLines opens the version in line mode once its comments have said it has open threads and its body is there,
// unless the person has chosen a mode on this version; on a phone it always opens in line mode.
func (p *Page) autoLines() {
	if p.chosen || !p.toLines && !p.phone() {
		return
	}
	if _, ok := p.source(); ok {
		p.lineMode, p.cur, p.anchor, p.toLines = true, 1, 0, false
	}
}

// fill puts what the page has to show into the viewport, from the top.
func (p *Page) fill() {
	p.resize()
	p.mark()
	if src, ok := p.source(); ok {
		y := p.view.YOffset()
		p.view.SetContent(p.linesView(src))
		p.view.SetYOffset(y)
		if p.lineMode {
			p.reveal()
		}
		return
	}
	p.view.SetContent(p.text())
	p.view.GotoTop()
}

func (p *Page) text() string {
	if e := p.art.VersionsOf(p.item, p.name); e.Err != nil {
		return "Could not read the versions: " + e.Err.Error()
	}
	if p.version == 0 {
		return "Loading…"
	}
	e := p.art.Body(p.item, p.name, p.version)
	switch {
	case e.Err != nil:
		return "Could not read the version: " + e.Err.Error()
	case !e.Loaded:
		return "Loading…"
	case !utf8.Valid(e.Data):
		return fmt.Sprintf("Not text (%d bytes).", len(e.Data))
	case p.markdown():
		return p.render(string(e.Data), p.width)
	}
	return ansi.Wrap(string(e.Data), p.width, "")
}

func (p *Page) markdown() bool {
	name := strings.ToLower(p.name)
	if strings.HasSuffix(name, ".md") || strings.HasSuffix(name, ".markdown") {
		return true
	}
	for _, v := range p.versions() {
		if v.Version == p.version {
			return strings.HasPrefix(v.ContentType, "text/markdown")
		}
	}
	return false
}

type renderKey struct {
	width int
	style string
}

// renderer is glamour's renderer for the page's width and the theme's mode, built again only when either changes.
func (p *Page) renderer(width int) (*glamour.TermRenderer, error) {
	k := renderKey{width: width, style: p.styleName()}
	if p.rend == nil || p.rendFor != k {
		cfg := styles.NoTTYStyleConfig
		if k.style != "notty" {
			cfg = styleConfig(p.theme)
		}
		none := uint(0)
		cfg.Document.Margin = &none // the gutter is the margin
		style := glamour.WithStyles(cfg)
		r, err := glamour.NewTermRenderer(style, glamour.WithChromaFormatter("terminal16m"), glamour.WithWordWrap(k.width))
		if err != nil {
			return nil, err
		}
		p.rend, p.rendFor = r, k
	}
	return p.rend, nil
}

// styleName is the glamour style of the theme's mode.
func (p *Page) styleName() string {
	switch {
	case p.theme.Plain():
		return "notty"
	case p.theme.Dark():
		return "dark"
	}
	return "light"
}

// render draws markdown width cells wide in the theme's roles; images and HTML stay off.
func (p *Page) render(md string, width int) string {
	r, err := p.renderer(width)
	if err != nil {
		return ansi.Wrap(md, width, "")
	}
	out, err := r.Render(plainUnknown(md))
	if err != nil {
		return ansi.Wrap(md, width, "")
	}
	return strings.Trim(out, "\n")
}

// resize gives the viewport what the title block leaves of the page.
func (p *Page) resize() { p.view.SetHeight(max(p.height-len(p.head())-1, 1)) }

// head is the title block: the file name with its version, the task and goal it is on, and what the person has
// written or resolved.
func (p *Page) head() []string {
	t := p.theme
	var right string
	if v := p.versions(); p.version != 0 {
		right = fmt.Sprintf("v%d of %d  %d%%", p.version, len(v), int(p.view.ScrollPercent()*100))
		if p.cmts.InFlight(p.ref()) || p.cmts.Sending(p.item) {
			right += "  saving…"
		}
	}
	rows := []string{t.Bold(theme.RoleTextStrong).Render(layout.Spread(p.name, right, p.width))}
	if task, goal, ok := p.names(); ok {
		muted := t.Fg(theme.RoleTextMuted)
		on := muted.Render("on ") + row.WithID(t, muted.Render(task), p.item, p.width-3)
		if left := p.width - ansi.StringWidth(on); goal != "" && left > 3 { // the goal gives way, the ID stays
			on += muted.Render(layout.Fit(" · "+goal, left))
		}
		rows = append(rows, on)
	}
	var notes []string
	if drafts := p.drafts(); drafts > 0 {
		notes = append(notes, fmt.Sprintf("%d %s · not sent", drafts, plural(drafts, "comment", "comments")))
	}
	if done, all := p.resolved(); all > 0 {
		notes = append(notes, fmt.Sprintf("%d of %d comments resolved", done, all))
	}
	if len(notes) > 0 {
		rows = append(rows, t.Fg(theme.RoleTextMuted).Render(layout.Fit(strings.Join(notes, " · "), p.width)))
	}
	return rows
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

func (p *Page) View() string {
	return strings.Join(p.head(), "\n") + "\n\n" + p.view.View()
}
