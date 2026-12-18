// Package diffpage is the page of the diff of one task: its files grouped by repo, and the hunks of the selected
// one.
package diffpage

import (
	"fmt"
	"strconv"
	"strings"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"

	"github.com/eleonorayaya/utena/internal/tui/common"
	"github.com/eleonorayaya/utena/internal/tui/keymap"
	"github.com/eleonorayaya/utena/internal/tui/layout"
	"github.com/eleonorayaya/utena/internal/tui/store/diff"
	"github.com/eleonorayaya/utena/internal/tui/theme"
)

// maxList is the most lines of the file list the page shows above the hunks; the list scrolls with the selection.
const maxList = 6

// Page shows the diff of one item.
type Page struct {
	keys   keys
	diff   *diff.Store
	theme  *theme.Theme
	id     string
	width  int
	height int
	sel    int // the selected file, counted over the files of all repos
	view   viewport.Model
}

// New is the page of the diff of the item with this ID; it reads d and draws with t.
func New(id string, d *diff.Store, t *theme.Theme) *Page {
	return &Page{keys: defaultKeys(), diff: d, theme: t, id: id, view: viewport.New()}
}

func (p *Page) Title() string { return "Diff " + p.id }

func (p *Page) Keys() keymap.KeyMap {
	k := []key.Binding{p.keys.Next, p.keys.Prev, p.keys.Back}
	if p.diff.Of(p.id).Err != nil {
		k = []key.Binding{p.keys.Retry, p.keys.Back}
	}
	return keymap.PageKeys{Short: k, Full: [][]key.Binding{{p.keys.Next, p.keys.Prev, p.keys.Retry, p.keys.Back}}}
}

// Init asks for the diff.
func (p *Page) Init() tea.Cmd { return p.fetch() }

func (p *Page) Focused() bool { return false }

func (p *Page) Update(msg tea.Msg) (common.Page, tea.Cmd) {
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
	p.view.SetContent(p.hunks())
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
		rows = append(rows, row{muted.Render(layout.Fit(fmt.Sprintf("%s: as of work done, version %d, %s", r.Name, r.Version, r.At.Local().Format("2006-01-02 15:04")), p.width)), -1})
		if len(r.Files) == 0 {
			rows = append(rows, row{muted.Render("  No changes."), -1})
		}
		for _, f := range r.Files {
			mark, name := "  ", t.Fg(theme.RoleText)
			if n == p.sel {
				mark, name = "▸ ", t.Bold(theme.RoleTextStrong)
			}
			rows = append(rows, row{layout.Spread(mark+name.Render(f.Path), counts(t, f), p.width), n})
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

func counts(t *theme.Theme, f diff.File) string {
	if f.Binary {
		return t.Fg(theme.RoleTextMuted).Render("binary")
	}
	a, r := f.Counts()
	return t.Fg(theme.RoleAdded).Render("+"+strconv.Itoa(a)) + " " + t.Fg(theme.RoleRemoved).Render("-"+strconv.Itoa(r))
}

// hunks draws the hunks of the selected file: the @@ line, then each line with its old and new numbers and its
// sign, an added line in the added role and a removed one in the removed role.
func (p *Page) hunks() string {
	files := p.files()
	if p.sel >= len(files) {
		return ""
	}
	f := files[p.sel].file
	t := p.theme
	if f.Binary {
		return t.Fg(theme.RoleTextMuted).Render("Binary file.")
	}
	var out []string
	for _, h := range f.Hunks {
		out = append(out, t.Fg(theme.RoleHeading).Render(layout.Fit(h.Header, p.width)))
		for _, l := range h.Lines {
			sign, style := " ", t.Fg(theme.RoleText)
			switch l.Kind {
			case diff.Add:
				sign, style = "+", t.Fg(theme.RoleAdded)
			case diff.Del:
				sign, style = "-", t.Fg(theme.RoleRemoved)
			}
			gutter := fmt.Sprintf("%4s %4s ", num(l.Old), num(l.New))
			text := strings.ReplaceAll(l.Text, "\t", "    ")
			out = append(out, t.Fg(theme.RoleTextFaint).Render(gutter)+style.Render(layout.Fit(sign+text, max(p.width-len(gutter), 1))))
		}
	}
	return strings.Join(out, "\n")
}

func num(n int) string {
	if n == 0 {
		return ""
	}
	return strconv.Itoa(n)
}

func (p *Page) View() string {
	return strings.Join(append(p.top(), p.view.View()), "\n")
}
