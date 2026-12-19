// Package needsyou is the mark the pages put on what waits for the person: a ◆ in the needs colour, and the
// words that go with it. An item needs the person when work.NeedsMe lists it (a task awaiting their approval, or
// a goal with all its tasks done), or is a goal with a task that awaits them.
package needsyou

import (
	"slices"
	"strconv"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/tui/store/work"
	"github.com/eleonorayaya/utena/internal/tui/theme"
)

// Mark is the ◆ alone.
func Mark(t *theme.Theme) string { return t.Fg(theme.RoleNeeds).Render("◆") }

// Label is the mark with "needs you", for one item.
func Label(t *theme.Theme) string {
	return Mark(t) + t.Fg(theme.RoleTextSecondary).Render(" needs you")
}

// Count is the mark with "N need you", for a number of items.
func Count(t *theme.Theme, n int) string {
	return Mark(t) + t.Fg(theme.RoleTextSecondary).Render(" "+strconv.Itoa(n)+" need you")
}

// Tasks is how many tasks under the goal with this ID await the person's approval.
func Tasks(w *work.Store, goal string) int {
	return len(slices.DeleteFunc(work.AwaitingMyApproval(*w), func(it api.WorkItem) bool { return it.Parent != goal }))
}

// Is is true when the item with this ID needs the person (work.NeedsMe: a task awaiting their approval, or a goal
// with all its tasks done), or has a task under it that awaits them.
func Is(w *work.Store, id string) bool {
	return slices.ContainsFunc(work.NeedsMe(*w), func(it api.WorkItem) bool { return it.ID == id || it.Parent == id })
}
