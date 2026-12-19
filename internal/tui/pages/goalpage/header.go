package goalpage

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/tui/components/graph"
	"github.com/eleonorayaya/utena/internal/tui/components/needsyou"
	"github.com/eleonorayaya/utena/internal/tui/components/row"
	"github.com/eleonorayaya/utena/internal/tui/components/status"
	"github.com/eleonorayaya/utena/internal/tui/layout"
	"github.com/eleonorayaya/utena/internal/tui/theme"
)

const doneNode = "Goal done"

func stateRole(k status.Kind) theme.Role {
	switch k {
	case status.Done:
		return theme.RoleDone
	case status.Progress:
		return theme.RoleProgress
	case status.Needs:
		return theme.RoleNeeds
	case status.Blocked:
		return theme.RoleBlocked
	}
	return theme.RoleTextMuted
}

func day(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.Local().Format("Jan 2")
}

// workspace is the workspace of the goal's assignee, the part of its label before the dot.
func workspace(assignee string) string {
	ws, _, _ := strings.Cut(assignee, ".")
	return ws
}

// goalLine is "Goal · WORKSPACE · first date — last date", leaving out what the goal does not have.
func goalLine(g api.WorkItem) string {
	parts := []string{"Goal"}
	if ws := workspace(g.Assignee); ws != "" {
		parts = append(parts, ws)
	}
	last := g.ClosedAt
	if last == nil {
		last = g.UpdatedAt
	}
	first, to := day(g.CreatedAt), day(last)
	switch {
	case first != "" && to != "" && first != to:
		parts = append(parts, first+" — "+to)
	case first != "":
		parts = append(parts, first)
	case to != "":
		parts = append(parts, to)
	}
	return strings.Join(parts, " · ")
}

// nowLines is "Now" and the counts of the goal's tasks: done, in progress, blocked and awaiting the person, on one
// line, or one under the other when narrow; none when no count is above zero.
func (p *Page) nowLines(tasks []api.WorkItem) []string {
	t := p.theme
	var done, active, blocked int
	for _, x := range tasks {
		switch {
		case x.Status == "closed":
			done++
		case len(graph.Waiting(tasks, x)) > 0:
			blocked++
		case x.Status == "in_progress":
			active++
		}
	}
	var counts []string
	add := func(k status.Kind, n int, words string) {
		if n > 0 {
			counts = append(counts, k.Glyph(t)+t.Fg(theme.RoleTextSecondary).Render(" "+strconv.Itoa(n)+" "+words))
		}
	}
	add(status.Done, done, "done")
	add(status.Progress, active, "in progress")
	add(status.Blocked, blocked, "blocked")
	if n := needsyou.Tasks(p.work, p.id); n > 0 {
		counts = append(counts, needsyou.Count(t, n))
	}
	now := t.Fg(theme.RoleTextMuted).Render("Now")
	switch {
	case len(counts) == 0:
		return nil
	case layout.Narrow(p.width):
		out := []string{now}
		for _, c := range counts {
			out = append(out, "  "+c)
		}
		return out
	}
	return []string{now + "   " + strings.Join(counts, "   ")}
}

// header is the title with the state at the right, the goal line, the description and the Now counts.
func (p *Page) header(g api.WorkItem, tasks []api.WorkItem) []string {
	t := p.theme
	muted := t.Fg(theme.RoleTextMuted)
	k := status.Of(*p.work, g)
	word, role := strings.ToUpper(k.Word()[:1])+k.Word()[1:], stateRole(k)
	if w, r, ok := p.taskState(g, tasks); ok {
		word, role = w, r
	}
	out := []string{
		layout.Spread(row.Section(t, layout.Fit(g.Title, max(p.width-ansi.StringWidth(word)-2, 1))), t.Fg(role).Render(word), p.width),
		muted.Render(layout.Fit(goalLine(g), p.width)),
	}
	if p.agents != nil && p.agents.Starting(p.id) {
		out = append(out, muted.Render(layout.Fit("Starting an agent…", p.width)))
	}
	if lines := p.description(g); len(lines) > 0 {
		out = append(out, "")
		out = append(out, lines...)
	}
	if now := p.nowLines(tasks); len(now) > 0 {
		out = append(out, "")
		for _, l := range now {
			out = append(out, layout.Fit(l, p.width))
		}
	}
	return out
}

// taskState is the state of an open goal in words, from its tasks: how many await the person, else how many are
// in progress. It is not ok for a closed goal or one with neither, which keep the state word of the goal.
func (p *Page) taskState(g api.WorkItem, tasks []api.WorkItem) (string, theme.Role, bool) {
	if g.Status == "closed" {
		return "", "", false
	}
	if n := needsyou.Tasks(p.work, p.id); n > 0 {
		if n == 1 {
			return "1 task needs review", theme.RoleNeeds, true
		}
		return strconv.Itoa(n) + " tasks need review", theme.RoleNeeds, true
	}
	n := 0
	for _, x := range tasks {
		if x.Status == "in_progress" && len(graph.Waiting(tasks, x)) == 0 {
			n++
		}
	}
	switch n {
	case 0:
		return "", "", false
	case 1:
		return "1 task in progress", theme.RoleProgress, true
	}
	return strconv.Itoa(n) + " tasks in progress", theme.RoleProgress, true
}

// descriptionLines is how many lines of the description show until the person opens the rest.
const descriptionLines = 4

// description is the goal's description wrapped to the page: all of it, or while it is closed and longer than
// descriptionLines the first lines with the last ending in an ellipsis.
func (p *Page) description(g api.WorkItem) []string {
	if g.Description == "" {
		return nil
	}
	lines := strings.Split(ansi.Wrap(g.Description, p.width, ""), "\n")
	if p.full || len(lines) <= descriptionLines {
		return lines
	}
	lines = lines[:descriptionLines]
	lines[descriptionLines-1] = ansi.Truncate(strings.TrimRight(lines[descriptionLines-1], " "), max(p.width-1, 1), "") + "…"
	return lines
}

// clamped reports whether the description is longer than the lines it shows while closed.
func (p *Page) clamped() bool {
	g, _, ok := p.goal()
	return ok && g.Description != "" && len(strings.Split(ansi.Wrap(g.Description, p.width, ""), "\n")) > descriptionLines
}

// criteria are the lines of the goal's acceptance, without a list marker.
func criteria(acceptance string) []string {
	var out []string
	for _, l := range strings.Split(acceptance, "\n") {
		l = strings.TrimSpace(l)
		for _, m := range []string{"- ", "* "} {
			l = strings.TrimSpace(strings.TrimPrefix(l, m))
		}
		if l != "" {
			out = append(out, l)
		}
	}
	return out
}

// indentOf is the width of what comes before the Goal done title in the drawn graph, the column the cards' text starts at.
func indentOf(drawn string) int {
	lines := strings.Split(ansi.Strip(drawn), "\n")
	i := slices.IndexFunc(lines, func(l string) bool { return strings.HasSuffix(l, doneNode) })
	if i < 0 {
		return 0
	}
	return ansi.StringWidth(strings.TrimSuffix(lines[i], doneNode))
}

// acceptance is the Goal acceptance criteria after the Goal done node, each line marked ✓ once the goal is closed
// and ○ before, at the column of the cards' text, then when the goal was marked done.
func (p *Page) acceptance(g api.WorkItem, drawn string) []string {
	lines := criteria(g.Acceptance)
	if len(lines) == 0 && g.Status != "closed" {
		return nil
	}
	t := p.theme
	muted := t.Fg(theme.RoleTextMuted)
	pad := strings.Repeat(" ", min(indentOf(drawn), max(p.width-20, 0)))
	out := []string{""}
	if len(lines) > 0 {
		met, glyph := g.Status == "closed", t.Fg(theme.RoleTextMuted).Render("○")
		if met {
			glyph = t.Fg(theme.RoleDone).Render("✓")
		}
		out = append(out, pad+muted.Render("Goal acceptance criteria"))
		for _, l := range lines {
			wrapped := strings.Split(ansi.Wrap(l, max(p.width-len(pad)-2, 1), ""), "\n")
			for i, w := range wrapped {
				lead := "  "
				if i == 0 {
					lead = glyph + " "
				}
				out = append(out, pad+lead+t.Fg(theme.RoleText).Render(w))
			}
		}
	}
	if g.Status == "closed" && g.ClosedAt != nil {
		if len(lines) > 0 {
			out = append(out, "")
		}
		out = append(out, pad+muted.Render("Marked done · "+g.ClosedAt.Local().Format("15:04")))
	}
	return out
}
