// Package diffpage is the page of the diff of one task: a summary of its repos, the selected file's header and the
// hunks of that file, with a cursor on one line.
package diffpage

import (
	"fmt"
	"image/color"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/tui/common"
	"github.com/eleonorayaya/utena/internal/tui/components/filetree"
	"github.com/eleonorayaya/utena/internal/tui/components/scroll"
	"github.com/eleonorayaya/utena/internal/tui/highlight"
	"github.com/eleonorayaya/utena/internal/tui/keymap"
	"github.com/eleonorayaya/utena/internal/tui/layout"
	"github.com/eleonorayaya/utena/internal/tui/store/comments"
	"github.com/eleonorayaya/utena/internal/tui/store/diff"
	"github.com/eleonorayaya/utena/internal/tui/theme"
)

// Page shows the diff of one item.
type Page struct {
	keys    keys
	diff    *diff.Store
	cmts    *comments.Store       // the threads on the diff artifacts; nil shows none
	byAt    map[int][]api.Comment // the placed threads of the selected file, by the artifact line they sit under
	counts  string                // the summary's counts of the threads
	loose   []api.Comment         // the threads with no line in this version, shown above the first file of their repo
	theme   *theme.Theme
	id      string
	total   int // the width of the page
	width   int // the width of the rows: the page, less the pane of the tree when it shows
	height  int
	sel     int // the selected file, counted over the files of all repos
	scroll  scroll.Model
	path    string   // the selected file's path, which names its lexer
	laid    []drow   // the rows of the selected file
	drawn   []string // laid[i] drawn, once it has been near the cursor; "" before
	lines   []int    // the row of laid each line of code starts at
	hunks   []int    // the index in lines of each hunk's first line
	heads   []int    // the row of laid each hunk's header starts at
	cur     int      // the cursor: an index in lines
	side    int      // the side of the side-by-side rows the cursor is on: 0 old on the left, 1 new on the right
	ats     []int    // the artifact line of each line in lines
	mark    int      // the line the selection of v started at, an index in lines, or -1
	edit    *editor  // the inline comment editor, when open
	editEnd int      // the row of laid its box ends at, or -1
	bracket rune     // "[" or "]" typed and waiting for its f or c, else 0
	parent  string   // the goal of the item, when the page was opened from its task

	tree        filetree.Model
	treeToggled bool // t was pressed: the tree is closed where it opens by default and open where it does not
	fullscreen  bool // the panel is fullscreen, where tab moves the keys between the tree and the rows
	treeKeys    bool // the tree has the keys j, k and enter; enter opens the file under its cursor and gives them back
}

const (
	// treePaneWidth is the page width, in fullscreen, from which the tree is a pane beside the rows, open by default.
	// In the panel and below it the tree is a list over the rows, opened by t. treeWidth is the pane.
	treePaneWidth = 160
	treeWidth     = 40
)

// New is the page of the diff of the item with this ID; it reads d and draws with t.
func New(id string, d *diff.Store, t *theme.Theme) *Page {
	return &Page{keys: defaultKeys(), diff: d, theme: t, id: id, scroll: scroll.New(), side: 1, mark: -1, editEnd: -1, tree: filetree.New()}
}

// WithParent gives the page the goal of its item, which u and g p open.
func (p *Page) WithParent(goal string) *Page {
	p.parent = goal
	return p
}

// WithComments gives the page the comments store, whose threads it draws under their lines.
func (p *Page) WithComments(c *comments.Store) *Page {
	p.cmts = c
	return p
}

// ParentID is the goal given by WithParent.
func (p *Page) ParentID() string { return p.parent }

func (p *Page) Title() string { return "Diff " + p.id }

func (p *Page) Keys() keymap.KeyMap {
	pg := p.scroll.Keys()
	if p.phone() && p.diff.Of(p.id).Err == nil {
		k := []key.Binding{p.keys.PhoneFiles, p.keys.PhoneBack}
		return keymap.PageKeys{Short: k, Full: [][]key.Binding{k}}
	}
	k := append([]key.Binding{p.keys.Down, p.keys.Up, p.keys.Next, p.keys.Prev, p.keys.NextHunk, p.keys.PrevHunk}, pg...)
	n := p.drafts()
	if p.sbs() && n == 0 {
		k = append(k, p.keys.Left, p.keys.Right)
	}
	k = append(k, p.keys.Tree, p.keys.Back)
	if p.cmts != nil {
		head := []key.Binding{p.keys.Comment, p.keys.Mark}
		if n > 0 {
			head = append(head, keymap.Bind("R", fmt.Sprintf("send review (%d)", n), "R"))
		}
		k = append(head, k...)
	}
	if p.edit != nil {
		k = p.edit.m.Keys()
	}
	if p.treeKeys {
		k = append(append(p.tree.Keys(), p.keys.Open), p.keys.Tree, p.keys.Back)
	}
	if p.fullscreen && p.treeShown() && p.pane() {
		k = append([]key.Binding{p.keys.Focus}, k...)
	}
	if p.parent != "" {
		k = append([]key.Binding{p.keys.Goal}, k...)
	}
	if p.diff.Of(p.id).Err != nil {
		k = []key.Binding{p.keys.Retry, p.keys.Back}
	}
	full := k[:len(k):len(k)]
	if p.diff.Of(p.id).Err == nil { // on a failed load the key bar already lists r, and the file chords do nothing
		// the hunk chords are keyless in the bar, which leaves out disabled keys; the overlay lists them as enabled copies
		hunk := func(b key.Binding) key.Binding { return keymap.Bind(b.Help().Key, b.Help().Desc, b.Help().Key) }
		full = append(full, hunk(p.keys.NextHunk), hunk(p.keys.PrevHunk), p.keys.NextFile, p.keys.PrevFile, p.keys.Retry)
	}
	return keymap.PageKeys{Short: k, Full: [][]key.Binding{full}}
}

// Init asks for the diff.
func (p *Page) Init() tea.Cmd { return p.fetch() }

// Focused is true while the inline comment editor is open: it takes every key, so the frame keeps g, q, ? and tab.
func (p *Page) Focused() bool { return p.edit != nil }

// Update applies the message, then draws the rows near the cursor and scrolls to it, so View only reads.
func (p *Page) Update(msg tea.Msg) (common.Page, tea.Cmd) {
	page, cmd := p.update(msg)
	p.layout()
	return page, cmd
}

func (p *Page) update(msg tea.Msg) (common.Page, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		was := p.pane()
		p.total, p.height = msg.Width, msg.Height
		p.resetTree(was)
		p.fill()
		return p, nil
	case diff.Fetched:
		p.sel = min(p.sel, max(len(p.files())-1, 0))
		p.tree = p.tree.SetRepos(treeRepos(p.diff.Of(p.id).Repos))
		p.fill()
		return p, p.listComments(msg)
	case comments.Listed:
		if msg.Item == p.id {
			p.relay()
		}
		return p, nil
	case common.FullscreenMsg:
		if p.fullscreen == msg.On {
			return p, nil
		}
		was := p.pane()
		p.fullscreen = msg.On
		p.resetTree(was)
		if !msg.On {
			p.treeKeys = false
		}
		p.fill()
		return p, nil
	case tea.KeyPressMsg:
		if p.edit != nil {
			return p.editKey(msg)
		}
		if p.fullscreen && p.treeShown() && p.pane() && key.Matches(msg, p.keys.Focus) {
			p.treeKeys = !p.treeKeys
			return p, nil
		}
		if b := p.bracket; b != 0 {
			p.bracket = 0
			if p.chord(b, msg.String()) {
				return p, nil
			}
		}
		if s := msg.String(); s == "[" || s == "]" {
			p.bracket = rune(s[0])
			return p, nil
		}
		if p.treeKeys {
			return p.treeKey(msg)
		}
		if cmd, ok := p.commentKey(msg); ok {
			return p, cmd
		}
		switch {
		case key.Matches(msg, p.keys.Back) && p.mark >= 0:
			p.mark = -1
		case key.Matches(msg, p.keys.Tree):
			p.toggleTree()
		case key.Matches(msg, p.keys.Open) && p.treeShown() && p.pane():
			p.treeKeys = true
		case p.back(msg) && p.treeShown() && !p.pane():
			p.toggleTree()
		case p.back(msg):
			return p, func() tea.Msg { return common.PopMsg{} }
		case key.Matches(msg, p.keys.Retry):
			return p, p.fetch()
		case key.Matches(msg, p.keys.Goal) && p.parent != "":
			return p, common.OpenGoal(p.parent)
		case key.Matches(msg, p.keys.Next):
			p.move(1)
			return p, nil
		case key.Matches(msg, p.keys.Prev):
			p.move(-1)
			return p, nil
		case key.Matches(msg, p.keys.Down):
			p.step(1)
		case key.Matches(msg, p.keys.Up):
			p.step(-1)
		case p.sbs() && key.Matches(msg, p.keys.Left):
			p.switchSide(0)
		case p.sbs() && key.Matches(msg, p.keys.Right):
			p.switchSide(1)
		case key.Matches(msg, p.scroll.Keys()[0]):
			p.step(-p.page())
		case key.Matches(msg, p.scroll.Keys()[1]):
			p.step(p.page())
		}
	}
	return p, nil
}

// dim is s drawn faint.
func dim(s string) string {
	const faint = "\x1b[2m"
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		l = strings.ReplaceAll(l, "\x1b[m", "\x1b[m"+faint)
		l = strings.ReplaceAll(l, "\x1b[0m", "\x1b[0m"+faint)
		lines[i] = faint + l + "\x1b[m"
	}
	return strings.Join(lines, "\n")
}

// treeKey gives a key to the tree: enter opens the file under its cursor.
func (p *Page) treeKey(msg tea.KeyPressMsg) (common.Page, tea.Cmd) {
	switch {
	case key.Matches(msg, p.keys.Tree), key.Matches(msg, p.keys.Back) && !p.pane():
		p.toggleTree()
	case key.Matches(msg, p.keys.Back):
		p.treeKeys = false
	case key.Matches(msg, p.keys.Open):
		if pos, ok := p.tree.Selected(); ok {
			p.sel = p.index(pos)
		}
		p.treeKeys = false
		p.treeToggled = p.treeToggled && p.pane()
		p.fill()
	default:
		p.tree, _ = p.tree.Update(msg)
	}
	return p, nil
}

// index is the place in files of the file at pos.
func (p *Page) index(pos filetree.Pos) int {
	n := 0
	for _, r := range p.diff.Of(p.id).Repos[:pos.Repo] {
		n += len(r.Files)
	}
	return n + pos.File
}

// treePos is the selected file as a place in the tree.
func (p *Page) treePos() (filetree.Pos, bool) {
	n := p.sel
	for i, r := range p.diff.Of(p.id).Repos {
		if n < len(r.Files) {
			return filetree.Pos{Repo: i, File: n}, true
		}
		n -= len(r.Files)
	}
	return filetree.Pos{}, false
}

// pane is whether the tree is a pane beside the rows where it shows: only in fullscreen, from treePaneWidth.
func (p *Page) pane() bool { return p.fullscreen && p.total >= treePaneWidth }

// resetTree drops t when the tree changed between pane and list: t at the other layout does not carry over, the
// default of the new one applies.
func (p *Page) resetTree(wasPane bool) {
	if wasPane != p.pane() {
		p.treeToggled = false
	}
}

// treeShown is whether the tree shows: a pane is open until t closes it, the list over the rows is closed until t.
func (p *Page) treeShown() bool { return p.pane() != p.treeToggled }

// toggleTree opens or closes the tree, keeping the cursor on its line. The list over the rows takes the keys when
// it opens; the pane leaves them with the rows.
func (p *Page) toggleTree() {
	p.treeToggled = !p.treeToggled
	p.treeKeys = p.treeShown() && !p.pane()
	cur := p.cur
	p.fill()
	p.cur = min(cur, max(len(p.lines)-1, 0))
}

// treeRepos are the repos and files for the tree.
func treeRepos(repos []diff.Repo) []filetree.Repo {
	out := make([]filetree.Repo, len(repos))
	for i, r := range repos {
		out[i].Name = r.Name
		for _, f := range r.Files {
			a, d := f.Counts()
			out[i].Files = append(out[i].Files, filetree.File{Path: f.Path, Added: a, Removed: d})
		}
	}
	return out
}

// chord runs "]f", "[f", "]c" or "[c" (b, then k) and reports whether k completed one.
func (p *Page) chord(b rune, k string) bool {
	d := 1
	if b == '[' {
		d = -1
	}
	switch k {
	case "f":
		p.move(d)
	case "c":
		p.hunk(d)
	default:
		return false
	}
	return true
}

// step moves the cursor n lines, and stops at the first and last line of the file.
func (p *Page) step(n int) { p.cur = min(max(p.cur+n, 0), max(len(p.lines)-1, 0)) }

// sbsWidth is the page width from which the rows are side by side, in fullscreen only: the side panel is unified.
const sbsWidth = 120

func (p *Page) sbs() bool { return p.fullscreen && p.total >= sbsWidth }

// switchSide puts the cursor on side s, at the line of that side nearest the row it is on.
func (p *Page) switchSide(s int) {
	if s == p.side || len(p.lines) == 0 {
		return
	}
	at := p.lines[p.cur]
	p.side, p.mark = s, -1
	p.laid = p.rows()
	p.drawn = make([]string, len(p.laid))
	p.cur = 0
	for i, a := range p.lines {
		if abs(a-at) < abs(p.lines[p.cur]-at) {
			p.cur = i
		}
	}
}

func abs(n int) int { return max(n, -n) }

// page is how many lines a page moves the cursor.
func (p *Page) page() int { return max(p.height-len(p.top())-1, 1) }

// hunk moves the cursor to the first line of the next hunk below it, or of the closest one above it when d is -1.
func (p *Page) hunk(d int) {
	if d > 0 {
		for _, h := range p.hunks {
			if h > p.cur {
				p.cur = h
				return
			}
		}
		return
	}
	for i := len(p.hunks) - 1; i >= 0; i-- {
		if p.hunks[i] < p.cur {
			p.cur = p.hunks[i]
			return
		}
	}
}

func (p *Page) fetch() tea.Cmd { return func() tea.Msg { return diff.FetchMsg{Item: p.id} } }

// entry is one file of the list, with the repo it is in.
type entry struct {
	repo diff.Repo
	file diff.File
}

// files are the files of every repo, repo after repo.
func (p *Page) files() []entry {
	var out []entry
	for _, r := range p.diff.Of(p.id).Repos {
		for _, f := range r.Files {
			out = append(out, entry{r, f})
		}
	}
	return out
}

func (p *Page) move(d int) {
	if n := p.sel + d; n >= 0 && n < len(p.files()) {
		p.sel = n
		p.fill()
	}
}

// fill sizes the scrolling area for what is above it and puts the selected file's hunks into it, the cursor on the
// first line.
func (p *Page) fill() {
	p.counts = p.threadCounts()
	p.width = p.total
	if p.treeShown() && p.pane() {
		p.width = p.total - treeWidth - 1
	}
	p.treeKeys = p.treeShown() && (p.treeKeys || !p.pane())
	p.mark = -1
	p.laid = p.rows()
	p.drawn = make([]string, len(p.laid))
	p.cur = 0
	h := p.height - len(p.top())
	p.scroll.Update(tea.WindowSizeMsg{Width: p.width, Height: h})
	w := p.total
	if p.pane() {
		w = treeWidth
	}
	p.tree, _ = p.tree.Update(tea.WindowSizeMsg{Width: w, Height: h})
	if pos, ok := p.treePos(); ok {
		p.tree = p.tree.Select(pos)
	}
	p.scroll.Follow()
}

// relay lays the rows out again, the cursor where it was, for rows that changed under it: the threads arrived.
func (p *Page) relay() {
	cur := p.cur
	p.fill()
	p.cur = min(cur, max(len(p.lines)-1, 0))
}

// top is the lines above the scrolling area: the state of the fetch, the summary of the repos and the header of the
// selected file.
func (p *Page) top() []string {
	t := p.theme
	muted := t.Fg(theme.RoleTextMuted)
	e := p.diff.Of(p.id)
	var out []string
	switch {
	case e.Err != nil:
		out = append(out, t.Fg(theme.RoleError).Render(layout.Fit("Diff failed (r to retry): "+e.Err.Error(), p.total)))
	case !e.Loaded:
		out = append(out, muted.Render("Loading…"))
	case len(e.Repos) == 0:
		out = append(out, muted.Render(layout.Fit("No diff yet: the agent attaches it when it marks the task done.", p.total)))
	}
	if len(e.Repos) == 0 {
		return out
	}
	out = append(out, summary(t, e.Repos, p.counts, p.total), "")
	files := p.files()
	if p.sel >= len(files) {
		return out
	}
	f := files[p.sel].file
	of := muted.Render(fmt.Sprintf("%d of %d", p.sel+1, len(files)))
	if p.treeShown() && p.pane() {
		of = ""
	}
	return append(out, layout.Spread(t.Bold(theme.RoleTextStrong).Render(f.Path)+" "+counts(t, f), of, p.total))
}

// summary is the one row above the file header, on the raised background: the files, what changed in all repos and the
// counts of the threads at the left, the newest diff's version and when it was captured at the right, left out where
// both sides do not fit.
func summary(t *theme.Theme, repos []diff.Repo, threads string, width int) string {
	newest := repos[0]
	var a, d, n int
	for _, r := range repos {
		if r.Version > newest.Version || (r.Version == newest.Version && r.At.After(newest.At)) {
			newest = r
		}
		n += len(r.Files)
		for _, f := range r.Files {
			fa, fd := f.Counts()
			a, d = a+fa, d+fd
		}
	}
	on := func(s lipgloss.Style) lipgloss.Style { // each piece has the background: the reset at its end stops one around them
		if t.Plain() {
			return s
		}
		return s.Background(t.Color(theme.RoleBgRaised))
	}
	base, muted := on(lipgloss.NewStyle()), on(t.Fg(theme.RoleTextMuted))
	left := muted.Render("No changes.")
	if n > 0 {
		files := "files"
		if n == 1 {
			files = "file"
		}
		left = base.Render(fmt.Sprintf("%d %s ", n, files)) + on(t.Fg(theme.RoleAdded)).Render("+"+strconv.Itoa(a)) + base.Render(" ") + on(t.Fg(theme.RoleRemoved)).Render("−"+strconv.Itoa(d))
	}
	if threads != "" {
		left += base.Render("   ") + muted.Render(threads)
	}
	right := muted.Render(fmt.Sprintf("diff v%d · %s", newest.Version, newest.At.Local().Format("15:04")))
	gap := width - ansi.StringWidth(left) - ansi.StringWidth(right)
	if gap < 1 {
		right, gap = "", max(width-ansi.StringWidth(left), 0)
	}
	return layout.Fit(left+base.Render(strings.Repeat(" ", gap))+right, width)
}

func counts(t *theme.Theme, f diff.File) string {
	if f.Binary {
		return t.Fg(theme.RoleTextMuted).Render("binary")
	}
	a, r := f.Counts()
	return t.Fg(theme.RoleAdded).Render("+"+strconv.Itoa(a)) + " " + t.Fg(theme.RoleRemoved).Render("-"+strconv.Itoa(r))
}

// phoneWidth is the width under which the page is the phone layout: a key bar of the keys a phone has.
const phoneWidth = 60

func (p *Page) phone() bool { return p.width < phoneWidth }

// back reports whether msg goes back: esc, or b on a phone, which has no esc.
func (p *Page) back(msg tea.KeyPressMsg) bool {
	return key.Matches(msg, p.keys.Back) || p.phone() && key.Matches(msg, p.keys.PhoneBack)
}

// gutterWidth is the width of a line's one number with its space; the sign follows it, still in the gutter.
const gutterWidth = numWidth + 1

// The mix of a role's colour into the page background: behind the code of an added or removed line, and, stronger,
// behind its gutter.
const (
	codeMix   = 12
	gutterMix = 20
)

// tint is the role's colour mixed into the page background, pct percent of it; nil for a plain theme.
func tint(t *theme.Theme, r theme.Role, pct uint32) color.Color {
	if t.Plain() {
		return nil
	}
	mix := func(a, b uint32) uint8 { return uint8((a*pct + b*(100-pct)) / 100 >> 8) }
	ar, ag, ab, _ := t.Color(r).RGBA()
	br, bg, bb, _ := t.Color(theme.RoleBg).RGBA()
	return color.RGBA{mix(ar, br), mix(ag, bg), mix(ab, bb), 255}
}

// recess is the plain, slightly darker background of the side of a side-by-side row that has no line; nil for a
// plain theme.
func recess(t *theme.Theme) color.Color {
	if t.Plain() {
		return nil
	}
	r, g, b, _ := t.Color(theme.RoleBg).RGBA()
	dim := func(c uint32) uint8 { return uint8(c * 88 / 100 >> 8) }
	return color.RGBA{dim(r), dim(g), dim(b), 255}
}

// drow is one row of the viewport, laid out but not yet drawn: only the rows in view are lexed and styled.
type drow struct {
	raw    string // the row as it is drawn, for a header or a message; empty for a line of code
	kind   diff.Kind
	gutter string
	sign   string
	text   string // what this row shows of the line
	line   string // the whole line, tabs expanded, which the lexer needs to see
	off    int    // the runes of line before text
	pair   *drow  // the right side, when this row is the left side of a side-by-side row
	blank  bool   // a side with no line
}

// rows lays the hunks of the selected file out as the rows of the viewport and notes the row each hunk starts at.
// A separator (the unchanged lines before a hunk and its function context), a line and its wrapped rest are cut into rows at the width, so nothing is lost off the right edge.
func (p *Page) rows() []drow {
	p.lines, p.hunks, p.heads, p.ats, p.editEnd = nil, nil, nil, nil, -1
	files := p.files()
	if p.sel >= len(files) {
		return nil
	}
	f := files[p.sel].file
	t := p.theme
	p.path = f.Path
	if f.Binary {
		return []drow{{raw: t.Fg(theme.RoleTextMuted).Render("Binary file.")}}
	}
	w := max(p.width-gutterWidth-2, 1)
	out := p.loadThreads(files[p.sel])
	var head, first int
	open := func(i, n int) []drow { // the separator in front of hunk i, which is at row n; its lines start here
		head, first = n, len(p.lines)
		return p.separator(f.Hunks, i)
	}
	shut := func() { // a hunk with no line on the cursor's side has nothing to move to
		if len(p.lines) > first {
			p.heads, p.hunks = append(p.heads, head), append(p.hunks, first)
		}
	}
	if p.sbs() {
		return p.sideRows(f, out, open, shut)
	}
	for i, h := range f.Hunks {
		out = append(out, open(i, len(out))...)
		for _, l := range h.Lines {
			p.lines, p.ats = append(p.lines, len(out)), append(p.ats, l.At)
			sign := sign(l.Kind)
			gutter := fmt.Sprintf("%4s ", num(max(l.New, l.Old)))
			text := strings.ReplaceAll(l.Text, "\t", "    ")
			off := 0
			for i, r := range wrap(text, w) {
				g, sg := gutter, sign
				if i > 0 {
					g, sg = strings.Repeat(" ", gutterWidth), "↪"
				}
				out = append(out, drow{kind: l.Kind, gutter: g, sign: sg, text: r, line: text, off: off})
				off += utf8.RuneCountInString(r)
			}
			out = p.withEditor(append(out, p.under(l.At, 0, 0)...), l.At, 0, 0)
		}
		shut()
	}
	return out
}

func plural(n int) string {
	if n == 1 {
		return "line"
	}
	return "lines"
}

// funcContext is what git writes after the range of a hunk header, "@@ -1,3 +1,4 @@ func main", or "".
func funcContext(h string) string {
	if i := strings.Index(h[min(2, len(h)):], "@@"); i >= 0 {
		return strings.TrimSpace(h[min(2, len(h))+i+2:])
	}
	return ""
}

// separator is the rows in front of hunk i: how many lines the diff leaves out since the hunk before it, and the
// function git put the hunk in, on one muted row across the width. The first hunk has only its function, and no
// row when it has none; the range of the hunk header is shown nowhere.
func (p *Page) separator(hs []diff.Hunk, i int) []drow {
	var sep []string
	n := diff.Before(hs[i])
	if i > 0 {
		n = diff.Gap(hs[i-1], hs[i])
	}
	if n > 0 {
		sep = append(sep, fmt.Sprintf("⋯ %d unchanged %s", n, plural(n)))
	}
	if c := funcContext(hs[i].Header); c != "" {
		sep = append(sep, c)
	}
	var out []drow
	for _, r := range wrap(strings.Join(sep, " · "), p.width-1) {
		if r == "" {
			continue
		}
		row := " " + r
		if !p.theme.Plain() {
			st := lipgloss.NewStyle().Background(p.theme.Color(theme.RoleDiffHunk)).Foreground(p.theme.Color(theme.RoleTextMuted))
			row = st.Render(row + strings.Repeat(" ", max(p.width-ansi.StringWidth(row), 0)))
		}
		out = append(out, drow{raw: row})
	}
	return out
}

// codeWidth is the cells of code on a side: the rows of a side leave a cell for the cursor and two between the
// sides (with the next side's cursor cell, the 3-cell gap), and SideBySide is given the width less the two that its numbers and signs do not count.
func (p *Page) codeWidth() int { return max((p.width-4)/2-numWidth-2, 1) }

// sideWidth is the cells of a side: the cursor, the number, a space, the sign and the code.
func (p *Page) sideWidth() int { return p.codeWidth() + numWidth + 3 }

// sign is the mark in front of a line of code.
func sign(k diff.Kind) string {
	switch k {
	case diff.Add:
		return "+"
	case diff.Del:
		return "-"
	}
	return " "
}

// sideRow is row i of a cell of a side-by-side row.
func sideRow(c Cell, i int) drow {
	if c.Blank() || i >= len(c.Text) {
		return drow{blank: true}
	}
	r := drow{kind: c.Kind, gutter: fmt.Sprintf("%4s ", num(c.Num)), sign: sign(c.Kind), text: c.Text[i], line: strings.Join(c.Text, "")}
	if i > 0 {
		r.gutter, r.sign = strings.Repeat(" ", numWidth+1), "↪"
	}
	for _, t := range c.Text[:i] {
		r.off += utf8.RuneCountInString(t)
	}
	return r
}

// sideRows lays the rows of SideBySide out as rows of the viewport: a row of code is its left side with the right
// side as its pair, as many screen rows as the taller side wraps to. The cursor moves over the lines of its side.
func (p *Page) sideRows(f diff.File, out []drow, open func(int, int) []drow, shut func()) []drow {
	rows := SideBySide(f.Hunks, p.width-3)
	var has [2]bool
	for _, r := range rows {
		has[0], has[1] = has[0] || !r.Left.Blank(), has[1] || !r.Right.Blank()
	}
	if !has[p.side] {
		p.side = 1 - p.side
	}
	hunk := -1
	for _, r := range rows {
		if r.Header != "" {
			if hunk++; hunk > 0 {
				shut()
			}
			out = append(out, open(hunk, len(out))...)
			continue
		}
		if !([2]Cell{r.Left, r.Right}[p.side]).Blank() {
			p.lines, p.ats = append(p.lines, len(out)), append(p.ats, [2]Cell{r.Left, r.Right}[p.side].At)
		}
		for n := range r.Height {
			l, rt := sideRow(r.Left, n), sideRow(r.Right, n)
			l.pair = &rt
			out = append(out, l)
		}
		if r.Left.Kind == diff.Del {
			out = p.withEditor(append(out, p.under(r.Left.At, 0, 1)...), r.Left.At, 0, 1)
		}
		out = p.withEditor(append(out, p.under(r.Right.At, 1, 1)...), r.Right.At, 1, 1)
	}
	shut()
	return out
}

// draw is row i drawn: a line of code on its band, its number and sign on the gutter, with the highlighting over the tint. A side-by-side row is its
// two sides with a gap between, the cursor on the side it is on.
func (p *Page) draw(r drow, cursor bool) string {
	if r.pair == nil {
		return p.drawSide(r, cursor, p.width)
	}
	w := p.sideWidth()
	left, right := p.drawSide(r, cursor && p.side == 0, w), p.drawSide(*r.pair, cursor && p.side == 1, w)
	return left + strings.Repeat(" ", max(w-ansi.StringWidth(left), 0)+2) + right
}

// drawSide is a line of code in w cells, or a header or message as it is.
func (p *Page) drawSide(r drow, cursor bool, w int) string {
	t := p.theme
	if r.blank {
		if c := recess(t); c != nil {
			return lipgloss.NewStyle().Background(c).Render(strings.Repeat(" ", w))
		}
	}
	if r.raw != "" || r.blank {
		return r.raw
	}
	mark := " "
	if cursor {
		mark = "▸"
	}
	if t.Plain() {
		return mark + r.gutter + r.sign + r.text
	}
	role, band, gutter := theme.RoleText, lipgloss.NewStyle(), lipgloss.NewStyle().Background(t.Color(theme.RoleBgRaised))
	switch r.kind {
	case diff.Add:
		role = theme.RoleAdded
	case diff.Del:
		role = theme.RoleRemoved
	}
	if r.kind != diff.Context {
		band, gutter = band.Background(tint(t, role, codeMix)), gutter.Background(tint(t, role, gutterMix))
	}
	gutter = gutter.Foreground(t.Color(theme.RoleLineNumber))
	_, rest := take(highlight.Line(p.path, r.line), r.off)
	cut, _ := take(rest, utf8.RuneCountInString(r.text))
	row := band.Foreground(t.Color(theme.RoleBrand)).Render(mark) + gutter.Render(r.gutter+r.sign) + code(t, band, cut)
	if r.kind != diff.Context {
		row += band.Render(strings.Repeat(" ", max(w-ansi.StringWidth(mark+r.gutter+r.sign+r.text), 0)))
	}
	return row
}

// code draws spans on the band, each in the colour of its role: the highlighting sits over the tint.
func code(t *theme.Theme, band lipgloss.Style, spans []highlight.Span) string {
	var b strings.Builder
	for _, s := range spans {
		b.WriteString(band.Foreground(t.Color(s.Role)).Italic(s.Italic).Render(s.Text))
	}
	return b.String()
}

// take splits the first n runes off the spans.
func take(spans []highlight.Span, n int) (head, rest []highlight.Span) {
	for i, s := range spans {
		k := utf8.RuneCountInString(s.Text)
		if k <= n {
			head, n = append(head, s), n-k
			continue
		}
		if n > 0 {
			r := []rune(s.Text)
			head = append(head, highlight.Span{Text: string(r[:n]), Role: s.Role, Italic: s.Italic})
			s.Text = string(r[n:])
		}
		return head, append([]highlight.Span{s}, spans[i+1:]...)
	}
	return head, nil
}

// wrap breaks s into rows of at most w cells; an empty s is one empty row.
func wrap(s string, w int) []string { return strings.Split(ansi.Hardwrap(s, w, true), "\n") }

func num(n int) string {
	if n == 0 {
		return ""
	}
	return strconv.Itoa(n)
}

// layout draws the rows near the cursor that are not drawn yet, and scrolls so the cursor is in view. The cursor
// keeps the rows in view within a page of it, so those are the rows that can be seen.
func (p *Page) layout() {
	if len(p.laid) == 0 || len(p.lines) == 0 {
		return
	}
	row, end := p.lines[p.cur], len(p.laid)-1
	if p.cur+1 < len(p.lines) {
		end = p.lines[p.cur+1] - 1
	}
	span := max(p.height, 1)
	for n := max(row-span, 0); n <= min(end+span, len(p.laid)-1); n++ {
		if p.drawn[n] == "" {
			p.drawn[n] = p.draw(p.laid[n], false)
		}
	}
	shown := slices.Clone(p.drawn)
	shown[row] = p.draw(p.laid[row], true)
	if p.mark >= 0 && p.mark < len(p.lines) {
		lo, hi := p.selection()
		for _, r := range p.lines[lo : hi+1] {
			shown[r] = p.draw(p.laid[r], true)
		}
	}
	if p.edit != nil && p.editEnd > end {
		end = p.editEnd
	}
	from := row
	if i, ok := slices.BinarySearch(p.hunks, p.cur); ok {
		from = p.heads[i]
	}
	p.scroll.Layout(strings.Join(shown, "\n"), scroll.Selection{ID: fmt.Sprintf("%d/%d/%d", p.sel, p.side, p.cur), From: from, To: end})
}

// View is the summary, the file header and the rows in view as Update drew them; it changes nothing.
func (p *Page) View() string {
	switch {
	case p.treeShown() && p.pane():
		tree := p.tree.View(p.theme)
		if p.fullscreen && !p.treeKeys && !p.theme.Plain() {
			tree = dim(tree) // the rows have the keys: the tree's cursor is dim
		}
		return strings.Join(append(p.top(), layout.SideBySide(tree, p.scroll.View(), treeWidth, p.width, p.theme.Fg(theme.RoleTextFaint).Render("│"))), "\n")
	case p.treeShown():
		return strings.Join(append(p.top(), p.tree.View(p.theme)), "\n")
	}
	return strings.Join(append(p.top(), p.scroll.View()), "\n")
}
