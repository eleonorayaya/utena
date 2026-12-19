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

	"github.com/eleonorayaya/utena/internal/tui/common"
	"github.com/eleonorayaya/utena/internal/tui/components/scroll"
	"github.com/eleonorayaya/utena/internal/tui/highlight"
	"github.com/eleonorayaya/utena/internal/tui/keymap"
	"github.com/eleonorayaya/utena/internal/tui/layout"
	"github.com/eleonorayaya/utena/internal/tui/store/diff"
	"github.com/eleonorayaya/utena/internal/tui/theme"
)

// Page shows the diff of one item.
type Page struct {
	keys    keys
	diff    *diff.Store
	theme   *theme.Theme
	id      string
	width   int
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
	bracket rune     // "[" or "]" typed and waiting for its f or c, else 0
}

// New is the page of the diff of the item with this ID; it reads d and draws with t.
func New(id string, d *diff.Store, t *theme.Theme) *Page {
	return &Page{keys: defaultKeys(), diff: d, theme: t, id: id, scroll: scroll.New()}
}

func (p *Page) Title() string { return "Diff " + p.id }

func (p *Page) Keys() keymap.KeyMap {
	pg := p.scroll.Keys()
	k := append([]key.Binding{p.keys.Down, p.keys.Up, p.keys.Next, p.keys.Prev, p.keys.NextHunk, p.keys.PrevHunk}, pg...)
	k = append(k, p.keys.Back)
	if p.diff.Of(p.id).Err != nil {
		k = []key.Binding{p.keys.Retry, p.keys.Back}
	}
	return keymap.PageKeys{Short: k, Full: [][]key.Binding{append(k[:len(k):len(k)], p.keys.Retry)}}
}

// Init asks for the diff.
func (p *Page) Init() tea.Cmd { return p.fetch() }

func (p *Page) Focused() bool { return false }

// Update applies the message, then draws the rows near the cursor and scrolls to it, so View only reads.
func (p *Page) Update(msg tea.Msg) (common.Page, tea.Cmd) {
	page, cmd := p.update(msg)
	p.layout()
	return page, cmd
}

func (p *Page) update(msg tea.Msg) (common.Page, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		p.width, p.height = msg.Width, msg.Height
		p.fill()
		return p, nil
	case diff.Fetched:
		p.sel = min(p.sel, max(len(p.files())-1, 0))
		p.fill()
		return p, nil
	case tea.KeyPressMsg:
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
		switch {
		case key.Matches(msg, p.keys.Back):
			return p, func() tea.Msg { return common.PopMsg{} }
		case key.Matches(msg, p.keys.Retry):
			return p, p.fetch()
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
		case key.Matches(msg, p.scroll.Keys()[0]):
			p.step(-p.page())
		case key.Matches(msg, p.scroll.Keys()[1]):
			p.step(p.page())
		}
	}
	return p, nil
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
	p.laid = p.rows()
	p.drawn = make([]string, len(p.laid))
	p.cur = 0
	p.scroll.Update(tea.WindowSizeMsg{Width: p.width, Height: p.height - len(p.top())})
	p.scroll.Follow()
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
		out = append(out, t.Fg(theme.RoleError).Render(layout.Fit("Diff failed (r to retry): "+e.Err.Error(), p.width)))
	case !e.Loaded:
		out = append(out, muted.Render("Loading…"))
	case len(e.Repos) == 0:
		out = append(out, muted.Render(layout.Fit("No diff yet: the agent attaches it when it marks the task done.", p.width)))
	}
	if len(e.Repos) == 0 {
		return out
	}
	out = append(out, t.Bold(theme.RoleTextStrong).Render(layout.Fit(title(p.id, e.Repos), p.width)))
	for _, r := range e.Repos {
		out = append(out, layout.Fit(repoLine(t, r), p.width))
	}
	files := p.files()
	if p.sel >= len(files) {
		return out
	}
	f := files[p.sel].file
	return append(out, layout.Spread(t.Bold(theme.RoleTextStrong).Render(f.Path)+" "+counts(t, f), muted.Render(fmt.Sprintf("%d of %d", p.sel+1, len(files))), p.width))
}

// title names the item and the newest diff of its repos, and when that was captured.
func title(id string, repos []diff.Repo) string {
	newest := repos[0]
	for _, r := range repos {
		if r.Version > newest.Version || (r.Version == newest.Version && r.At.After(newest.At)) {
			newest = r
		}
	}
	return fmt.Sprintf("Diff %s · diff v%d · captured %s", id, newest.Version, newest.At.Local().Format("2006-01-02 15:04"))
}

// repoLine is a repo's row of the summary: its name, what it is compared against, what changed and in how many files.
func repoLine(t *theme.Theme, r diff.Repo) string {
	s := r.Name
	if r.Base != "" || r.Head != "" {
		s += ": " + r.Base + " → " + r.Head
	}
	if len(r.Files) == 0 {
		return s + "  " + t.Fg(theme.RoleTextMuted).Render("No changes.")
	}
	var a, d int
	for _, f := range r.Files {
		fa, fd := f.Counts()
		a, d = a+fa, d+fd
	}
	return s + "  " + t.Fg(theme.RoleAdded).Render("+"+strconv.Itoa(a)) + " " + t.Fg(theme.RoleRemoved).Render("-"+strconv.Itoa(d)) +
		t.Fg(theme.RoleTextMuted).Render(fmt.Sprintf("  %d files", len(r.Files)))
}

func counts(t *theme.Theme, f diff.File) string {
	if f.Binary {
		return t.Fg(theme.RoleTextMuted).Render("binary")
	}
	a, r := f.Counts()
	return t.Fg(theme.RoleAdded).Render("+"+strconv.Itoa(a)) + " " + t.Fg(theme.RoleRemoved).Render("-"+strconv.Itoa(r))
}

// gutterWidth is the width of the old and new line numbers with their spaces.
const gutterWidth = 10

// tint is the band behind an added or removed line: the role's colour mixed into the page background, a quarter
// of it; nil for a plain theme.
func tint(t *theme.Theme, r theme.Role) color.Color {
	if t.Plain() {
		return nil
	}
	mix := func(a, b uint32) uint8 { return uint8((a*1 + b*3) / 4 >> 8) }
	ar, ag, ab, _ := t.Color(r).RGBA()
	br, bg, bb, _ := t.Color(theme.RoleBg).RGBA()
	return color.RGBA{mix(ar, br), mix(ag, bg), mix(ab, bb), 255}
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
}

// rows lays the hunks of the selected file out as the rows of the viewport and notes the row each hunk starts at.
// A header, a line and its wrapped rest are cut into rows at the width, so nothing is lost off the right edge.
func (p *Page) rows() []drow {
	p.lines, p.hunks, p.heads = nil, nil, nil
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
	var out []drow
	for i, h := range f.Hunks {
		if i > 0 {
			if n := diff.Gap(f.Hunks[i-1], h); n > 0 {
				out = append(out, drow{raw: " " + t.Fg(theme.RoleTextFaint).Render(layout.Fit(fmt.Sprintf("⋯ %d unchanged %s", n, plural(n)), p.width-1))})
			}
		}
		p.heads = append(p.heads, len(out))
		p.hunks = append(p.hunks, len(p.lines))
		out = append(out, p.header(h.Header)...)
		for _, l := range h.Lines {
			p.lines = append(p.lines, len(out))
			sign := " "
			switch l.Kind {
			case diff.Add:
				sign = "+"
			case diff.Del:
				sign = "-"
			}
			gutter := fmt.Sprintf("%4s %4s ", num(l.Old), num(l.New))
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
		}
	}
	return out
}

func plural(n int) string {
	if n == 1 {
		return "line"
	}
	return "lines"
}

// header is a hunk header cut into rows: the range "@@ -1,3 +1,4 @@" muted, the function context after it in the
// text colour.
func (p *Page) header(h string) []drow {
	t := p.theme
	cut := len(h)
	if i := strings.Index(h[min(2, len(h)):], "@@"); i >= 0 {
		cut = min(i+5, len(h)) // the range and the space after it
	}
	var out []drow
	off := 0
	for _, r := range wrap(h, p.width-1) {
		k := min(max(cut-off, 0), len(r))
		out = append(out, drow{raw: " " + t.Fg(theme.RoleTextMuted).Render(r[:k]) + t.Fg(theme.RoleText).Render(r[k:])})
		off += len(r)
	}
	return out
}

// draw is row i drawn: a line of code on its band, with the highlighting over the tint.
func (p *Page) draw(r drow, cursor bool) string {
	if r.raw != "" {
		return r.raw
	}
	t := p.theme
	mark := " "
	if cursor {
		mark = "▸"
	}
	if t.Plain() {
		return mark + r.gutter + r.sign + r.text
	}
	role, band := theme.RoleText, lipgloss.NewStyle()
	switch r.kind {
	case diff.Add:
		role = theme.RoleAdded
	case diff.Del:
		role = theme.RoleRemoved
	}
	if c := tint(t, role); c != nil && r.kind != diff.Context {
		band = band.Background(c)
	}
	_, rest := take(highlight.Line(p.path, r.line), r.off)
	cut, _ := take(rest, utf8.RuneCountInString(r.text))
	row := band.Foreground(t.Color(theme.RoleBrand)).Render(mark) + band.Foreground(t.Color(theme.RoleTextFaint)).Render(r.gutter) + band.Foreground(t.Color(role)).Render(r.sign) + code(t, band, cut)
	if r.kind != diff.Context {
		row += band.Render(strings.Repeat(" ", max(p.width-ansi.StringWidth(mark+r.gutter+r.sign+r.text), 0)))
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
	if len(p.laid) == 0 {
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
	from := row
	if i, ok := slices.BinarySearch(p.hunks, p.cur); ok {
		from = p.heads[i]
	}
	p.scroll.Layout(strings.Join(shown, "\n"), scroll.Selection{ID: fmt.Sprintf("%d/%d", p.sel, p.cur), From: from, To: end})
}

// View is the summary, the file header and the rows in view as Update drew them; it changes nothing.
func (p *Page) View() string {
	return strings.Join(append(p.top(), p.scroll.View()), "\n")
}
