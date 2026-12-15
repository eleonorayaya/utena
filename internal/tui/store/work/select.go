package work

import (
	"sort"
	"time"

	"github.com/eleonorayaya/utena/internal/api"
)

// NeedYou is the count in the header: the tasks awaiting the caller's approval, and the open goals whose tasks
// are all closed, which wait for the person to add tasks or mark the goal done.
func NeedYou(s Store) int {
	n := len(AwaitingMyApproval(s))
	for _, it := range s.list.Items {
		if it.Type == "goal" && it.Status != "closed" && it.TasksClosed {
			n++
		}
	}
	return n
}

// AwaitingMyApproval are the tasks marked done, not closed, whose approver is the caller.
func AwaitingMyApproval(s Store) []api.WorkItem {
	if s.me == "" {
		return nil
	}
	var out []api.WorkItem
	for _, it := range s.list.Items {
		if it.Type != "goal" && it.Done && it.Status != "closed" && it.Approver == s.me {
			out = append(out, it)
		}
	}
	return out
}

// Progress is an open goal with a task in progress: how many of its tasks are closed, and the task in progress
// that changed last.
type Progress struct {
	Goal        api.WorkItem
	Done, Total int
	Task        api.WorkItem
	// Blocked is whether Task is paused.
	Blocked bool
}

// InProgress are the open goals with a task in progress, the most recently active first.
func InProgress(s Store) []Progress {
	paused := s.paused()
	tasks := map[string][]api.WorkItem{}
	for _, it := range s.list.Items {
		if it.Type == "task" {
			tasks[it.Parent] = append(tasks[it.Parent], it)
		}
	}
	var out []Progress
	for _, g := range s.list.Items {
		if g.Type != "goal" || g.Status == "closed" {
			continue
		}
		p := Progress{Goal: g, Total: len(tasks[g.ID])}
		found := false
		for _, t := range tasks[g.ID] {
			switch {
			case t.Status == "closed":
				p.Done++
			case t.Status == "in_progress" && (!found || Touched(t).After(Touched(p.Task))):
				p.Task, p.Blocked, found = t, paused(t), true
			}
		}
		if found {
			out = append(out, p)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := Touched(out[i].Task), Touched(out[j].Task)
		if !a.Equal(b) {
			return a.After(b)
		}
		return out[i].Goal.ID < out[j].Goal.ID
	})
	return out
}

// SinceCounts are the tasks closed after since, and the open tasks paused after since. A pause the server gave no
// time is not counted.
func SinceCounts(s Store, since time.Time) (done, blocked int) {
	pausedAt := map[string]time.Time{}
	for _, w := range s.list.WaitingOn {
		if w.AwaitType == api.AwaitPause && w.CreatedAt != nil {
			pausedAt[w.ID] = *w.CreatedAt
		}
	}
	pausedSince := func(it api.WorkItem) bool {
		for _, a := range it.After {
			if pausedAt[a].After(since) {
				return true
			}
		}
		return false
	}
	for _, it := range s.list.Items {
		switch {
		case it.Type != "task":
		case it.Status == "closed":
			if it.ClosedAt != nil && it.ClosedAt.After(since) {
				done++
			}
		case pausedSince(it):
			blocked++
		}
	}
	return done, blocked
}

// Touched is when the item last changed; zero when the server gave no time.
func Touched(it api.WorkItem) time.Time {
	switch {
	case it.UpdatedAt != nil:
		return *it.UpdatedAt
	case it.CreatedAt != nil:
		return *it.CreatedAt
	}
	return time.Time{}
}

// paused answers whether an item waits on a pause put on it by hand.
func (s Store) paused() func(api.WorkItem) bool {
	pauses := map[string]bool{}
	for _, w := range s.list.WaitingOn {
		if w.AwaitType == api.AwaitPause {
			pauses[w.ID] = true
		}
	}
	return func(it api.WorkItem) bool {
		for _, a := range it.After {
			if pauses[a] {
				return true
			}
		}
		return false
	}
}
