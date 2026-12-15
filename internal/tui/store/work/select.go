package work

import "github.com/eleonorayaya/utena/internal/api"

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
