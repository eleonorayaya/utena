package diffpage

import (
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/tui/components/thread"
	"github.com/eleonorayaya/utena/internal/tui/store/comments"
	"github.com/eleonorayaya/utena/internal/tui/store/diff"
	"github.com/eleonorayaya/utena/internal/tui/theme"
)

// ref is the version of a repo's diff artifact the comments are on.
func (p *Page) ref(r diff.Repo) comments.Ref {
	return comments.Ref{Item: p.id, Name: diff.NamePrefix + r.Name, Version: r.Version}
}

// threadsOf are the threads on the repo's diff, as the store has them.
func (p *Page) threadsOf(r diff.Repo) []api.Comment {
	if p.cmts == nil {
		return nil
	}
	return p.cmts.Of(p.ref(r)).Data
}

// listComments asks for the threads on the version of each repo's diff that arrived.
func (p *Page) listComments(m diff.Fetched) tea.Cmd {
	if p.cmts == nil {
		return nil
	}
	var cmds []tea.Cmd
	for _, r := range m.Repos {
		cmds = append(cmds, func() tea.Msg { return comments.ListMsg{Ref: p.ref(r)} })
	}
	return tea.Batch(cmds...)
}

// anchor is the last of the ascending artifact lines ats that is within from..to.
func anchor(ats []int, from, to int) (int, bool) {
	i, _ := slices.BinarySearch(ats, to+1)
	if i--; i >= 0 && ats[i] >= from {
		return ats[i], true
	}
	return 0, false
}

// atsOf are the artifact lines of the code lines of the files, ascending.
func atsOf(files ...diff.File) []int {
	var ats []int
	for _, f := range files {
		for _, h := range f.Hunks {
			for _, l := range h.Lines {
				ats = append(ats, l.At)
			}
		}
	}
	return ats
}

// threadCounts is the summary's counts of the threads that are drawn: the sent ones that are open, the drafts, the
// resolved ones and the outdated; "" when there are none.
func (p *Page) threadCounts() string {
	var open, draft, done, old int
	for _, r := range p.diff.Of(p.id).Repos {
		ats := atsOf(r.Files...)
		top := len(r.Files) > 0 && len(atsOf(r.Files[0])) > 0 // the first file has code, so the outdated are drawn above it
		for _, c := range p.threadsOf(r) {
			from, to, placed := c.LinesIn(r.Version)
			drawn := top
			if placed {
				_, drawn = anchor(ats, from, to)
			}
			if !drawn {
				continue
			}
			switch {
			case !c.Sent:
				draft++
			case c.Resolved != nil:
				done++
			default:
				open++
			}
			if !placed {
				old++
			}
		}
	}
	if open+draft+done == 0 {
		return ""
	}
	s := fmt.Sprintf("%d open · %d draft · %d resolved", open, draft, done)
	if old > 0 {
		s += fmt.Sprintf(" · %d outdated", old)
	}
	return s
}

// loadThreads notes which threads of the file's repo sit under which of its lines, and returns the rows of the
// threads with no line in this version, which the repo's first file starts with.
func (p *Page) loadThreads(e entry) []drow {
	p.byAt, p.loose = nil, nil
	ats := atsOf(e.file)
	for _, c := range p.threadsOf(e.repo) {
		from, to, ok := c.LinesIn(e.repo.Version)
		if !ok {
			p.loose = append(p.loose, c)
			continue
		}
		if at, on := anchor(ats, from, to); on {
			if p.byAt == nil {
				p.byAt = map[int][]api.Comment{}
			}
			p.byAt[at] = append(p.byAt[at], c)
		}
	}
	if len(e.repo.Files) == 0 || e.repo.Files[0].Path != e.file.Path {
		return nil
	}
	var out []drow
	for _, c := range p.loose {
		for _, l := range p.threadLines(c, p.width-2, true) {
			out = append(out, drow{raw: " " + l})
		}
	}
	return out
}

// under is the rows of the threads under the line at artifact line at: in unified (side 0, sides 0) at the width of
// the page, in side by side (sides 1) in the half of the side they are on, the other half blank.
func (p *Page) under(at, side, sides int) []drow {
	var out []drow
	for _, c := range p.byAt[at] {
		if p.edit != nil && p.edit.number == c.Number {
			continue // its editor is drawn in its place
		}
		if sides == 0 {
			for _, l := range p.threadLines(c, p.width-gutterWidth-2, false) {
				out = append(out, drow{raw: strings.Repeat(" ", 1+gutterWidth) + l})
			}
			continue
		}
		w := p.sideWidth()
		bar := p.theme.Fg(theme.RoleTextFaint).Render("│")
		for _, l := range p.threadLines(c, w-numWidth-3, false) {
			l = strings.Repeat(" ", 1+numWidth+1) + l
			l += strings.Repeat(" ", max(w-ansi.StringWidth(l), 0))
			blank := strings.Repeat(" ", w)
			if side == 0 {
				out = append(out, drow{raw: l + bar + blank})
			} else {
				out = append(out, drow{raw: blank + bar + l})
			}
		}
	}
	return out
}

// threadLines are the rows of one thread in w cells, in the diff page's look.
func (p *Page) threadLines(c api.Comment, w int, outdated bool) []string {
	return thread.Lines(p.theme, c, w, thread.Look{Bar: true}, c.Resolved != nil && c.Sent, outdated)
}
