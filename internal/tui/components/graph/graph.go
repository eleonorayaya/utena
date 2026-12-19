// Package graph draws the tasks of a goal as a rail beside one card per task. A task sits in a column of the rail
// that is free from the first line running into it, so a chain is one column and the rail is as wide as the tasks
// that run side by side. A line runs from each blocker inside the goal down to its task, and the columns nothing
// waits on run on to the Goal done node. A line that crosses another column is drawn ╪, so it does not read as a join.
package graph

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/tui/components/needsyou"
	selrow "github.com/eleonorayaya/utena/internal/tui/components/row"
	"github.com/eleonorayaya/utena/internal/tui/format"
	"github.com/eleonorayaya/utena/internal/tui/layout"
	"github.com/eleonorayaya/utena/internal/tui/theme"
)

const closed = "closed"

// Order puts every task after the tasks it waits on. Tasks with nothing to wait on go closed, in_progress, blocked,
// then the rest; all other ties keep the given order.
func Order(tasks []api.WorkItem) []api.WorkItem {
	out := slices.Clone(tasks)
	slices.SortStableFunc(out, func(a, b api.WorkItem) int {
		da, db := depth(tasks, a, nil), depth(tasks, b, nil)
		if da == 0 && db == 0 {
			return rank(a.Status) - rank(b.Status)
		}
		return da - db
	})
	return out
}

// rank is where a status sorts among tasks with no dependencies.
func rank(status string) int {
	if i := slices.Index([]string{closed, "in_progress", "blocked"}, status); i >= 0 {
		return i
	}
	return 3
}

func depth(tasks []api.WorkItem, t api.WorkItem, seen []string) int {
	d := 0
	for _, id := range t.After {
		if i := slices.IndexFunc(tasks, func(x api.WorkItem) bool { return x.ID == id }); i >= 0 && !slices.Contains(seen, id) {
			d = max(d, 1+depth(tasks, tasks[i], append(seen, t.ID)))
		}
	}
	return d
}

// Waiting lists the IDs an open task waits on that are not closed yet.
func Waiting(tasks []api.WorkItem, t api.WorkItem) []string {
	var out []string
	for _, x := range tasks {
		if t.Status != closed && x.Status != closed && slices.Contains(t.After, x.ID) {
			out = append(out, x.ID)
		}
	}
	return out
}

type cell struct {
	glyph, fill string
	styled      bool
}

type row struct {
	cells       []cell
	bar         bool
	text, right string
}

// A position is a place in the vertical order: card i is 2i, and the connector row below it is 2i+1.
func gap(i int) int { return 2*i + 1 }

type seg struct{ col, from, to int }

type arms struct{ up, down, left, right bool }

var glyphs = map[arms]string{
	{up: true, down: true}: "│", {left: true, right: true}: "─",
	{up: true, right: true}: "└", {up: true, left: true}: "╯",
	{down: true, right: true}: "╭", {down: true, left: true}: "╮",
	{up: true, down: true, right: true}: "├", {up: true, down: true, left: true}: "┤",
	{left: true, right: true, down: true}: "┬", {left: true, right: true, up: true}: "┴",
	{up: true, down: true, left: true, right: true}: "┼",
}

// rail gives every task a column. A column is busy from the first line that runs into it down to the row below the
// task's card, where its lines to other columns leave, and further down to a dependant that continues it; nothing
// waits on a task whose column runs to Goal done. A task takes the lowest free column, or continues the column of a
// blocker that has not been continued. A line runs from each blocker inside the goal to its task: down the column
// when they share one, else across the row below the blocker's card and down the task's column.
type rail struct {
	col   []int
	segs  []seg
	forks [][]int
	runs  []bool
	goal  int
	ends  []int
	width int
}

func newRail(tasks []api.WorkItem) *rail {
	n := len(tasks)
	blockers, succ := make([][]int, n), make([][]int, n)
	for j, t := range tasks {
		for i := range j {
			if tasks[i].ID != t.ID && slices.Contains(t.After, tasks[i].ID) {
				blockers[j] = append(blockers[j], i)
				succ[i] = append(succ[i], j)
			}
		}
	}
	r := &rail{col: make([]int, n), forks: make([][]int, n), runs: make([]bool, n), goal: -1}
	var until, tail []int
	for t := range tasks {
		first := 2 * t
		for _, b := range blockers[t] {
			first = min(first, gap(b))
		}
		c := 0
		for ; c < len(until); c++ {
			x := tail[c]
			continues := slices.Contains(blockers[t], x) && until[c] == gap(x) && first >= 2*x
			if until[c] < first || continues {
				break
			}
		}
		if c == len(until) {
			until, tail = append(until, 0), append(tail, 0)
		}
		r.col[t], tail[c] = c, t
		until[c] = 2*n + 1
		if len(succ[t]) > 0 {
			until[c] = gap(t)
		}
		r.width = max(r.width, c+1)
	}
	for t := range tasks {
		for _, b := range blockers[t] {
			if r.col[b] == r.col[t] {
				r.runs[b] = true
				r.segs = append(r.segs, seg{r.col[t], 2 * b, 2 * t})
				continue
			}
			r.segs = append(r.segs, seg{r.col[t], gap(b), 2 * t})
			if len(r.forks[b]) == 0 {
				r.segs = append(r.segs, seg{r.col[b], 2 * b, gap(b)})
			}
			if !slices.Contains(r.forks[b], r.col[t]) {
				r.forks[b] = append(r.forks[b], r.col[t])
			}
		}
		if len(succ[t]) == 0 && (r.goal < 0 || r.col[t] < r.col[r.goal]) {
			r.goal = t
		}
	}
	for t := range tasks {
		switch {
		case len(succ[t]) > 0:
		case t == r.goal:
			r.segs = append(r.segs, seg{r.col[t], 2 * t, 2 * n})
		default:
			r.ends = append(r.ends, r.col[t])
			r.segs = append(r.segs, seg{r.col[t], 2 * t, gap(n - 1)})
		}
	}
	return r
}

// forkRows are the rows below the card of task b where its lines leave for other columns: one row for the lines that
// start new columns, then one row for each line that joins a column that already carries a line. A row never runs past
// the column it joins, so a junction is never a crossing.
func (r *rail) forkRows(b int) [][]cell {
	at := gap(b)
	var starts, joins []int
	for _, c := range r.forks[b] {
		if r.carries(c, at) {
			joins = append(joins, c)
		} else {
			starts = append(starts, c)
		}
	}
	var out [][]cell
	if len(starts) > 0 {
		out = append(out, r.connect(at, r.col[b], starts, false, r.runs[b] || len(joins) > 0))
	}
	for i, c := range joins {
		out = append(out, r.connect(at, r.col[b], []int{c}, false, r.runs[b] || i < len(joins)-1))
	}
	return out
}

// carries reports whether column c already has a line coming down into position at.
func (r *rail) carries(c, at int) bool {
	return slices.ContainsFunc(r.segs, func(s seg) bool { return s.col == c && s.from < at && at <= s.to })
}

func (r *rail) active(c, at int) bool {
	return slices.ContainsFunc(r.segs, func(s seg) bool { return s.col == c && s.from <= at && at <= s.to })
}

func (r *rail) plain(at int) []cell {
	out := make([]cell, r.width)
	for c := range out {
		out[c] = cell{" ", " ", false}
		if r.active(c, at) {
			out[c] = cell{"│", " ", false}
		}
	}
	return out
}

// connect is the row at position at that runs a line from column from to each of the columns to, or, when up is
// true, joins them into from. The column from runs on below the row when runsOn is true.
func (r *rail) connect(at, from int, to []int, up, runsOn bool) []cell {
	out := r.plain(at)
	lo, hi := min(from, slices.Min(to)), max(from, slices.Max(to))
	for c := lo; c <= hi; c++ {
		a, crossing := arms{left: c > lo, right: c < hi}, false
		switch {
		case c == from:
			a.up, a.down = true, runsOn
		case slices.Contains(to, c):
			a.up, a.down = up || r.carries(c, at), !up
		case r.active(c, at):
			a.up, a.down = true, true
			crossing = true
		}
		fill := "─"
		if c == hi {
			fill = " "
		}
		out[c] = cell{glyphs[a], fill, false}
		if crossing {
			out[c].glyph = "╪"
		}
	}
	return out
}

func role(assignee string) string {
	return assignee[strings.LastIndex(assignee, ".")+1:]
}

func date(t api.WorkItem) string {
	for _, d := range []*time.Time{t.ClosedAt, t.UpdatedAt, t.CreatedAt} {
		if d != nil {
			return d.Local().Format("Jan 2")
		}
	}
	return ""
}

func firstLine(s string) string {
	for _, l := range strings.Split(s, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			return l
		}
	}
	return ""
}

func titles(tasks []api.WorkItem, ids []string, self string) string {
	var out []string
	for _, id := range ids {
		if i := slices.IndexFunc(tasks, func(x api.WorkItem) bool { return x.ID == id }); i >= 0 && id != self {
			out = append(out, tasks[i].Title)
		}
	}
	return strings.Join(out, ", ")
}

// span is a piece of card text with the style it is drawn in.
type span struct {
	text  string
	style interface{ Render(...string) string }
}

// wrapSpans breaks the spans into lines at most width wide, at spaces where it can, and draws each run of words of
// one style as one piece, so that a style never runs over a line break.
func wrapSpans(spans []span, width int) []string {
	type run struct {
		style interface{ Render(...string) string }
		text  string
	}
	var out []string
	var runs []run
	used, pending := 0, ""
	var pendingStyle interface{ Render(...string) string }
	add := func(style interface{ Render(...string) string }, text string) {
		if n := len(runs); n > 0 && runs[n-1].style.Render("x") == style.Render("x") {
			runs[n-1].text += text
			return
		}
		runs = append(runs, run{style, text})
	}
	flush := func() {
		var b strings.Builder
		for _, r := range runs {
			b.WriteString(r.style.Render(r.text))
		}
		out = append(out, b.String())
		runs, used, pending = nil, 0, ""
	}
	words := regexp.MustCompile(`\s+|\S+`)
	for _, s := range spans {
		for _, tok := range words.FindAllString(s.text, -1) {
			if strings.TrimSpace(tok) == "" {
				if used > 0 {
					pending, pendingStyle = pending+tok, s.style
				}
				continue
			}
			for tok != "" {
				if used > 0 && used+len(pending)+ansi.StringWidth(tok) > width {
					flush()
				}
				piece := tok
				if ansi.StringWidth(piece) > width {
					piece = ansi.Cut(tok, 0, width)
				}
				if used > 0 && pending != "" {
					add(pendingStyle, pending)
					used += len(pending)
				}
				add(s.style, piece)
				used += ansi.StringWidth(piece)
				pending = ""
				tok = tok[len(piece):]
			}
		}
	}
	if used > 0 || len(out) == 0 {
		flush()
	}
	return out
}

const descLines = 2

// capLines keeps the first n of the wrapped lines. When some are cut, the last one kept ends in an ellipsis drawn in
// style, shortened so the ellipsis fits the width of the longest line.
func capLines(style interface{ Render(...string) string }, lines []string, n int) []string {
	if len(lines) <= n {
		return lines
	}
	width := 0
	for _, l := range lines {
		width = max(width, ansi.StringWidth(l))
	}
	last := strings.TrimRight(ansi.Strip(lines[n-1]), " ")
	if ansi.StringWidth(last)+1 > width {
		last = strings.TrimRight(ansi.Truncate(last, width-1, ""), " ")
	}
	return append(slices.Clone(lines[:n-1]), style.Render(last+"…"))
}

// sentBack is the reason of the last "Sent back by WHO: REASON" note, the note that utena's send-back adds
// (internal/work/approval.go, SendBack), one per line of the item's notes.
func sentBack(notes string) string {
	for _, l := range slices.Backward(api.NoteLines(notes)) {
		if rest, ok := strings.CutPrefix(l, "Sent back by "); ok {
			if _, reason, ok := strings.Cut(rest, ": "); ok {
				return strings.TrimSpace(reason)
			}
		}
	}
	return ""
}

// approval is the approver line of a closed task: the close reason "approved by WHO[: TEXT]" that utena's approve sets
// (internal/work/approval.go, Approve) and the time it closed. An agent approver is shown by its role and the person
// as "you".
func approval(t api.WorkItem, now time.Time) string {
	rest, ok := strings.CutPrefix(t.CloseReason, "approved by ")
	if t.Status != closed || !ok {
		return ""
	}
	who, _, _ := strings.Cut(rest, ": ")
	who = strings.TrimSpace(who)
	if who == "" {
		return ""
	}
	if strings.Contains(who, ".") {
		who = role(who)
	} else {
		who = "you"
	}
	out := "approved by " + who
	if t.ClosedAt != nil {
		out += " · " + format.SinceText(*t.ClosedAt, now)
	}
	return out
}

func mark(th *theme.Theme, t api.WorkItem, selected bool) string {
	switch {
	case t.Status == closed:
		return th.Fg(theme.RoleDone).Render("✓")
	case t.Status == "in_progress" || selected:
		return th.Fg(theme.RoleBrand).Render("●")
	}
	return th.Fg(theme.RoleTextMuted).Render("○")
}

// Draw is the rail and a card per task of the ordered tasks, w wide, then the Goal done node. A card is the title, its
// role and date (or that it needs the person), the first line of the description cut to one line with an ellipsis, and, while the task waits, what it
// is blocked by and unblocks. The date stays right-aligned on the title row, and the lines below it wrap to the width
// left of the date column. The selected task has a bar at the left and a bold title.
func Draw(th *theme.Theme, tasks []api.WorkItem, sel string, w int, needs func(id string) bool, artifacts func(id string) []string, diffs func(id string) (added, removed int, ok bool)) string {
	if len(tasks) == 0 {
		return ""
	}
	r := newRail(tasks)
	muted := th.Fg(theme.RoleTextMuted)
	side := func(t api.WorkItem) string {
		switch {
		case needs(t.ID):
			return needsyou.Label(th)
		case date(t) != "":
			return muted.Render(date(t))
		}
		return ""
	}
	dates := 0
	for _, t := range tasks {
		dates = max(dates, ansi.StringWidth(side(t)))
	}
	text := max(w-4-2*r.width-dates, 1)
	if dates > 0 {
		text = max(text-2, 1)
	}
	var rows []row
	for i, t := range tasks {
		if i > 0 {
			rows = append(rows, row{cells: r.plain(2 * (i - 1))})
			if f := r.forkRows(i - 1); len(f) > 0 {
				for _, cells := range f {
					rows = append(rows, row{cells: cells})
				}
			} else {
				rows = append(rows, row{cells: r.plain(gap(i - 1))})
			}
		}
		isSel := t.ID == sel
		needsYou := needs(t.ID)
		title := th.Fg(theme.RoleTextStrong)
		if len(Waiting(tasks, t)) > 0 && !needsYou {
			title = th.Fg(theme.RoleTextMuted)
		}
		if isSel || needsYou {
			title = title.Bold(true)
		}
		head := title.Render(t.Title)
		if t.Assignee != "" {
			head += "  " + muted.Render(role(t.Assignee))
		}
		card := []string{head}
		normal := th.Fg(theme.RoleText)
		var below [][]span
		var desc []string
		if d := firstLine(t.Description); d != "" {
			desc = capLines(th.Fg(theme.RoleTextSecondary), wrapSpans([]span{{d, th.Fg(theme.RoleTextSecondary)}}, text), 1)
		}
		if blocked := titles(tasks, Waiting(tasks, t), t.ID); blocked != "" {
			var unblocks []string
			for _, x := range tasks {
				if x.ID != t.ID && slices.Contains(x.After, t.ID) {
					unblocks = append(unblocks, x.ID)
				}
			}
			next := "goal done"
			if len(unblocks) > 0 {
				next = titles(tasks, unblocks, t.ID)
			}
			below = append(below, []span{{"blocked by ", muted}, {blocked, normal}, {"   unblocks ", muted}, {next, normal}})
		}
		card = append(card, desc...)
		if reason := sentBack(t.Notes); reason != "" {
			card = append(card, capLines(th.Fg(theme.RoleTextSecondary), wrapSpans([]span{{"↺ sent back:", th.Fg(theme.RoleSentBack)}, {" " + reason, th.Fg(theme.RoleTextSecondary)}}, text), descLines)...)
		}
		for _, b := range below {
			card = append(card, wrapSpans(b, text)...)
		}
		var last []span
		add := func(s ...span) {
			if len(last) > 0 {
				last = append(last, span{"   ", muted})
			}
			last = append(last, s...)
		}
		if diffs != nil {
			if a, r, ok := diffs(t.ID); ok {
				add(span{fmt.Sprintf("+%d", a), th.Fg(theme.RoleAdded)}, span{" ", muted}, span{fmt.Sprintf("-%d", r), th.Fg(theme.RoleRemoved)})
			}
		}
		if a := approval(t, time.Now()); a != "" {
			add(span{a, muted})
		}
		if artifacts != nil {
			if names := artifacts(t.ID); len(names) > 0 {
				s := "▤ " + names[0]
				if len(names) > 1 {
					s += fmt.Sprintf(" +%d", len(names)-1)
				}
				add(span{s, th.Fg(theme.RoleLink)})
			}
		}
		if len(last) > 0 {
			card = append(card, wrapSpans(last, text)...)
		}
		for j, text := range card {
			c := row{cells: r.plain(2 * i), bar: isSel, text: text}
			if j == 0 {
				c.cells[r.col[i]] = cell{glyph: mark(th, t, isSel), fill: " ", styled: true}
				c.right = side(t)
			}
			rows = append(rows, c)
		}
	}
	last := gap(len(tasks) - 1)
	rows = append(rows, row{cells: r.plain(2 * (len(tasks) - 1))})
	if len(r.ends) > 0 {
		rows = append(rows, row{cells: r.connect(last, r.col[r.goal], r.ends, true, true)})
	} else {
		rows = append(rows, row{cells: r.plain(last)})
	}
	goal := r.plain(2 * len(tasks))
	goal[r.col[r.goal]] = cell{glyph: th.Fg(theme.RoleDone).Render("◇"), fill: " ", styled: true}
	rows = append(rows, row{cells: goal, text: th.Bold(theme.RoleTextStrong).Render("Goal done")})

	faint := th.Fg(theme.RoleTextFaint)
	cw := max(w-4-2*r.width, 0)
	lines := make([]string, len(rows))
	for i, rw := range rows {
		var b strings.Builder
		b.WriteString(selrow.Bar(th, rw.bar))
		for _, x := range rw.cells {
			if !x.styled && x.glyph != " " {
				x.glyph = faint.Render(x.glyph)
			}
			if x.fill == "─" {
				x.fill = faint.Render("─")
			}
			b.WriteString(x.glyph + x.fill)
		}
		b.WriteString("  ")
		if rw.text != "" {
			b.WriteString(layout.Spread(rw.text, rw.right, cw))
		}
		lines[i] = strings.TrimRight(layout.Fit(b.String(), w), " ")
	}
	return strings.Join(lines, "\n")
}
