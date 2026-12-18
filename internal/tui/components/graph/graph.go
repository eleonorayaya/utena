// Package graph draws the tasks of a goal as a rail beside one card per task. Every task has a column of its own,
// in order, and a line runs from each blocker inside the goal down to its task. The columns that are not waited on
// run on to the Goal done node.
package graph

import (
	"slices"
	"strings"
	"time"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/tui/components/needsyou"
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

// rail gives every task a column. A column is busy from a task's row down to the row of the last task that waits
// on it, or down to Goal done when nothing waits on it; a task takes the lowest column that is free. A line runs from
// each blocker inside the goal to its task: down the column when they share one, else across the row below the
// blocker's card and down the task's column.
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
	first, last := make([]int, n), make([]int, n)
	for t := range tasks {
		first[t], last[t] = 2*t, 2*n+1
		for _, b := range blockers[t] {
			first[t] = min(first[t], gap(b))
		}
		if len(succ[t]) > 0 {
			last[t] = 2 * slices.Max(succ[t])
		}
	}
	r := &rail{col: make([]int, n), forks: make([][]int, n), runs: make([]bool, n), goal: -1}
	for t := range tasks {
		for !r.free(t, first, last, blockers) {
			r.col[t]++
		}
		r.width = max(r.width, r.col[t]+1)
	}
	for t := range tasks {
		for _, b := range blockers[t] {
			if r.col[b] == r.col[t] {
				r.runs[b] = true
				r.segs = append(r.segs, seg{r.col[t], 2 * b, 2 * t})
				continue
			}
			r.segs = append(r.segs, seg{r.col[t], gap(b), 2 * t})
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

// free reports whether the column t is trying can hold it: no earlier task in it is busy where t's lines run,
// except a blocker whose last dependant is t, whose column t continues below its mark.
func (r *rail) free(t int, first, last []int, blockers [][]int) bool {
	for x := range t {
		if r.col[x] != r.col[t] || first[x] > last[t] || first[t] > last[x] {
			continue
		}
		if slices.Contains(blockers[t], x) && last[x] == 2*t && first[t] >= 2*x {
			continue
		}
		return false
	}
	return true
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
		a := arms{left: c > lo, right: c < hi}
		switch {
		case c == from:
			a.up, a.down = true, runsOn
		case slices.Contains(to, c):
			a.up, a.down = up || r.carries(c, at), !up
		case r.active(c, at):
			a.up, a.down = true, true
		}
		fill := "─"
		if c == hi {
			fill = " "
		}
		out[c] = cell{glyphs[a], fill, false}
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

func mark(th *theme.Theme, t api.WorkItem, selected bool) string {
	switch {
	case t.Status == closed:
		return th.Fg(theme.RoleDone).Render("✓")
	case t.Status == "in_progress" || selected:
		return th.Fg(theme.RoleBrand).Render("●")
	}
	return th.Fg(theme.RoleTextMuted).Render("○")
}

// Draw is the rail and a card per task of the ordered tasks, w wide, then the Goal done node. A card is the title,
// its role and date (or that it needs the person), the first line of the description, and, while the task waits, what it is blocked by and
// unblocks. The selected task has a bar at the left and a bold title.
func Draw(th *theme.Theme, tasks []api.WorkItem, sel string, w int, needs func(id string) bool) string {
	if len(tasks) == 0 {
		return ""
	}
	r := newRail(tasks)
	muted := th.Fg(theme.RoleTextMuted)
	var rows []row
	for i, t := range tasks {
		if i > 0 {
			if f := r.forks[i-1]; len(f) > 0 {
				rows = append(rows, row{cells: r.connect(gap(i-1), r.col[i-1], f, false, r.runs[i-1])})
			} else {
				rows = append(rows, row{cells: r.plain(gap(i - 1))})
			}
		}
		isSel := t.ID == sel
		title := th.Fg(theme.RoleText)
		if isSel {
			title = th.Bold(theme.RoleTextStrong)
		}
		head := title.Render(t.Title)
		if t.Assignee != "" {
			head += "  " + muted.Render(role(t.Assignee))
		}
		card := []string{head}
		if d := firstLine(t.Description); d != "" {
			card = append(card, th.Fg(theme.RoleTextSecondary).Render(d))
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
			card = append(card, muted.Render("blocked by "+blocked+"   unblocks "+next))
		}
		for j, text := range card {
			c := row{cells: r.plain(2 * i), bar: isSel, text: text}
			if j == 0 {
				c.cells[r.col[i]] = cell{glyph: mark(th, t, isSel), fill: " ", styled: true}
				switch {
				case needs(t.ID):
					c.right = needsyou.Label(th)
				case date(t) != "":
					c.right = muted.Render(date(t))
				}
			}
			rows = append(rows, c)
		}
	}
	last := gap(len(tasks) - 1)
	if len(r.ends) > 0 {
		rows = append(rows, row{cells: r.connect(last, r.col[r.goal], r.ends, true, true)})
	} else {
		rows = append(rows, row{cells: r.plain(last)})
	}
	goal := r.plain(2 * len(tasks))
	goal[r.col[r.goal]] = cell{glyph: th.Fg(theme.RoleDone).Render("◇"), fill: " ", styled: true}
	rows = append(rows, row{cells: goal, text: th.Bold(theme.RoleTextStrong).Render("Goal done")})

	faint, brand := th.Fg(theme.RoleTextFaint), th.Fg(theme.RoleBrand)
	cw := max(w-4-2*r.width, 0)
	lines := make([]string, len(rows))
	for i, rw := range rows {
		var b strings.Builder
		if rw.bar {
			b.WriteString(brand.Render("▌") + " ")
		} else {
			b.WriteString("  ")
		}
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
