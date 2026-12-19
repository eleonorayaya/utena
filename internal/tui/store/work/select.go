package work

import (
	"strings"

	"github.com/eleonorayaya/utena/internal/api"
)

// NeedYou is the count in the header: the tasks awaiting the caller's approval, and the open goals whose tasks
// are all closed, which wait for the person to add tasks or mark the goal done.
func NeedYou(s Store) int { return len(NeedsMe(s)) }

// NeedsMe are the tasks awaiting the caller's approval, then the goals with all tasks done.
func NeedsMe(s Store) []api.WorkItem {
	out := AwaitingMyApproval(s)
	for _, it := range s.list.Items {
		if it.Type == "goal" && it.Status != "closed" && it.TasksClosed {
			out = append(out, it)
		}
	}
	return out
}

// DoneReason is the last note that starts with "Done by " (a note is a line of the notes), or nothing when a
// "Sent back by " note came after it.
func DoneReason(it api.WorkItem) string {
	var reason string
	for _, n := range api.NoteLines(it.Notes) {
		switch {
		case strings.HasPrefix(n, "Done by "):
			reason = n
		case strings.HasPrefix(n, "Sent back by "):
			reason = ""
		}
	}
	return reason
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
