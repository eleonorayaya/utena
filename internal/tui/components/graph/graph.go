// Package graph draws the tasks of a goal one per line, blockers first, each indented by how many steps of --after
// sit above it, so tasks that can run in parallel line up.
package graph

import (
	"slices"
	"strings"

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

// Draw is one line per task of the ordered tasks, w wide: a marker, the indent, the title, and on the right the
// status, or what the task waits on; a task that needs the person says so instead. The selected task is marked
// and bold.
func Draw(th *theme.Theme, tasks []api.WorkItem, sel string, w int, needs func(id string) bool) string {
	lines := make([]string, len(tasks))
	for i, t := range tasks {
		mark, title := "  ", th.Fg(theme.RoleText)
		if t.ID == sel {
			mark, title = "▸ ", th.Bold(theme.RoleTextStrong)
		}
		right := th.Fg(theme.RoleTextMuted).Render(t.Status)
		if needs(t.ID) {
			right = needsyou.Label(th)
		} else if wait := Waiting(tasks, t); len(wait) > 0 {
			right = th.Fg(theme.RoleTextMuted).Render("waits on " + strings.Join(wait, ", "))
		}
		left := mark + strings.Repeat("  ", depth(tasks, t, nil)) + title.Render(t.Title)
		lines[i] = layout.Spread(left, right, w)
	}
	return strings.Join(lines, "\n")
}
