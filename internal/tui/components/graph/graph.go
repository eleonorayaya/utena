// Package graph draws the tasks of a goal as a rail beside one card per task. A line runs from a blocker inside the
// goal down to the task that waits on it, unless the task is also reached through another of its blockers; the lines
// of the tasks nothing waits on run on to the Goal done node. A task sits in the column its line arrives in, so a chain
// is one column, and lanes left-pack: when a lane ends, those on its right move into the free column over a ╱. The
// rail is at most a quarter of the width, and a line that does not fit is not drawn; the card still names the
// blocker. A run of closed tasks folds into one row. A line that crosses another column is drawn ╪, so it does not
// read as a join.
package graph

import (
	"cmp"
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

func mark(th *theme.Theme, t api.WorkItem, selected, needsYou bool) string {
	switch {
	case needsYou:
		return needsyou.Mark(th)
	case t.Status == closed:
		return th.Fg(theme.RoleDone).Render("✓")
	case t.Status == "in_progress" || selected:
		return th.Fg(theme.RoleBrand).Render("●")
	}
	return th.Fg(theme.RoleTextMuted).Render("○")
}

// Draw is the rail and a card per task of the ordered tasks, w wide, then the Goal done node. A run of two or more
// closed tasks is one row, "✓ N done", unless Expanded names it. A card is the title, its
// role and date (or that it needs the person), the first line of the description cut to one line with an ellipsis, and, while the task waits, what it
// is blocked by and unblocks. The date stays right-aligned on the title row, and the lines below it wrap to the width
// left of the date column. The selected task has a bar at the left and a bold title.
func Draw(th *theme.Theme, tasks []api.WorkItem, sel string, w int, needs func(id string) bool, artifacts func(id string) []string, diffs func(id string) (added, removed int, ok bool), opts ...Option) string {
	if len(tasks) == 0 {
		return ""
	}
	var cfg config
	for _, o := range opts {
		o(&cfg)
	}
	ents := entries(tasks, cfg.expanded)
	r := newRail(tasks, ents, max(w/8, 3))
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
	phone := layout.Narrow(w)
	dates := 0
	for _, en := range ents {
		if !en.fold && !phone {
			dates = max(dates, ansi.StringWidth(side(tasks[en.first])))
		}
	}
	text := max(w-4-2*r.width-dates, 1)
	if dates > 0 {
		text = max(text-2, 1)
	}
	var rows []row
	for i, en := range ents {
		if en.fold {
			rows = append(rows, foldRow(th, tasks[en.first:en.last+1], sel, r.during[i]))
			for _, cells := range r.after[i] {
				rows = append(rows, row{cells: cells})
			}
			continue
		}
		t := tasks[en.first]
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
		if needsYou { // the person approves by ID, so the card they act on shows it
			room := max(w-4-2*r.width, 0)
			if !phone { // the side and the role share the title's row; on a phone they sit on the line below
				room -= ansi.StringWidth(side(t)) + 1
				if t.Assignee != "" {
					room -= 2 + ansi.StringWidth(role(t.Assignee))
				}
			}
			head = selrow.WithID(th, head, t.ID, room)
		}
		if t.Assignee != "" && !phone {
			head += "  " + muted.Render(role(t.Assignee))
		}
		card := []string{head}
		normal := th.Fg(theme.RoleText)
		var below [][]span
		var desc []string
		if d := firstLine(t.Description); d != "" {
			desc = capLines(th.Fg(theme.RoleTextSecondary), wrapSpans([]span{{d, th.Fg(theme.RoleTextSecondary)}}, text), 1)
		}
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
		if phone { // the selected card says what it follows and what follows it, on a line each
			after := cmp.Or(titles(tasks, t.After, t.ID), "start")
			below = append(below, []span{{"after ", muted}, {after, normal}}, []span{{"then  ", muted}, {next, normal}})
		} else if blocked := titles(tasks, Waiting(tasks, t), t.ID); blocked != "" {
			// The two clauses stay whole: on one line when both fit, else one line (or more) each.
			by := []span{{"blocked by ", muted}, {blocked, normal}}
			un := []span{{"unblocks ", muted}, {next, normal}}
			if len(wrapSpans(append(append(slices.Clone(by), span{"   ", muted}), un...), text)) == 1 {
				below = append(below, append(append(slices.Clone(by), span{"   ", muted}), un...))
			} else {
				below = append(below, by, un)
			}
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
		if phone { // every card has its role and date under the title; only the selected one opens
			var meta []string
			if t.Assignee != "" {
				meta = append(meta, muted.Render(role(t.Assignee)))
			}
			if s := side(t); s != "" {
				meta = append(meta, s)
			}
			if !isSel {
				card = card[:1]
			}
			if len(meta) > 0 {
				card = slices.Insert(card, 1, strings.Join(meta, muted.Render(" · ")))
			}
		}
		if rv := cfg.review; rv != nil && isSel && rv.ID == t.ID {
			card = append(card, reviewLines(th, *rv, text)...)
		}
		for j, text := range card {
			c := row{cells: slices.Clone(r.during[i]), bar: isSel, text: text}
			if j == 0 {
				c.cells[r.slot[i]] = cell{glyph: mark(th, t, isSel, needsYou), fill: " ", styled: true}
				if !phone {
					c.right = side(t)
				}
			}
			rows = append(rows, c)
		}
		for _, cells := range r.after[i] {
			rows = append(rows, row{cells: cells})
		}
	}
	goal := slices.Clone(r.during[len(ents)])
	goal[r.slot[len(ents)]] = cell{glyph: th.Fg(theme.RoleDone).Render("◇"), fill: " ", styled: true}
	rows = append(rows, row{cells: goal, text: th.Bold(theme.RoleTextStrong).Render("Goal done")})

	return strings.Join(render(th, rows, r, w), "\n")
}

// reviewLines is what an opened card adds: the acceptance bullets, then the action row, in the style of the task
// page's, "a Approve   s Send back   enter Open task". The row takes one line when it fits the width and a line per
// action when it does not.
func reviewLines(th *theme.Theme, rv Review, width int) []string {
	var out []string
	for _, c := range rv.Criteria {
		for i, l := range wrapSpans([]span{{c, th.Fg(theme.RoleTextSecondary)}}, max(width-2, 1)) {
			lead := "  "
			if i == 0 {
				lead = th.Fg(theme.RoleTextMuted).Render("• ")
			}
			out = append(out, lead+l)
		}
	}
	second := th.Fg(theme.RoleTextSecondary)
	acts := []string{
		th.Filled(theme.RoleBrand, theme.RoleOnBrand).Render(" " + rv.Approve + "  Approve "),
		second.Render(rv.SendBack + "  Send back"),
		second.Render(rv.Opens + "  Open task"),
	}
	one := strings.Join(acts, "   ")
	if ansi.StringWidth(one) <= width {
		return append(out, "", one)
	}
	return append(append(out, ""), acts...)
}

// Compact is the rail with one line per task, its mark and title, and the Goal done node. The task with the sel ID
// has the bar and a bold title; a line is only drawn between two tasks where a branch forks or joins.
func Compact(th *theme.Theme, tasks []api.WorkItem, sel string, w int) string {
	if len(tasks) == 0 {
		return ""
	}
	ents := make([]entry, len(tasks))
	for i := range tasks {
		ents[i] = entry{first: i, last: i}
	}
	r := newRail(tasks, ents, max(w/8, 3))
	var rows []row
	for i, t := range tasks {
		isSel := t.ID == sel
		title := th.Fg(theme.RoleText)
		switch {
		case isSel:
			title = th.Bold(theme.RoleTextStrong)
		case t.Status == closed || len(Waiting(tasks, t)) > 0:
			title = th.Fg(theme.RoleTextMuted)
		}
		c := row{cells: slices.Clone(r.during[i]), bar: isSel, text: title.Render(t.Title)}
		c.cells[r.slot[i]] = cell{glyph: mark(th, t, isSel, false), fill: " ", styled: true}
		rows = append(rows, c)
		for _, cells := range r.after[i] {
			if bends(cells) {
				rows = append(rows, row{cells: cells})
			}
		}
	}
	n := len(tasks)
	goal := slices.Clone(r.during[n])
	goal[r.slot[n]] = cell{glyph: th.Fg(theme.RoleDone).Render("◇"), fill: " ", styled: true}
	rows = append(rows, row{cells: goal, text: th.Bold(theme.RoleTextStrong).Render("Goal done")})
	return strings.Join(render(th, rows, r, w), "\n")
}

// bends reports whether a rail row has more than lanes running straight down: a fork, a join or a lane moving over.
func bends(cells []cell) bool {
	return slices.ContainsFunc(cells, func(c cell) bool { return (c.glyph != "│" && c.glyph != " ") || c.fill != " " })
}

// render draws the rows: the bar, the rail cells, then the text, with its right part at the right edge.
func render(th *theme.Theme, rows []row, r *rail, w int) []string {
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
			if x.fill == "─" || x.fill == diagonal {
				x.fill = faint.Render(x.fill)
			}
			b.WriteString(x.glyph + x.fill)
		}
		b.WriteString("  ")
		if rw.text != "" {
			b.WriteString(layout.Spread(rw.text, rw.right, cw))
		}
		lines[i] = strings.TrimRight(layout.Fit(b.String(), w), " ")
	}
	return lines
}
