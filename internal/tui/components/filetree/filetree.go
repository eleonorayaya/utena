// Package filetree is the list of the files of a diff: one section per repo (no repo row for a single repo), its directories folded into one row
// when a directory holds only another (a/b/), and under them the files with their +/- counts and a mark with the
// number of comments. The cursor moves over the files; a repo or directory row is a heading, and a blank row separates directories.
package filetree

import (
	"slices"
	"strconv"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/eleonorayaya/utena/internal/tui/components/row"
	"github.com/eleonorayaya/utena/internal/tui/keymap"
	"github.com/eleonorayaya/utena/internal/tui/layout"
	"github.com/eleonorayaya/utena/internal/tui/theme"
)

// File is a changed file: its path inside the repo, its counts and the comments on it.
type File struct {
	Path           string
	Added, Removed int
	Comments       int
}

// Repo is a repo of the diff and its changed files.
type Repo struct {
	Name  string
	Files []File
}

// Pos is a file by the index of its repo and the index of the file in that repo.
type Pos struct{ Repo, File int }

type line struct {
	depth          int
	text           string
	kind           kind
	added, removed int
	comments       int
	at             Pos
}

type kind int

const (
	repoRow kind = iota
	dirRow
	fileRow
	blankRow
)

type node struct {
	name  string
	dirs  []*node
	files []int
}

// Model is the tree: give it the repos with SetRepos and the size with a tea.WindowSizeMsg, then ask for the View.
type Model struct {
	repos    []Repo
	lines    []line
	cursor   int
	top      int
	height   int
	width    int
	up, down key.Binding
}

// New is an empty tree.
func New() Model {
	return Model{up: keymap.Bind("k", "up", "k", "up"), down: keymap.Bind("j", "down", "j", "down")}
}

// Keys are the keys that move the cursor.
func (m Model) Keys() []key.Binding { return []key.Binding{m.up, m.down} }

// SetRepos replaces the repos. The cursor stays on the same file when it is still there, else on the first.
func (m Model) SetRepos(repos []Repo) Model {
	was, had := m.Selected()
	var path string
	if had {
		path = m.repos[was.Repo].Files[was.File].Path
	}
	m.repos, m.lines = repos, build(repos)
	m.cursor = firstFile(m.lines)
	if had {
		for i, l := range m.lines {
			if l.kind == fileRow && l.at.Repo == was.Repo && repos[l.at.Repo].Files[l.at.File].Path == path {
				m.cursor = i
			}
		}
	}
	return m.scrolled()
}

// Selected is the file under the cursor; false when the tree has no files.
func (m Model) Selected() (Pos, bool) {
	if m.cursor < 0 || m.cursor >= len(m.lines) {
		return Pos{}, false
	}
	return m.lines[m.cursor].at, true
}

// Select puts the cursor on a file; a file that is not there leaves it where it is.
func (m Model) Select(p Pos) Model {
	for i, l := range m.lines {
		if l.kind == fileRow && l.at == p {
			m.cursor = i
		}
	}
	return m.scrolled()
}

// Update takes the size from a tea.WindowSizeMsg and moves the cursor with j and k.
func (m Model) Update(msg tea.Msg) (Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
	case tea.KeyPressMsg:
		switch {
		case key.Matches(msg, m.up):
			m.cursor = m.step(-1)
		case key.Matches(msg, m.down):
			m.cursor = m.step(1)
		}
	}
	return m.scrolled(), nil
}

func (m Model) step(d int) int {
	for i := m.cursor + d; i >= 0 && i < len(m.lines); i += d {
		if m.lines[i].kind == fileRow {
			return i
		}
	}
	return m.cursor
}

func (m Model) scrolled() Model {
	if m.height <= 0 {
		m.top = 0
		return m
	}
	start := m.cursor
	for start > 0 && m.lines[start-1].kind != fileRow {
		start--
	}
	switch {
	case start < m.top:
		m.top = start
	case m.cursor >= m.top+m.height:
		m.top = m.cursor - m.height + 1
	}
	m.top = max(min(m.top, len(m.lines)-m.height), 0)
	return m
}

// View draws the rows that fit the height, each at most the width.
func (m Model) View(t *theme.Theme) string {
	end := len(m.lines)
	if m.height > 0 {
		end = min(m.top+m.height, end)
	}
	out := make([]string, 0, end-m.top)
	for i := m.top; i < end; i++ {
		out = append(out, m.draw(t, i))
	}
	return strings.Join(out, "\n")
}

func (m Model) draw(t *theme.Theme, i int) string {
	l := m.lines[i]
	sel := i == m.cursor
	pad := strings.Repeat(" ", l.depth)
	var left, right string
	switch l.kind {
	case repoRow:
		left = row.Bar(t, false) + t.Bold(theme.RoleTextStrong).Render(l.text)
		right = counts(t, l.added, l.removed)
	case blankRow:
		return ""
	case dirRow:
		left = row.Bar(t, false) + pad + t.Fg(theme.RoleTextMuted).Render(l.text)
	default:
		left = row.Bar(t, sel) + pad + row.Title(t, sel, theme.RoleText).Render(l.text)
		right = counts(t, l.added, l.removed)
		if l.comments > 0 {
			right = t.Fg(theme.RoleMark).Render("● "+strconv.Itoa(l.comments)) + " " + right
		}
	}
	return layout.Spread(left, right, m.width)
}

func counts(t *theme.Theme, added, removed int) string {
	return t.Fg(theme.RoleAdded).Render("+"+strconv.Itoa(added)) + " " + t.Fg(theme.RoleRemoved).Render("−"+strconv.Itoa(removed))
}

func firstFile(lines []line) int {
	for i, l := range lines {
		if l.kind == fileRow {
			return i
		}
	}
	return -1
}

func build(repos []Repo) []line {
	var out []line
	for ri, r := range repos {
		depth := 0
		if len(repos) > 1 {
			head := line{kind: repoRow, text: r.Name}
			for _, f := range r.Files {
				head.added += f.Added
				head.removed += f.Removed
			}
			out = append(out, head)
			depth = 1
		}
		root := &node{}
		for fi, f := range r.Files {
			dir, _ := splitPath(f.Path)
			n := root
			for _, part := range dir {
				i := slices.IndexFunc(n.dirs, func(d *node) bool { return d.name == part })
				if i < 0 {
					n.dirs = append(n.dirs, &node{name: part})
					i = len(n.dirs) - 1
				}
				n = n.dirs[i]
			}
			n.files = append(n.files, fi)
		}
		out = walk(out, r, ri, root, depth)
	}
	return out
}

func walk(out []line, r Repo, ri int, n *node, depth int) []line {
	slices.SortFunc(n.dirs, func(a, b *node) int { return strings.Compare(a.name, b.name) })
	slices.SortFunc(n.files, func(a, b int) int { return strings.Compare(r.Files[a].Path, r.Files[b].Path) })
	for _, d := range n.dirs {
		for len(d.dirs) == 1 && len(d.files) == 0 {
			d = &node{name: d.name + "/" + d.dirs[0].name, dirs: d.dirs[0].dirs, files: d.dirs[0].files}
		}
		if len(out) > 0 && out[len(out)-1].kind != repoRow {
			out = append(out, line{kind: blankRow})
		}
		out = append(out, line{kind: dirRow, depth: depth, text: d.name + "/"})
		out = walk(out, r, ri, d, depth+1)
	}
	for _, fi := range n.files {
		f := r.Files[fi]
		_, base := splitPath(f.Path)
		out = append(out, line{kind: fileRow, depth: depth, text: base, added: f.Added, removed: f.Removed, comments: f.Comments, at: Pos{ri, fi}})
	}
	return out
}

func splitPath(p string) (dir []string, base string) {
	parts := strings.Split(p, "/")
	return parts[:len(parts)-1], parts[len(parts)-1]
}
