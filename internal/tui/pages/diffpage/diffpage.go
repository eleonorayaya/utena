// Package diffpage is the page of the diff of one task: its files grouped by repo, and the hunks of the selected
// one.
package diffpage

import (
	"fmt"
	"image/color"
	"strconv"
	"strings"
	"unicode/utf8"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/eleonorayaya/utena/internal/tui/common"
	"github.com/eleonorayaya/utena/internal/tui/highlight"
	"github.com/eleonorayaya/utena/internal/tui/keymap"
	"github.com/eleonorayaya/utena/internal/tui/layout"
	"github.com/eleonorayaya/utena/internal/tui/store/diff"
	"github.com/eleonorayaya/utena/internal/tui/theme"
)

// maxList is the most lines of the file list the page shows above the hunks; the list scrolls with the selection.
const maxList = 6

// Page shows the diff of one item.
type Page struct {
	keys    keys
	diff    *diff.Store
	theme   *theme.Theme
	id      string
	width   int
	height  int
	sel     int // the selected file, counted over the files of all repos
	view    viewport.Model
	path    string   // the selected file's path, which names its lexer
	laid    []drow   // the rows of the selected file
	drawn   []string // laid[i] drawn, once it has been in view; "" before
	hunks   []int    // the row of the viewport each hunk of the selected file starts at
	bracket rune     // "[" or "]" typed and waiting for its f or c, else 0
}

// New is the page of the diff of the item with this ID; it reads d and draws with t.
func New(id string, d *diff.Store, t *theme.Theme) *Page {
	return &Page{keys: defaultKeys(), diff: d, theme: t, id: id, view: viewport.New()}
}

func (p *Page) Title() string { return "Diff " + p.id }

func (p *Page) Keys() keymap.KeyMap {
	k := []key.Binding{p.keys.Next, p.keys.Prev, p.keys.NextHunk, p.keys.PrevHunk, p.keys.PageUp, p.keys.PageDown, p.keys.Back}
	if p.diff.Of(p.id).Err != nil {
		k = []key.Binding{p.keys.Retry, p.keys.Back}
	}
	return keymap.PageKeys{Short: k, Full: [][]key.Binding{{p.keys.Next, p.keys.Prev, p.keys.NextHunk, p.keys.PrevHunk, p.keys.PageUp, p.keys.PageDown, p.keys.Retry, p.keys.Back}}}
}

// Init asks for the diff.
func (p *Page) Init() tea.Cmd { return p.fetch() }

func (p *Page) Focused() bool { return false }

// Update applies the message, then draws the rows now in view, so View only reads.
func (p *Page) Update(msg tea.Msg) (common.Page, tea.Cmd) {
	page, cmd := p.update(msg)
	p.drawVisible()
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
		}
	}
	var cmd tea.Cmd
	p.view, cmd = p.view.Update(msg)
	return p, cmd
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

// hunk scrolls to the next hunk header below the top row, or to the closest one above it when d is -1.
func (p *Page) hunk(d int) {
	top := p.view.YOffset()
	if d > 0 {
		for _, r := range p.hunks {
			if r > top {
				p.view.SetYOffset(r)
				return
			}
		}
		return
	}
	for i := len(p.hunks) - 1; i >= 0; i-- {
		if p.hunks[i] < top {
			p.view.SetYOffset(p.hunks[i])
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

// fill sizes the viewport for what is above it and puts the selected file's hunks into it, from the top.
func (p *Page) fill() {
	p.view.SetWidth(p.width)
	p.view.SetHeight(max(p.height-len(p.top()), 1))
	p.laid = p.rows()
	p.drawn = make([]string, len(p.laid))
	p.view.SetContentLines(p.drawn)
	p.view.GotoTop()
}

// row is one line of the list: a repo's heading, or one of its files.
type row struct {
	text string
	file int // the file's number, -1 for a heading
}

// top is the lines above the viewport: the state of the fetch, then the list of files under their repos.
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
	var rows []row
	n := 0
	for _, r := range e.Repos {
		rows = append(rows, row{t.Bold(theme.RoleTextStrong).Render(layout.Fit(repoLine(r), p.width)), -1})
		if len(r.Files) == 0 {
			rows = append(rows, row{muted.Render("  No changes."), -1})
		}
		for _, f := range r.Files {
			line := layout.Spread("  "+t.Fg(theme.RoleText).Render(f.Path), counts(t, f), p.width)
			if n == p.sel {
				line = layout.Spread("▸ "+t.Bold(theme.RoleTextStrong).Render(f.Path), counts(t, f), p.width)
				if !t.Plain() {
					line = lipgloss.NewStyle().Background(t.Color(theme.RoleBgRaised)).Render(layout.PadRight(line, p.width))
				}
			}
			rows = append(rows, row{line, n})
			n++
		}
	}
	if len(rows) == 0 {
		return out
	}
	at := 0
	for i, r := range rows {
		if r.file == p.sel {
			at = i
		}
	}
	first := min(max(at-maxList/2, 0), max(len(rows)-maxList, 0))
	for _, r := range rows[first:min(first+maxList, len(rows))] {
		out = append(out, r.text)
	}
	return append(out, "")
}

// repoLine heads a repo's files: its name, what it is compared against, and which version of the diff this is.
func repoLine(r diff.Repo) string {
	s := r.Name + ": "
	if r.Base != "" || r.Head != "" {
		s += r.Base + " → " + r.Head + ", "
	}
	return s + fmt.Sprintf("version %d, captured %s", r.Version, r.At.Local().Format("2006-01-02 15:04"))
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
	p.hunks = nil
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
	w := max(p.width-gutterWidth-1, 1)
	var out []drow
	for _, h := range f.Hunks {
		p.hunks = append(p.hunks, len(out))
		for _, r := range wrap(h.Header, p.width) {
			out = append(out, drow{raw: t.Fg(theme.RoleTextMuted).Render(r)})
		}
		for _, l := range h.Lines {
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

// draw is row i drawn: a line of code on its band, with the highlighting over the tint.
func (p *Page) draw(r drow) string {
	if r.raw != "" {
		return r.raw
	}
	t := p.theme
	if t.Plain() {
		return r.gutter + r.sign + r.text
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
	row := band.Foreground(t.Color(theme.RoleTextFaint)).Render(r.gutter) + band.Foreground(t.Color(role)).Render(r.sign) + code(t, band, cut)
	if r.kind != diff.Context {
		row += band.Render(strings.Repeat(" ", max(p.width-ansi.StringWidth(r.gutter+r.sign+r.text), 0)))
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

// drawVisible draws the rows in view that are not drawn yet.
func (p *Page) drawVisible() {
	top := p.view.YOffset()
	for n := top; n < min(top+p.view.Height(), len(p.laid)); n++ {
		if p.drawn[n] == "" {
			p.drawn[n] = p.draw(p.laid[n])
		}
	}
}

// View is the list and the rows in view as Update drew them; it changes nothing.
func (p *Page) View() string {
	top := p.view.YOffset()
	lines := make([]string, p.view.Height())
	for i := range lines {
		if n := top + i; n < len(p.laid) {
			lines[i] = p.drawn[n]
		}
	}
	return strings.Join(append(p.top(), lines...), "\n")
}
