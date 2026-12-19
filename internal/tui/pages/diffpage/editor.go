package diffpage

import (
	"slices"
	"strconv"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/tui/common"
	"github.com/eleonorayaya/utena/internal/tui/components/inlinecomment"
	"github.com/eleonorayaya/utena/internal/tui/dialogs/commentdlg"
	"github.com/eleonorayaya/utena/internal/tui/store/comments"
	"github.com/eleonorayaya/utena/internal/tui/store/diff"
	"github.com/eleonorayaya/utena/internal/tui/theme"
)

// editor is the inline editor of a comment: a new draft on the artifact lines from..to, or a change to draft number.
// It is drawn under the artifact line at, on the side it was opened on.
type editor struct {
	m        *inlinecomment.Model
	from, to int
	at       int
	side     int
	number   int
	ref      comments.Ref
}

// selection is the range of lines the cursor and the mark span, as indexes in lines.
func (p *Page) selection() (int, int) {
	if p.mark < 0 || p.mark >= len(p.lines) {
		return p.cur, p.cur
	}
	return min(p.mark, p.cur), max(p.mark, p.cur)
}

// draftAtCursor is the last draft sitting under the cursor's line.
func (p *Page) draftAtCursor() (api.Comment, bool) {
	if p.cur >= len(p.ats) {
		return api.Comment{}, false
	}
	var got api.Comment
	var ok bool
	for _, c := range p.byAt[p.ats[p.cur]] {
		if !c.Sent {
			got, ok = c, true
		}
	}
	return got, ok
}

// newEditor is a comment editor holding initial; on a phone enter on an empty comment and b cancel it.
func (p *Page) newEditor(initial string) *inlinecomment.Model {
	m := inlinecomment.New(p.theme, 4, initial)
	m.SetPhone(p.phone())
	return m
}

// drafts counts the drafts on the versions of every repo's diff.
func (p *Page) drafts() int {
	n := 0
	for _, r := range p.diff.Of(p.id).Repos {
		for _, c := range p.threadsOf(r) {
			if !c.Sent {
				n++
			}
		}
	}
	return n
}

// review asks the frame to show the dialog that sends the drafts on the item as one review.
func (p *Page) review() tea.Cmd {
	o := commentdlg.Send(p.theme, p.id, p.reason())
	return func() tea.Msg { return common.ShowMsg{Overlay: o} }
}

// reason is the text the review dialog starts its reason with: each draft, in the order of the diff, as the file and
// the lines it is on ("path:12", "path:12-14", "(old)" after the number for a removed line) and its text.
func (p *Page) reason() string {
	var out []string
	for _, r := range p.diff.Of(p.id).Repos {
		at := map[int]diff.Line{}
		path := map[int]string{}
		for _, f := range r.Files {
			for _, h := range f.Hunks {
				for _, l := range h.Lines {
					at[l.At], path[l.At] = l, f.Path
				}
			}
		}
		drafts := slices.DeleteFunc(slices.Clone(p.threadsOf(r)), func(c api.Comment) bool { return c.Sent })
		slices.SortStableFunc(drafts, func(a, b api.Comment) int { return a.LineFrom - b.LineFrom })
		for _, c := range drafts {
			from, to, placed := c.LinesIn(r.Version)
			if !placed {
				continue
			}
			first, ok := at[from]
			if !ok {
				continue
			}
			where := path[from] + ":" + lineNo(first)
			if last, ok := at[to]; ok && to != from && path[to] == path[from] {
				where += "-" + lineNo(last)
			}
			out = append(out, where+" "+strings.TrimSpace(c.Body))
		}
	}
	return strings.Join(out, "\n")
}

// lineNo is the number of a line in the new file, or in the old one marked "(old)" when it was removed.
func lineNo(l diff.Line) string {
	if l.New > 0 {
		return strconv.Itoa(l.New)
	}
	return strconv.Itoa(l.Old) + " (old)"
}

// commentKey runs c, v, e and d on the cursor's line; it reports whether the key was one of them.
func (p *Page) commentKey(msg tea.KeyPressMsg) (tea.Cmd, bool) {
	files := p.files()
	if p.cmts != nil && key.Matches(msg, p.keys.Review) {
		return p.review(), true
	}
	if p.cmts == nil || p.sel >= len(files) || len(p.lines) == 0 {
		return nil, false
	}
	ref := p.ref(files[p.sel].repo)
	switch {
	case key.Matches(msg, p.keys.Mark):
		if p.mark >= 0 {
			p.mark = -1
		} else {
			p.mark = p.cur
		}
	case key.Matches(msg, p.keys.Comment):
		lo, hi := p.selection()
		p.edit = &editor{m: p.newEditor(""), from: p.ats[lo], to: p.ats[hi], at: p.ats[hi], side: p.side, ref: ref}
		p.edit.from, p.edit.to = min(p.ats[lo], p.ats[hi]), max(p.ats[lo], p.ats[hi])
		p.mark = -1
		p.relay()
	case key.Matches(msg, p.keys.Edit):
		if c, ok := p.draftAtCursor(); ok {
			p.edit = &editor{m: p.newEditor(c.Body), at: p.ats[p.cur], side: p.side, number: c.Number, ref: ref}
			p.relay()
		}
	case key.Matches(msg, p.keys.Delete):
		if c, ok := p.draftAtCursor(); ok {
			from, to, placed := c.LinesIn(ref.Version)
			if !placed {
				from, to = c.LineFrom, c.LineTo
			}
			o := commentdlg.Delete(ref, c, from, to)
			return func() tea.Msg { return common.ShowMsg{Overlay: o} }, true
		}
	default:
		return nil, false
	}
	return nil, true
}

// editKey gives a key to the editor, and ends it when the comment is saved or cancelled; a saved one goes to the
// store as an add or an edit.
func (p *Page) editKey(msg tea.KeyPressMsg) (common.Page, tea.Cmd) {
	e := p.edit
	cmd := e.m.Update(msg)
	if e.m.State() == inlinecomment.Editing {
		p.relay()
		return p, cmd
	}
	p.edit = nil
	p.relay()
	if e.m.State() == inlinecomment.Cancelled {
		return p, nil
	}
	body := e.m.Body()
	if e.number == 0 {
		return p, func() tea.Msg { return comments.AddMsg{Ref: e.ref, From: e.from, To: e.to, Body: body} }
	}
	return p, func() tea.Msg { return comments.EditMsg{Ref: e.ref, Number: e.number, Body: body} }
}

// withEditor appends the editor's rows to out when it sits under artifact line at on this side: in unified (sides 0)
// at the width of the page, in side by side (sides 1) in the half of its side, the other half blank.
func (p *Page) withEditor(out []drow, at, side, sides int) []drow {
	e := p.edit
	if e == nil || e.at != at || (sides == 1 && e.side != side) {
		return out
	}
	if sides == 0 {
		pad := strings.Repeat(" ", 1+gutterWidth)
		e.m.SetWidth(p.width - len(pad) - 1)
		for _, l := range e.m.Lines() {
			out = append(out, drow{raw: pad + l})
		}
	} else {
		w := p.sideWidth()
		bar := p.theme.Fg(theme.RoleTextFaint).Render("│")
		blank := strings.Repeat(" ", w)
		e.m.SetWidth(w - numWidth - 3)
		for _, l := range e.m.Lines() {
			l = strings.Repeat(" ", 1+numWidth+1) + l
			l += strings.Repeat(" ", max(w-ansi.StringWidth(l), 0))
			if side == 0 {
				out = append(out, drow{raw: l + bar + blank})
			} else {
				out = append(out, drow{raw: blank + bar + l})
			}
		}
	}
	p.editEnd = len(out) - 1
	return out
}
