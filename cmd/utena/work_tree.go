package main

import (
	"io"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/eleonorayaya/utena/internal/api"
)

const taskIndent = "  "

type treeRow struct {
	item    api.WorkItem
	task    bool
	state   string
	waits   []string
	blocked bool
}

type treeGoal struct {
	goal  treeRow
	tasks []treeRow
}

type workTree struct {
	goals    []treeGoal
	detached []treeRow
}

func buildWorkTree(list api.WorkListResponse) workTree {
	known := make(map[string]api.WorkItem, len(list.Items)+len(list.WaitingOn))
	for _, it := range list.WaitingOn {
		known[it.ID] = it
	}
	goals := map[string]bool{}
	for _, it := range list.Items {
		known[it.ID] = it
		if it.Type == "goal" {
			goals[it.ID] = true
		}
	}
	var roots []api.WorkItem
	children := map[string][]api.WorkItem{}
	var detached []api.WorkItem
	for _, it := range list.Items {
		switch {
		case it.Type == "goal":
			roots = append(roots, it)
		case goals[it.Parent]:
			children[it.Parent] = append(children[it.Parent], it)
		default:
			detached = append(detached, it)
		}
	}
	sortByID(roots)
	sortByID(detached)
	row := func(it api.WorkItem, task bool, state func(waits []string) string) treeRow {
		waits := waitsOn(it, known)
		return treeRow{item: it, task: task, state: state(waits), waits: waits, blocked: paused(it, known)}
	}
	var tree workTree
	for _, goal := range roots {
		goalWaits := waitsOn(goal, known)
		g := treeGoal{}
		var taskStates []string
		for _, task := range inAfterOrder(children[goal.ID]) {
			r := row(task, true, func(waits []string) string { return taskState(task, len(waits) > 0, goalIsWaiting(goal, goalWaits)) })
			g.tasks = append(g.tasks, r)
			taskStates = append(taskStates, r.state)
		}
		g.goal = row(goal, false, func([]string) string { return rollupState(goal, goalWaits, taskStates) })
		tree.goals = append(tree.goals, g)
	}
	for _, task := range detached {
		tree.detached = append(tree.detached, row(task, false, func(waits []string) string { return taskState(task, len(waits) > 0, false) }))
	}
	return tree
}

func (t workTree) rows() []treeRow {
	var out []treeRow
	for _, g := range t.goals {
		out = append(out, g.goal)
		out = append(out, g.tasks...)
	}
	return append(out, t.detached...)
}

func printWorkTree(w io.Writer, list api.WorkListResponse) {
	var rows [][]string
	for _, r := range buildWorkTree(list).rows() {
		indent := ""
		if r.task {
			indent = taskIndent
		}
		rows = append(rows, []string{r.state, indent + titleOf(r.item), holder(r.item), joinWaits(r.waits), joinOrDash(r.item.Projects), r.item.ID})
	}
	printTable(w, []string{"STATE", "TITLE", "HOLDER", "WAITS ON", "PROJECT", "ID"}, rows)
}

func waitsOn(it api.WorkItem, known map[string]api.WorkItem) []string {
	var out []string
	for _, id := range it.After {
		if other, ok := known[id]; ok && other.Status != "closed" {
			out = append(out, waitLabel(other)+" ("+id+")")
		}
	}
	return out
}

func waitLabel(it api.WorkItem) string {
	if it.AwaitID == "" {
		return it.Title
	}
	return it.Title + " [" + it.AwaitID + "]"
}

func joinWaits(waits []string) string {
	if len(waits) == 0 {
		return "-"
	}
	return strings.Join(waits, "; ")
}

// Every item has one of six states: ready, active, waiting, empty, done or, for a task marked done that
// awaits its approver, approval. A goal never rolls up to approval: its marked tasks count as active.
// A goal's own wait is its open items in after, as for a task.
func goalIsWaiting(goal api.WorkItem, waits []string) bool {
	return goal.Status != "closed" && len(waits) > 0
}

func taskState(it api.WorkItem, waiting, goalWaiting bool) string {
	switch {
	case it.Status == "closed":
		return "done"
	case it.Done:
		return "approval"
	case it.Status == "in_progress" || it.Assignee != "":
		return "active"
	case waiting, goalWaiting:
		return "waiting"
	}
	return "ready"
}

// rollupState rolls up taskStates, the states of the goal's tasks (done ones are skipped).
func rollupState(goal api.WorkItem, waits, taskStates []string) string {
	switch {
	case goal.Status == "closed":
		return "done"
	case len(waits) > 0:
		return "waiting"
	case goal.Status == "in_progress" || goal.Assignee != "":
		return "active"
	}
	open := slices.DeleteFunc(slices.Clone(taskStates), func(s string) bool { return s == "done" })
	switch {
	case len(open) == 0:
		return "empty"
	case slices.Contains(open, "active"), slices.Contains(open, "approval"):
		return "active"
	case slices.Contains(open, "ready"):
		return "ready"
	}
	return "waiting"
}

// showState is the state of the item of a work show answer. A goal's tasks are
// the children shown; a task of it waits when an item it follows is not known
// to be closed.
func showState(shown api.WorkShowResponse) string {
	it := shown.Item
	known := map[string]api.WorkItem{}
	for _, w := range shown.WaitingOn {
		known[w.ID] = w
	}
	waits := waitsOn(it, known)
	if it.Type != "goal" {
		return taskState(it, len(waits) > 0, false)
	}
	siblings := map[string]api.WorkItem{}
	for _, t := range shown.Tasks {
		siblings[t.ID] = t
	}
	var states []string
	for _, t := range shown.Tasks {
		waiting := slices.ContainsFunc(t.After, func(id string) bool {
			s, ok := siblings[id]
			return !ok || s.Status != "closed"
		})
		states = append(states, taskState(t, waiting, goalIsWaiting(it, waits)))
	}
	return rollupState(it, waits, states)
}

func inAfterOrder(tasks []api.WorkItem) []api.WorkItem {
	sortByID(tasks)
	inSet := make(map[string]bool, len(tasks))
	for _, t := range tasks {
		inSet[t.ID] = true
	}
	placed := make(map[string]bool, len(tasks))
	out := make([]api.WorkItem, 0, len(tasks))
	for len(out) < len(tasks) {
		next := -1
		for i, t := range tasks {
			if placed[t.ID] {
				continue
			}
			ready := true
			for _, a := range t.After {
				if inSet[a] && !placed[a] {
					ready = false
					break
				}
			}
			if ready {
				next = i
				break
			}
		}
		if next < 0 {
			for _, t := range tasks {
				if !placed[t.ID] {
					out = append(out, t)
				}
			}
			break
		}
		out = append(out, tasks[next])
		placed[tasks[next].ID] = true
	}
	return out
}

func sortByID(items []api.WorkItem) {
	sort.SliceStable(items, func(i, j int) bool { return idLess(items[i].ID, items[j].ID) })
}

func idLess(a, b string) bool {
	as, bs := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(as) && i < len(bs); i++ {
		if as[i] != bs[i] {
			return segmentLess(as[i], bs[i])
		}
	}
	return len(as) < len(bs)
}

func segmentLess(a, b string) bool {
	ap, an := splitNumber(a)
	bp, bn := splitNumber(b)
	if ap == bp && an >= 0 && bn >= 0 && an != bn {
		return an < bn
	}
	return a < b
}

func splitNumber(s string) (string, int) {
	i := len(s)
	for i > 0 && s[i-1] >= '0' && s[i-1] <= '9' {
		i--
	}
	n, err := strconv.Atoi(s[i:])
	if err != nil {
		return s, -1
	}
	return s[:i], n
}
