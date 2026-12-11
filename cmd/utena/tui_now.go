package main

import (
	"image/color"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/eleonorayaya/utena/internal/api"
)

const (
	kindApproval = "approval"
	// kindOutside is a wait on something outside utena: a quiet row, never an ask.
	kindOutside = "outside"
	kindAsk     = "needs you"
	kindPaused  = "paused"
	kindTask    = "task"
)

// The words a task row shows (docs/api.md T11); a row not in this list shows none.
const (
	wordToApprove = "to approve"
	wordToDo      = "to do"
	wordPaused    = "paused"
)

const (
	goalWaiting = "waiting on you"
	goalBlocked = "blocked"
	goalWorking = "working"
	goalReady   = "ready"
	goalNoTasks = "no tasks"
	// goalAllDone is a goal that has tasks, all of them closed.
	goalAllDone = "all done"
)

type tuiWait struct {
	id      string
	kind    string
	title   string
	reason  string
	link    string
	created *time.Time
	seen    time.Time
	task    api.WorkItem
	goal    api.WorkItem
	project string
}

type tuiTask struct {
	item   api.WorkItem
	state  string
	holder string
	word   string
	who    string
	wait   tuiWait
	// subs are the tasks under this one; depth is how far down it sits when a list flattens the tree.
	subs  []tuiTask
	depth int
}

type tuiGoal struct {
	item  api.WorkItem
	state string
	open  int
	tasks []tuiTask
	// paused is true when the Goal itself has an open pause.
	paused bool
	// pausedTasks are the goal's tasks with an open pause, kept out of tasks and open.
	pausedTasks []tuiTask
}

// tuiData is what Home and Goals draw. waits are To approve (done items I am the approver of) then
// To do (the other waits), working is Working now; each is oldest first.
type tuiData struct {
	waits   []tuiWait
	working []tuiWait
	// outside are the waits on something outside utena (Waiting outside); not asks.
	outside []tuiWait
	goals   []tuiGoal
	// paused are the tasks with an open pause: their own dim section, never an ask or a count.
	paused []tuiWait
}

// homeBlock is the Home block a row belongs to.
func homeBlock(kind string) int {
	switch kind {
	case kindApproval:
		return 0
	case kindAsk:
		return 1
	case kindOutside:
		return 3
	case kindPaused:
		return 4
	}
	return 2
}

func oldestFirst(rows []tuiWait) {
	sort.SliceStable(rows, func(i, j int) bool {
		a, b := rows[i], rows[j]
		if ra, rb := homeBlock(a.kind), homeBlock(b.kind); ra != rb {
			return ra < rb
		}
		switch {
		case a.created != nil && b.created != nil && !a.created.Equal(*b.created):
			return a.created.Before(*b.created)
		case (a.created == nil) != (b.created == nil):
			return a.created != nil
		}
		return idLess(a.id, b.id)
	})
}

func isGate(it api.WorkItem) bool { return it.AwaitType != "" || it.Type == "gate" }

// deriveTuiData reads the default list and its ToApprove items, the ones marked done that name me their
// approver. A task awaiting approval joins the tree so a Goal shows it.
func deriveTuiData(list api.WorkListResponse) tuiData {
	merged := list
	var awaiting []api.WorkItem
	for _, it := range list.ToApprove {
		if !it.Done || it.Status == "closed" {
			continue
		}
		awaiting = append(awaiting, it)
		if it.Type != "goal" && !slices.ContainsFunc(list.Items, func(o api.WorkItem) bool { return o.ID == it.ID }) {
			merged.Items = append(slices.Clone(merged.Items), it)
		}
	}
	tree := buildWorkTree(merged)
	goals := map[string]api.WorkItem{}
	for _, g := range tree.goals {
		goals[g.goal.item.ID] = g.goal.item
	}
	var tasks []treeRow
	for _, r := range tree.rows() {
		if r.item.Type != "goal" {
			tasks = append(tasks, r)
		}
	}
	byID := map[string]api.WorkItem{}
	for _, it := range merged.Items {
		byID[it.ID] = it
	}
	// goalOf climbs from a task through its parents (a subtask's parent is a task) to its goal.
	goalOf := func(task api.WorkItem) api.WorkItem {
		for range 16 {
			if g, ok := goals[task.Parent]; ok {
				return g
			}
			parent, ok := byID[task.Parent]
			if !ok {
				break
			}
			task = parent
		}
		return api.WorkItem{}
	}
	waitFor := func(task api.WorkItem, w tuiWait) tuiWait {
		w.task = task
		w.goal = goalOf(task)
		w.project = firstOf(task.Projects)
		if w.project == "" {
			w.project = firstOf(w.goal.Projects)
		}
		return w
	}
	var waits, working, outside, pausedRows []tuiWait
	gateWaits := map[string]string{}
	seen := map[string]bool{}
	pauses := map[string]api.WorkItem{}
	for _, gate := range list.WaitingOn {
		if !isGate(gate) {
			continue
		}
		if gate.AwaitType == api.AwaitPause {
			pauses[gate.ID] = gate
			continue
		}
		kind := kindOutside
		w := tuiWait{id: gate.ID, kind: kind, title: gate.Title, link: gate.AwaitID, created: gate.CreatedAt}
		for _, r := range tasks {
			if slices.Contains(r.item.After, gate.ID) {
				w = waitFor(r.item, w)
				break
			}
		}
		outside = append(outside, w)
		gateWaits[gate.ID] = kind
		seen[gate.ID] = true
	}
	for _, it := range awaiting {
		w := waitFor(it, tuiWait{id: it.ID, kind: kindApproval, title: it.Title, link: firstOf(it.Links), created: it.CreatedAt})
		if it.Type == "goal" {
			w.goal, w.task, w.project = it, api.WorkItem{}, firstOf(it.Projects)
		}
		waits = append(waits, w)
		seen[it.ID] = true
	}
	for _, r := range tasks {
		it := r.item
		if it.Status == "closed" || seen[it.ID] {
			continue
		}
		w := tuiWait{id: it.ID, title: it.Title, created: it.CreatedAt}
		switch {
		case r.blocked:
			w.kind = kindPaused
			w.reason = pauseReason(it, pauses)
			pausedRows = append(pausedRows, waitFor(it, w))
		case slices.Contains(it.Tags, "owner"):
			w.kind = kindAsk
			waits = append(waits, waitFor(it, w))
		}
	}
	// A task taskRow marks working joins Working now unless it is already a row
	// above; an owner-tagged task is never working (E20).
	for _, r := range tasks {
		if r.item.Status == "closed" || seen[r.item.ID] {
			continue
		}
		if t := taskRow(r, gateWaits, pauses, waitFor); t.word == goalWorking {
			working = append(working, t.wait)
		}
	}
	oldestFirst(waits)
	oldestFirst(working)
	oldestFirst(outside)
	oldestFirst(pausedRows)
	waitingGoals := map[string]bool{}
	for _, w := range waits {
		if w.goal.ID != "" {
			waitingGoals[w.goal.ID] = true
		}
	}
	// A subtask has a task for its parent, so the tree holds it as detached; it hangs under that task.
	subs := map[string][]treeRow{}
	for _, r := range tree.detached {
		if r.item.Status != "closed" {
			subs[r.item.Parent] = append(subs[r.item.Parent], r)
		}
	}
	closedUnder := map[string]bool{}
	for _, it := range list.ClosedTasks {
		closedUnder[it.Parent] = true
	}
	var goalRows []tuiGoal
	for _, g := range tree.goals {
		row := tuiGoal{item: g.goal.item, state: goalState(g, waitingGoals[g.goal.item.ID], closedUnder[g.goal.item.ID]), paused: g.goal.blocked}
		var all []tuiTask
		for _, r := range g.tasks {
			all = append(all, withSubtasks(r, subs, gateWaits, pauses, waitFor))
		}
		row.tasks, row.pausedTasks = splitPaused(all)
		row.open = len(row.tasks)
		goalRows = append(goalRows, row)
	}
	sort.SliceStable(goalRows, func(i, j int) bool {
		if ri, rj := goalRank(goalRows[i].state), goalRank(goalRows[j].state); ri != rj {
			return ri < rj
		}
		return idLess(goalRows[i].item.ID, goalRows[j].item.ID)
	})
	return tuiData{waits: waits, working: working, outside: outside, goals: goalRows, paused: pausedRows}
}

// splitPaused takes the paused tasks out of the tree, at any depth, into a flat list; a paused
// task takes its subtasks with it.
func splitPaused(ts []tuiTask) (live, paused []tuiTask) {
	for _, t := range ts {
		if t.word == wordPaused {
			paused = append(paused, t)
			continue
		}
		var p []tuiTask
		t.subs, p = splitPaused(t.subs)
		paused = append(paused, p...)
		live = append(live, t)
	}
	return live, paused
}

func taskRow(r treeRow, gateWaits map[string]string, pauses map[string]api.WorkItem, waitFor func(api.WorkItem, tuiWait) tuiWait) tuiTask {
	it := r.item
	kind := kindTask
	switch {
	case r.state == "approval":
		kind = kindApproval
	case r.blocked:
		kind = kindPaused
	case slices.Contains(it.Tags, "owner"):
		kind = kindAsk
	}
	state, word := "ready", ""
	switch {
	case kind == kindPaused:
		state, word = goalBlocked, wordPaused
	case r.state == "approval":
		state, word = goalWaiting, wordToApprove
	case r.state == "done":
		state = "done"
	case r.state == "active":
		state = goalWorking
		word = goalWorking
	case r.state == "waiting":
		state = "waiting"
		for _, id := range it.After {
			switch gateWaits[id] {
			case kindOutside:
				// An outside wait is not mine to do: the task just waits (⊘), with no word.
			}
		}
	}
	if kind == kindAsk && state != goalBlocked && state != "done" {
		word = wordToDo
	}
	who := ""
	if word == wordPaused || word == goalWorking {
		who = whoName(it.Assignee)
	}
	return tuiTask{item: it, state: state, holder: it.Assignee, word: word, who: who, wait: waitFor(it, tuiWait{id: it.ID, kind: kind, title: it.Title, reason: pauseReason(it, pauses), created: it.CreatedAt})}
}

// withSubtasks is the task row of r with its subtasks under it, each a task row in turn.
func withSubtasks(r treeRow, subs map[string][]treeRow, gateWaits map[string]string, pauses map[string]api.WorkItem, waitFor func(api.WorkItem, tuiWait) tuiWait) tuiTask {
	t := taskRow(r, gateWaits, pauses, waitFor)
	var items []api.WorkItem
	byID := map[string]treeRow{}
	for _, c := range subs[r.item.ID] {
		items = append(items, c.item)
		byID[c.item.ID] = c
	}
	for _, it := range inAfterOrder(items) {
		t.subs = append(t.subs, withSubtasks(byID[it.ID], subs, gateWaits, pauses, waitFor))
	}
	return t
}

// flatTasks lists ts in tree order, each with its depth; a task's subtasks follow it when open says so.
func flatTasks(ts []tuiTask, depth int, open func(tuiTask) bool) []tuiTask {
	var out []tuiTask
	for _, t := range ts {
		t.depth = depth
		out = append(out, t)
		if len(t.subs) > 0 && open(t) {
			out = append(out, flatTasks(t.subs, depth+1, open)...)
		}
	}
	return out
}

var tuiUUID = regexp.MustCompile("(?i)^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$")

// whoName is the holder as a row shows it: WS.NAME as NAME, person:NAME as NAME. A person known
// only by a uuid has no name to show.
func whoName(holder string) string {
	if name, ok := strings.CutPrefix(holder, "person:"); ok {
		if tuiUUID.MatchString(name) {
			return ""
		}
		return name
	}
	if _, name, ok := strings.Cut(holder, "."); ok {
		return name
	}
	return holder
}

func firstOf(list []string) string {
	if len(list) == 0 {
		return ""
	}
	return list[0]
}

func goalState(g treeGoal, waiting, closedTasks bool) string {
	switch {
	case waiting:
		return goalWaiting
	case g.goal.blocked:
		return goalBlocked
	case len(g.tasks) == 0 && closedTasks:
		return goalAllDone
	case len(g.tasks) == 0:
		return goalNoTasks
	}
	working := false
	for _, t := range g.tasks {
		if t.blocked {
			return goalBlocked
		}
		if t.state == "active" || t.state == "approval" {
			working = true
		}
	}
	if working {
		return goalWorking
	}
	return goalReady
}

func goalRank(state string) int {
	switch state {
	case goalWaiting:
		return 0
	case goalBlocked:
		return 1
	case goalWorking:
		return 2
	case goalReady:
		return 3
	}
	return 4
}

func (p palette) goalColor(state string) color.Color {
	switch state {
	case goalWaiting, wordToDo, wordToApprove:
		return p.wait
	case goalBlocked, wordPaused:
		return p.blocked
	case goalWorking:
		return p.working
	case goalReady:
		return p.ok
	case "waiting":
		return p.wait
	}
	return p.done
}

func waitSince(w tuiWait, now time.Time) string {
	if w.created == nil {
		return "seen " + w.seen.Format("15:04")
	}
	d := age(now.Sub(*w.created))
	d = strings.TrimSuffix(d, " ago")
	if w.kind != kindApproval && w.kind != kindOutside {
		return "open " + d
	}
	return "waiting " + d
}
