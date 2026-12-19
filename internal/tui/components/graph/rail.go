package graph

import (
	"slices"
	"sort"

	"github.com/eleonorayaya/utena/internal/api"
)

// free is the label of a column no line runs in.
const free = -1

type arms struct{ up, down, left, right bool }

var glyphs = map[arms]string{
	{up: true, down: true}: "│", {left: true, right: true}: "─",
	{up: true, right: true}: "└", {up: true, left: true}: "╯",
	{down: true, right: true}: "╭", {down: true, left: true}: "╮",
	{up: true, down: true, right: true}: "├", {up: true, down: true, left: true}: "┤",
	{left: true, right: true, down: true}: "┬", {left: true, right: true, up: true}: "┴",
	{up: true, down: true, left: true, right: true}: "┼",
}

// diagonal is the glyph of a line that moves one column to the left between two rows: it comes in from the upper
// right and leaves at the lower left, drawn between the two columns.
const diagonal = "╱"

// entry is what the rail draws one row group for: a task, or a fold of the closed tasks first to last.
type entry struct {
	first, last int
	fold        bool
}

// rail is the lanes beside the cards, simulated entry by entry from the top. Every lane is labelled with the entry it
// runs to, the Goal done node being entry len(entries); a lane starts under the card of the entry it leaves, in the
// column of that card or the leftmost free one, and a second line to the same entry joins the lane that is there.
// After every card the lanes left-pack: a lane with a free column on its left moves into it, one column per row, over
// a diagonal.
type rail struct {
	slot   []int      // the column of the mark of each entry, and of the Goal done node last
	during [][]cell   // the rail on the lines of a card below its mark line: the lane the card leaves runs on
	after  [][][]cell // the rows between a card and the next one: the first runs on from the card
	width  int
}

// plan is the edges the rail draws: each entry's targets in order, an entry being a task or the Goal done node.
type plan [][]int

func blank() cell { return cell{" ", " ", false} }

func plain(lanes []int) []cell {
	out := make([]cell, len(lanes))
	for c, l := range lanes {
		out[c] = blank()
		if l != free {
			out[c] = cell{"│", " ", false}
		}
	}
	return out
}

// connect is the row that runs a line from column from to each column in to, while the lanes cur run down. The column
// from runs on below the row when runsOn is true. A line that crosses a lane is drawn ╪, so it does not read as a
// join; a row never runs past the column it joins.
func connect(cur []int, from int, to []int, runsOn bool) []cell {
	out := plain(cur)
	lo, hi := min(from, slices.Min(to)), max(from, slices.Max(to))
	for c := lo; c <= hi; c++ {
		a, crossing := arms{left: c > lo, right: c < hi}, false
		switch {
		case c == from:
			a.up, a.down = true, runsOn
		case slices.Contains(to, c):
			a.up, a.down = cur[c] != free, true
		case cur[c] != free:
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

// shift is the row where every lane with a free column on its left moves into it, and the lanes after the move.
func shift(lanes []int) (row []cell, next []int, moved bool) {
	row, next = plain(lanes), slices.Clone(lanes)
	for c := 1; c < len(next); c++ {
		if next[c] != free && next[c-1] == free {
			next[c-1], next[c], moved = next[c], free, true
			row[c], row[c-1] = blank(), cell{" ", diagonal, false}
		}
	}
	return row, next, moved
}

// slotFor is the leftmost free column, a new one when there is none.
func slotFor(lanes []int) ([]int, int) {
	if c := slices.Index(lanes, free); c >= 0 {
		return lanes, c
	}
	return append(lanes, free), len(lanes)
}

// simulate lays out the rail for the entries, drawing the lanes of targets. A target is the index of a later entry,
// or len(ents) for the Goal done node.
func simulate(ents []entry, targets plan) *rail {
	n := len(ents)
	r := &rail{slot: make([]int, n+1), during: make([][]cell, n+1), after: make([][][]cell, n)}
	var lanes []int
	for i := 0; i <= n; i++ {
		if i < n && ents[i].fold {
			r.slot[i] = -1
			r.during[i] = plain(lanes)
		} else {
			m := slices.Index(lanes, i)
			if m < 0 {
				lanes, m = slotFor(lanes)
			}
			lanes[m], r.slot[i] = i, m
			r.during[i] = plain(lanes)
			if i == n || len(targets[i]) == 0 {
				r.during[i][m] = blank()
			}
		}
		r.width = max(r.width, len(lanes))
		if i == n {
			break
		}
		var rows [][]cell
		if m := r.slot[i]; m >= 0 {
			rows, lanes = leave(lanes, m, i, targets[i])
		} else {
			rows = [][]cell{plain(lanes)}
		}
		if row, next, moved := shift(lanes); moved {
			rows, lanes = append(rows, row), next
		}
		if len(rows) < 2 {
			rows = append(rows, plain(lanes))
		}
		r.after[i], r.width = rows, max(r.width, len(lanes))
	}
	pad := func(cells []cell) []cell {
		return slices.Concat(cells, slices.Repeat([]cell{blank()}, r.width-len(cells)))
	}
	for i := range r.during {
		r.during[i] = pad(r.during[i])
	}
	for _, rows := range r.after {
		for k := range rows {
			rows[k] = pad(rows[k])
		}
	}
	return r
}

// leave is the rows below the card of entry i in column m, where its lines to targets leave, and the lanes after
// them. The first row runs on from the card. Lines to targets that have no lane yet start new lanes, the first in
// column m and the others in the leftmost free columns, all in one row; each line to a target that has a lane joins
// it in a row of its own.
func leave(lanes []int, m, i int, targets []int) ([][]cell, []int) {
	var starts, joins []int
	for _, t := range targets {
		if k := slices.Index(lanes, t); k >= 0 {
			joins = append(joins, k)
		} else {
			starts = append(starts, t)
		}
	}
	cur := slices.Clone(lanes)
	if len(targets) == 0 {
		row := plain(lanes)
		row[m], cur[m] = blank(), free
		return [][]cell{row}, cur
	}
	rows := [][]cell{plain(lanes)}
	var forks []int
	cur[m] = free
	for j, t := range starts {
		c := m
		if j > 0 {
			cur, c = slotFor(cur)
			forks = append(forks, c)
		}
		cur[c] = t
	}
	// the lanes the rows draw over, with the new ones not yet there
	over := slices.Clone(lanes)
	over = slices.Concat(over, slices.Repeat([]int{free}, len(cur)-len(over)))
	runs := len(starts) > 0
	if len(forks) > 0 {
		rows = append(rows, connect(over, m, forks, runs || len(joins) > 0))
		for _, c := range forks {
			over[c] = cur[c]
		}
	}
	for j, k := range joins {
		rows = append(rows, connect(over, m, []int{k}, runs || j < len(joins)-1))
	}
	return rows, cur
}

// newRail chooses the edges to draw and lays out the rail. Of the lines from every blocker to the task that waits on
// it, those another path reaches the task through are left out; so are those into or out of a fold. The lines are then
// added in the order of the tasks they reach, a line to the Goal done node from each task nothing waits on last, and
// one that would make the rail wider than limit columns is left out.
func newRail(tasks []api.WorkItem, ents []entry, limit int) *rail {
	n := len(ents)
	of := make([]int, len(tasks))
	for e, en := range ents {
		for t := en.first; t <= en.last; t++ {
			of[t] = e
			if en.fold {
				of[t] = -1
			}
		}
	}
	blockers, waited := make([][]int, n), make([]bool, n)
	ancestors := make([][]bool, n)
	for e, en := range ents {
		ancestors[e] = make([]bool, n)
		if en.fold {
			continue
		}
		for j := range en.first {
			if b := of[j]; b >= 0 && tasks[j].ID != tasks[en.first].ID && slices.Contains(tasks[en.first].After, tasks[j].ID) {
				blockers[e] = append(blockers[e], b)
				waited[b] = true
				ancestors[e][b] = true
				for a, ok := range ancestors[b] {
					ancestors[e][a] = ancestors[e][a] || ok
				}
			}
		}
	}
	type edge struct{ from, to int }
	var edges []edge
	for e := range blockers {
		for _, b := range blockers[e] {
			if !slices.ContainsFunc(blockers[e], func(o int) bool { return o != b && ancestors[o][b] }) {
				edges = append(edges, edge{b, e})
			}
		}
	}
	for b, en := range ents {
		if !en.fold && !waited[b] {
			edges = append(edges, edge{b, n})
		}
	}
	sort.SliceStable(edges, func(i, j int) bool { return edges[i].to < edges[j].to })
	targets := make(plan, n)
	for _, e := range edges {
		targets[e.from] = append(targets[e.from], e.to)
	}
	if r := simulate(ents, targets); r.width <= limit {
		return r
	}
	targets = make(plan, n)
	best := simulate(ents, targets)
	for _, e := range edges {
		targets[e.from] = append(targets[e.from], e.to)
		if r := simulate(ents, targets); r.width <= limit {
			best = r
		} else {
			targets[e.from] = targets[e.from][:len(targets[e.from])-1]
		}
	}
	return best
}
