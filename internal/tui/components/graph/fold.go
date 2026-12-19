package graph

import (
	"fmt"
	"slices"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/tui/theme"
)

type config struct {
	expanded map[string]bool
	review   *Review
}

// Option changes how Draw draws.
type Option func(*config)

// Expanded draws the runs of closed tasks named in runs as cards. A run is named by the ID of its first task.
func Expanded(runs map[string]bool) Option { return func(c *config) { c.expanded = runs } }

// Review is the task awaiting the person's approval whose card opens: its acceptance criteria, and under them the
// action row, with the keys that Approve, SendBack and Open are bound to.
type Review struct {
	ID                       string
	Criteria                 []string
	Approve, SendBack, Opens string
}

// Opened opens the card of the task r names, if it is the selected one, into its acceptance and the action row.
func Opened(r Review) Option { return func(c *config) { c.review = &r } }

// entries is what Draw has a row group for: a task, or a fold of a run of two or more closed tasks, unless the run is
// expanded.
func entries(tasks []api.WorkItem, expanded map[string]bool) []entry {
	var out []entry
	for i := 0; i < len(tasks); {
		j := i
		for j < len(tasks) && tasks[j].Status == closed {
			j++
		}
		if j-i < 2 || expanded[tasks[i].ID] {
			j = i + 1
		}
		out = append(out, entry{first: i, last: j - 1, fold: j-i >= 2})
		i = j
	}
	return out
}

// Folds are the runs of tasks Draw folds into one row, the IDs of each in order. The cursor rests on a fold as on one
// task, and a task of a fold is the selected one when its fold is.
func Folds(tasks []api.WorkItem, expanded map[string]bool) [][]string {
	var out [][]string
	for _, e := range entries(tasks, expanded) {
		if e.fold {
			out = append(out, slices.Collect(func(yield func(string) bool) {
				for _, t := range tasks[e.first : e.last+1] {
					if !yield(t.ID) {
						return
					}
				}
			}))
		}
	}
	return out
}

// foldRow is the row of a fold of the closed tasks run: how many there are, selected when sel is one of them.
func foldRow(th *theme.Theme, run []api.WorkItem, sel string, cells []cell) row {
	selected := slices.ContainsFunc(run, func(t api.WorkItem) bool { return t.ID == sel })
	style := th.Fg(theme.RoleTextMuted)
	if selected {
		style = th.Bold(theme.RoleTextStrong)
	}
	return row{cells: slices.Clone(cells), bar: selected, text: th.Fg(theme.RoleDone).Render("✓") + " " + style.Render(fmt.Sprintf("%d done", len(run)))}
}
