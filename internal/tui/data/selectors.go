package data

import (
	"sort"
	"time"

	"github.com/eleonorayaya/utena/internal/api"
)

// NeedYou is the count in the header: the tasks waiting for the person's approval, and the goals whose tasks
// are all done and wait for the person to add tasks or mark the goal done.
func NeedYou(s State) int {
	n := len(AwaitingMyApproval(s))
	for _, it := range s.server.Items {
		if it.Type == "goal" && it.Status != "closed" && it.TasksClosed {
			n++
		}
	}
	return n
}

// AwaitingMyApproval are the tasks marked done, not closed, whose approver is the caller.
func AwaitingMyApproval(s State) []api.WorkItem {
	if s.me == "" {
		return nil
	}
	var out []api.WorkItem
	for _, it := range s.server.Items {
		if it.Type != "goal" && it.Done && it.Status != "closed" && it.Approver == s.me {
			out = append(out, it)
		}
	}
	return out
}

// GoalOf is the goal an item belongs to, climbing through parent tasks.
func GoalOf(s State, id string) (api.WorkItem, bool) {
	it, ok := s.Item(id)
	for range 16 {
		if !ok {
			return api.WorkItem{}, false
		}
		if it.Type == "goal" {
			return it, true
		}
		it, ok = s.Item(it.Parent)
	}
	return api.WorkItem{}, false
}

// Paused reports whether the item has a pause of its own: a wait put on it by hand.
func Paused(s State, id string) bool {
	it, ok := s.Item(id)
	return ok && paused(s, it)
}

func paused(s State, it api.WorkItem) bool {
	for _, a := range it.After {
		for _, g := range s.server.WaitingOn {
			if g.ID == a && g.AwaitType == api.AwaitPause {
				return true
			}
		}
	}
	return false
}

// GoalRow is an open goal with work going on under it.
type GoalRow struct {
	Goal api.WorkItem
	// Done and Total count the goal's own tasks.
	Done, Total int
	// Task is the task in progress that matters: a paused one first, else the latest.
	Task api.WorkItem
	// Paused reports whether Task is paused.
	Paused bool
	// Activity is when any task of the goal in progress last changed.
	Activity time.Time
	taskAt   time.Time
}

// InProgressGoals are the open goals, not paused themselves, with a task in progress, latest activity first.
func InProgressGoals(s State) []GoalRow {
	rows := map[string]*GoalRow{}
	for _, it := range s.server.Items {
		if it.Type == "gate" || it.AwaitType != "" || it.Type == "goal" {
			continue
		}
		g, ok := GoalOf(s, it.ID)
		if !ok || g.Status == "closed" || paused(s, g) {
			continue
		}
		row := rows[g.ID]
		if row == nil {
			row = &GoalRow{Goal: g}
			rows[g.ID] = row
		}
		if it.Parent == g.ID {
			row.Total++
			if it.Status == "closed" {
				row.Done++
			}
		}
		if it.Status != "in_progress" {
			continue
		}
		p, t := paused(s, it), stamp(it)
		if row.Task.ID == "" || p && !row.Paused || p == row.Paused && t.After(row.taskAt) {
			row.Task, row.Paused, row.taskAt = it, p, t
		}
		if t.After(row.Activity) {
			row.Activity = t
		}
	}
	var out []GoalRow
	for _, r := range rows {
		if r.Task.ID != "" {
			out = append(out, *r)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].Activity.Equal(out[j].Activity) {
			return out[i].Activity.After(out[j].Activity)
		}
		return out[i].Goal.ID < out[j].Goal.ID
	})
	return out
}

func stamp(it api.WorkItem) time.Time {
	if it.UpdatedAt != nil {
		return *it.UpdatedAt
	}
	if it.CreatedAt != nil {
		return *it.CreatedAt
	}
	return time.Time{}
}
