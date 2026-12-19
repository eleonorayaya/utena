package readerpage

import (
	"maps"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/charmbracelet/x/ansi"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/tui/common"
	"github.com/eleonorayaya/utena/internal/tui/components/inlinecomment"
	"github.com/eleonorayaya/utena/internal/tui/dialogs/commentdlg"
	"github.com/eleonorayaya/utena/internal/tui/store/comments"
	"github.com/eleonorayaya/utena/internal/tui/theme"
)

// editor is the inline editor of a comment: on lines from..to of a new draft, in place of draft number, or
// under thread number when reply is set.
type editor struct {
	m        *inlinecomment.Model
	number   int
	from, to int
	reply    bool
}

// wideWidth is the width from which threads sit beside their lines; narrower, they sit under them.
const wideWidth = 90

// maxDiffCells bounds the work of marking the changed lines; a larger pair of versions is shown unmarked.
const maxDiffCells = 4_000_000

func (p *Page) ref() comments.Ref {
	return comments.Ref{Item: p.item, Name: p.name, Version: p.version}
}

func (p *Page) threads() []api.Comment { return p.cmts.Of(p.ref()).Data }

// resolved counts the sent threads of the version that are resolved, and all the sent threads; drafts are not
// comments to resolve yet.
func (p *Page) resolved() (done, all int) {
	for _, c := range p.threads() {
		if !c.Sent {
			continue
		}
		all++
		if c.Resolved != nil {
			done++
		}
	}
	return done, all
}

// drafts counts the threads of the version that the person has not sent.
func (p *Page) drafts() int {
	n := 0
	for _, c := range p.threads() {
		if !c.Sent {
			n++
		}
	}
	return n
}

// open counts the threads of the version that are not resolved; an unsent draft is one.
func (p *Page) open() int {
	n := 0
	for _, c := range p.threads() {
		if c.Resolved == nil {
			n++
		}
	}
	return n
}

// previous is the version before the one on the page, if there is one.
func (p *Page) previous() (int, bool) {
	v := p.versions()
	i := slices.IndexFunc(v, func(a api.Artifact) bool { return a.Version == p.version })
	if i < 1 {
		return 0, false
	}
	return v[i-1].Version, true
}

// mark works out the lines of the version on the page that the previous version does not have, once both are
// loaded; it does nothing again until the version on the page changes.
func (p *Page) mark() {
	prev, ok := p.previous()
	if !ok {
		p.marked, p.markedFor = nil, versionPair{}
		return
	}
	if p.markedFor == (versionPair{p.version, prev}) {
		return
	}
	p.marked, p.markedFor = nil, versionPair{}
	cur, old := p.art.Body(p.item, p.name, p.version), p.art.Body(p.item, p.name, prev)
	if !cur.Loaded || !old.Loaded || cur.Err != nil || old.Err != nil || !utf8.Valid(cur.Data) || !utf8.Valid(old.Data) {
		return
	}
	p.markedFor, p.marked = versionPair{p.version, prev}, p.diff(splitLines(old.Data), splitLines(cur.Data))
}

func splitLines(b []byte) []string { return strings.Split(strings.TrimSuffix(string(b), "\n"), "\n") }

// lineDiff is the lines of cur, from 1, that old does not have: those outside a longest common subsequence of
// the two. A pair too large to compare is left unmarked.
func lineDiff(old, cur []string) map[int]bool {
	if len(old)*len(cur) > maxDiffCells {
		return nil
	}
	same := make([][]int, len(old)+1)
	for i := range same {
		same[i] = make([]int, len(cur)+1)
	}
	for i := len(old) - 1; i >= 0; i-- {
		for j := len(cur) - 1; j >= 0; j-- {
			if old[i] == cur[j] {
				same[i][j] = same[i+1][j+1] + 1
			} else {
				same[i][j] = max(same[i+1][j], same[i][j+1])
			}
		}
	}
	out := map[int]bool{}
	for i, j := 0, 0; j < len(cur); {
		switch {
		case i < len(old) && old[i] == cur[j]:
			i, j = i+1, j+1
		case i < len(old) && same[i+1][j] >= same[i][j+1]:
			i++
		default:
			out[j+1] = true
			j++
		}
	}
	return out
}

// source is the lines of the version on the page, counted as the server counts them; false while the version is
// not loaded, is not text or has no lines.
func (p *Page) source() ([]string, bool) {
	if p.version == 0 {
		return nil, false
	}
	e := p.art.Body(p.item, p.name, p.version)
	if !e.Loaded || e.Err != nil || !utf8.Valid(e.Data) || len(e.Data) == 0 {
		return nil, false
	}
	return strings.Split(strings.TrimSuffix(string(e.Data), "\n"), "\n"), true
}

// place is the lines a thread covers in the version on the page; false when it has none there, which is
// when it is outdated.
func (p *Page) place(c api.Comment) (from, to int, ok bool) {
	switch {
	case c.Version == p.version:
		return c.LineFrom, c.LineTo, true
	case c.CurVersion == p.version && c.CurFrom != nil && c.CurTo != nil:
		return *c.CurFrom, *c.CurTo, true
	}
	return 0, 0, false
}

// selection is the lines from the anchor to the cursor, or the cursor's line alone.
func (p *Page) selection() (lo, hi int) {
	if p.anchor == 0 {
		return p.cur, p.cur
	}
	return min(p.anchor, p.cur), max(p.anchor, p.cur)
}

// loose are the threads with no lines in the version on the page, which has n lines: the outdated ones. They
// follow the source lines as further positions of the cursor.
func (p *Page) loose(n int) []api.Comment {
	var out []api.Comment
	for _, c := range p.threads() {
		if from, to, ok := p.place(c); !ok || from < 1 || to > n {
			out = append(out, c)
		}
	}
	return out
}

// threadAtCursor is the sent thread whose lines hold the cursor, or the outdated sent thread the cursor is on.
func (p *Page) threadAtCursor(n int) (api.Comment, bool) {
	if p.cur > n {
		if l := p.loose(n); p.cur-n <= len(l) && l[p.cur-n-1].Sent {
			return l[p.cur-n-1], true
		}
		return api.Comment{}, false
	}
	for _, c := range p.threads() {
		if from, to, ok := p.place(c); ok && c.Sent && from <= p.cur && p.cur <= to {
			return c, true
		}
	}
	return api.Comment{}, false
}

// draftAtCursor is the draft whose lines hold the cursor, or the outdated draft the cursor is on.
func (p *Page) draftAtCursor(n int) (api.Comment, bool) {
	if p.cur > n {
		if l := p.loose(n); p.cur-n <= len(l) && !l[p.cur-n-1].Sent {
			return l[p.cur-n-1], true
		}
		return api.Comment{}, false
	}
	for _, c := range p.threads() {
		if from, to, ok := p.place(c); ok && !c.Sent && from <= p.cur && p.cur <= to {
			return c, true
		}
	}
	return api.Comment{}, false
}

// linesView draws the source with a gutter, and the threads beside their lines when the page is wide and under
// them when it is not; threads with no lines in this version come last.
func (p *Page) linesView(src []string) string {
	t := p.theme
	wide := p.width >= wideWidth && p.anyBeside(len(src))
	numW := len(strconv.Itoa(len(src)))
	leftW, rightW := p.width, p.width-numW-3
	if wide {
		leftW = p.width * 3 / 5
		rightW = p.width - leftW - 1
	}
	textW := max(leftW-numW-3, 1)
	at := map[int][]string{}
	loose := p.loose(len(src))
	for _, c := range p.threads() {
		from, to, ok := p.place(c)
		if !ok || from < 1 || to > len(src) || p.editing(c) {
			continue
		}
		line := to
		if wide {
			line = from
		}
		at[line] = append(at[line], p.thread(c, max(rightW, 1))...)
	}
	lo, hi := p.selection()
	p.rowOf = make([]int, len(src)+len(loose)+1)
	p.editEnd = -1
	var out []string
	for i, text := range src {
		n := i + 1
		p.rowOf[n] = len(out)
		mark, num := " ", t.Fg(theme.RoleTextMuted).Render(pad(strconv.Itoa(n), numW, true))
		if p.marked[n] {
			mark = t.Fg(theme.RoleModified).Render("+")
		}
		if lo <= n && n <= hi {
			mark = t.Fg(theme.RoleBrand).Render("▌")
			num = t.Bold(theme.RoleTextStrong).Render(pad(strconv.Itoa(n), numW, true))
		}
		body := strings.Split(ansi.Wrap(text, textW, ""), "\n")
		left := make([]string, len(body))
		for j, b := range body {
			gutter := strings.Repeat(" ", numW)
			if j == 0 {
				gutter = num
			}
			left[j] = mark + gutter + "  " + b
		}
		if wide {
			out = append(out, beside(left, at[n], leftW)...)
		} else {
			out = append(out, left...)
			for _, l := range at[n] {
				out = append(out, strings.Repeat(" ", numW+3)+l)
			}
		}
		if p.edit != nil && p.editLine(len(src)) == n {
			p.edit.m.SetWidth(textW)
			for _, l := range p.edit.m.Lines() {
				out = append(out, strings.Repeat(" ", numW+3)+l)
			}
			p.editEnd = len(out) - 1
		}
	}
	if len(loose) > 0 {
		out = append(out, "", t.Bold(theme.RoleTextStrong).Render("Outdated"))
		for i, c := range loose {
			p.rowOf[len(src)+i+1] = len(out)
			mark := " "
			if p.cur == len(src)+i+1 {
				mark = t.Fg(theme.RoleBrand).Render("▌")
			}
			out = append(out, mark+t.Fg(theme.RoleTextMuted).Render("> "+firstLine(c.Quote)))
			if p.editing(c) {
				p.edit.m.SetWidth(max(p.width-2, 4))
				for _, l := range p.edit.m.Lines() {
					out = append(out, " "+l)
				}
				p.editEnd = len(out) - 1
				continue
			}
			out = append(out, p.thread(c, max(p.width-2, 1))...)
			if p.replying(c) {
				p.edit.m.SetWidth(max(p.width-2, 4))
				for _, l := range p.edit.m.Lines() {
					out = append(out, " "+l)
				}
				p.editEnd = len(out) - 1
			}
		}
	}
	return strings.Join(out, "\n")
}

// anyBeside reports whether a thread has lines among the n of the version on the page: only then does the right
// part of a wide page hold anything, and without one the source takes the whole column.
func (p *Page) anyBeside(n int) bool {
	return slices.ContainsFunc(p.threads(), func(c api.Comment) bool {
		from, to, ok := p.place(c)
		return ok && from >= 1 && to <= n && !p.editing(c)
	})
}

// editing reports whether the editor takes the place of the thread c: it holds a change to the draft c.
func (p *Page) editing(c api.Comment) bool {
	return p.edit != nil && !p.edit.reply && p.edit.number == c.Number
}

// replying reports whether the editor is a reply to the thread c, drawn under it.
func (p *Page) replying(c api.Comment) bool {
	return p.edit != nil && p.edit.reply && p.edit.number == c.Number
}

// rangeLabel names lines from..to: "line 8" or "lines 8-9".
func rangeLabel(from, to int) string {
	if from >= to {
		return "line " + strconv.Itoa(from)
	}
	return "lines " + strconv.Itoa(from) + "-" + strconv.Itoa(to)
}

// editLine is the line the editor is drawn under: the last line of the comment it holds, or 0 when it takes the
// place of an outdated draft, which has no line.
func (p *Page) editLine(n int) int {
	if p.edit.number == 0 {
		return p.edit.to
	}
	for _, c := range p.threads() {
		if c.Number == p.edit.number {
			if from, to, ok := p.place(c); ok && from >= 1 && to <= n {
				return to
			}
		}
	}
	return 0
}

func firstLine(s string) string { return strings.SplitN(s, "\n", 2)[0] }

func pad(s string, w int, left bool) string {
	gap := strings.Repeat(" ", max(w-ansi.StringWidth(s), 0))
	if left {
		return gap + s
	}
	return s + gap
}

// beside puts the right lines next to the left ones, the left column leftW wide.
func beside(left, right []string, leftW int) []string {
	out := make([]string, max(len(left), len(right)))
	for i := range out {
		l, r := "", ""
		if i < len(left) {
			l = left[i]
		}
		if i < len(right) {
			r = right[i]
		}
		out[i] = pad(l, leftW, false)
		if r != "" {
			out[i] += " " + r
		}
	}
	return out
}

// thread is the lines of one thread: who wrote it and what state it is in, the text, and the replies.
func (p *Page) thread(c api.Comment, w int) []string {
	t := p.theme
	head := "#" + strconv.Itoa(c.Number) + " " + c.Author
	if c.Resolved != nil && c.Sent && !p.unfolded[c.Number] {
		fold := head + " [resolved in v" + strconv.Itoa(c.Resolved.In) + "] " + firstLine(c.Body)
		return []string{t.Fg(theme.RoleTextMuted).Render(ansi.Truncate(fold, w, "…"))}
	}
	var tags []string
	if !c.Sent {
		tags = append(tags, "draft")
	}
	if c.Outdated {
		tags = append(tags, "outdated")
	}
	if c.Resolved != nil {
		tags = append(tags, "resolved")
	}
	if len(tags) > 0 {
		head += " [" + strings.Join(tags, ", ") + "]"
	}
	role := theme.RoleMark
	if !c.Sent {
		role = theme.RoleSentBack
	}
	out := strings.Split(ansi.Wrap(head, w, ""), "\n")
	for i := range out {
		out[i] = t.Fg(role).Render(out[i])
	}
	out = slices.Concat(out, strings.Split(ansi.Wrap(c.Body, w, ""), "\n"))
	for _, r := range c.Replies {
		out = slices.Concat(out, strings.Split(ansi.Wrap("↳ "+r.Author+": "+r.Body, w, ""), "\n"))
	}
	return out
}

// lineKey is a key press while the lines are numbered: it moves the cursor and the range, and opens the dialogs of
// the drafts; esc ends the range, then the mode.
func (p *Page) lineKey(msg tea.KeyPressMsg) (common.Page, tea.Cmd) {
	src, ok := p.source()
	if !ok {
		p.lineMode = false
		p.fill()
		return p, nil
	}
	if p.edit != nil {
		return p.editKey(msg)
	}
	var open common.Overlay
	switch {
	case key.Matches(msg, p.keys.Back):
		if p.anchor != 0 {
			p.anchor = 0
		} else {
			p.lineMode, p.chosen = false, true
		}
	case key.Matches(msg, p.keys.Down):
		p.cur = min(p.cur+1, len(src)+len(p.loose(len(src))))
		if p.cur > len(src) {
			p.anchor = 0
		}
	case key.Matches(msg, p.keys.Up):
		p.cur = max(p.cur-1, 1)
	case key.Matches(msg, p.keys.Mark):
		if p.cur <= len(src) {
			p.anchor = p.cur
		}
	case key.Matches(msg, p.keys.Review):
		return p, p.review()
	case key.Matches(msg, p.keys.Comment):
		if p.cur <= len(src) {
			lo, hi := p.selection()
			p.edit = &editor{m: inlinecomment.New(p.theme, p.width, ""), from: lo, to: hi}
			p.edit.m.SetLabel(rangeLabel(lo, hi))
		}
	case key.Matches(msg, p.keys.Reply):
		if c, ok := p.threadAtCursor(len(src)); ok {
			p.edit = &editor{m: inlinecomment.New(p.theme, p.width, ""), number: c.Number, reply: true}
			p.edit.m.SetLabel("reply")
		}
	case key.Matches(msg, p.keys.Resolve):
		if c, ok := p.threadAtCursor(len(src)); ok && !p.cmts.InFlight(p.ref()) {
			ref := p.ref()
			p.fill()
			return p, func() tea.Msg { return comments.ResolveMsg{Ref: ref, Number: c.Number} }
		}
	case key.Matches(msg, p.keys.Expand):
		if c, ok := p.threadAtCursor(len(src)); ok && c.Resolved != nil {
			p.unfolded = maps.Clone(p.unfolded)
			if p.unfolded == nil {
				p.unfolded = map[int]bool{}
			}
			p.unfolded[c.Number] = !p.unfolded[c.Number]
		}
	case key.Matches(msg, p.keys.Edit):
		if c, ok := p.draftAtCursor(len(src)); ok {
			p.edit = &editor{m: inlinecomment.New(p.theme, p.width, c.Body), number: c.Number}
			if from, to, placed := p.place(c); placed {
				p.edit.m.SetLabel(rangeLabel(from, to))
			} else {
				p.edit.m.SetLabel("outdated")
			}
		}
	case key.Matches(msg, p.keys.Delete):
		if c, ok := p.draftAtCursor(len(src)); ok {
			from, to, placed := p.place(c)
			if !placed {
				from, to = c.LineFrom, c.LineTo
			}
			open = commentdlg.Delete(p.ref(), c, from, to)
		}
	}
	p.fill()
	if open == nil {
		return p, nil
	}
	return p, func() tea.Msg { return common.ShowMsg{Overlay: open} }
}

// editKey gives a key to the inline editor, and ends it when the comment is saved or cancelled; a saved one is
// sent to the store as an add or an edit.
func (p *Page) editKey(msg tea.KeyPressMsg) (common.Page, tea.Cmd) {
	e := p.edit
	cmd := e.m.Update(msg)
	if e.m.State() == inlinecomment.Editing {
		p.fill()
		return p, cmd
	}
	p.edit = nil
	p.fill()
	if e.m.State() == inlinecomment.Cancelled {
		return p, nil
	}
	ref, body := p.ref(), e.m.Body()
	if e.reply {
		return p, func() tea.Msg { return comments.ReplyMsg{Ref: ref, Number: e.number, Body: body} }
	}
	if e.number == 0 {
		return p, func() tea.Msg { return comments.AddMsg{Ref: ref, From: e.from, To: e.to, Body: body} }
	}
	return p, func() tea.Msg { return comments.EditMsg{Ref: ref, Number: e.number, Body: body} }
}

// review asks the frame to show the dialog that sends the drafts on the item as one review.
func (p *Page) review() tea.Cmd {
	o := commentdlg.Send(p.theme, p.item)
	return func() tea.Msg { return common.ShowMsg{Overlay: o} }
}

// reveal scrolls so the cursor's line is on screen.
func (p *Page) reveal() {
	if p.cur < 1 || p.cur >= len(p.rowOf) {
		return
	}
	row := p.rowOf[p.cur]
	if p.edit != nil && p.editEnd >= p.view.YOffset()+p.view.Height() {
		p.view.SetYOffset(p.editEnd - p.view.Height() + 1)
		return
	}
	switch {
	case row < p.view.YOffset():
		p.view.SetYOffset(row)
	case row >= p.view.YOffset()+p.view.Height():
		p.view.SetYOffset(row - p.view.Height() + 1)
	}
}
