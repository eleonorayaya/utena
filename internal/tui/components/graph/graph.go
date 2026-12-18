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

// rail is the column of every task: where its line starts and ends, as positions, and the columns that join at the end.
type rail struct {
	start, end []int
	succ       [][]int
	goal       int
	ends       []int
}

func newRail(tasks []api.WorkItem) *rail {
	n := len(tasks)
	r := &rail{start: make([]int, n), end: make([]int, n), succ: make([][]int, n)}
	for j, t := range tasks {
		r.start[j] = 2 * j
		for i := range j {
			if tasks[i].ID != t.ID && slices.Contains(t.After, tasks[i].ID) {
				r.succ[i] = append(r.succ[i], j)
				r.start[j] = min(r.start[j], gap(i))
			}
		}
	}
	r.goal = -1
	for i := range tasks {
		switch {
		case len(r.succ[i]) > 0:
			r.end[i] = gap(i)
		case r.goal < 0:
			r.goal = i
		default:
			r.ends = append(r.ends, i)
			r.end[i] = gap(n - 1)
		}
	}
	r.end[r.goal] = 2 * n
	return r
}

func (r *rail) plain(at int) []cell {
	out := make([]cell, len(r.start))
	for c := range out {
		out[c] = cell{" ", " ", false}
		if r.start[c] <= at && at <= r.end[c] {
			out[c] = cell{"│", " ", false}
		}
	}
	return out
}

// connect is the row at position at that runs a line from column from to each of the columns to, or, when up is
// true, joins them into from. The column from ends here unless it runs on.
func (r *rail) connect(at, from int, to []int, up, runsOn bool) []cell {
	out := r.plain(at)
	hi := slices.Max(to)
	for c := from; c <= hi; c++ {
		fill, glyph := "─", "─"
		if c == hi {
			fill = " "
		}
		switch {
		case c == from && runsOn:
			glyph = "├"
		case c == from:
			glyph = "└"
		case slices.Contains(to, c):
			switch {
			case !up && r.start[c] < at && c == hi:
				glyph = "┤"
			case !up && r.start[c] < at:
				glyph = "┼"
			case c != hi && up:
				glyph = "┴"
			case c != hi:
				glyph = "┬"
			case up:
				glyph = "╯"
			default:
				glyph = "╮"
			}
		case out[c].glyph == "│":
			glyph = "┼"
		}
		out[c] = cell{glyph, fill, false}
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
			if s := r.succ[i-1]; len(s) > 0 {
				rows = append(rows, row{cells: r.connect(gap(i-1), i-1, s, false, false)})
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
				c.cells[i] = cell{glyph: mark(th, t, isSel), fill: " ", styled: true}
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
		rows = append(rows, row{cells: r.connect(last, r.goal, r.ends, true, true)})
	} else {
		rows = append(rows, row{cells: r.plain(last)})
	}
	goal := r.plain(2 * len(tasks))
	goal[r.goal] = cell{glyph: th.Fg(theme.RoleDone).Render("◇"), fill: " ", styled: true}
	rows = append(rows, row{cells: goal, text: th.Bold(theme.RoleTextStrong).Render("Goal done")})

	faint, brand := th.Fg(theme.RoleTextFaint), th.Fg(theme.RoleBrand)
	cw := max(w-4-2*len(tasks), 0)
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
