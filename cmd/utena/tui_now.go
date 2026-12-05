package main

import (
	"image/color"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/eleonorayaya/utena/internal/api"
)

const (
	kindSignOff = "sign-off"
	kindWait    = "wait"
	kindAsk     = "needs you"
	kindBlocked = "blocked"
)

const (
	goalWaiting = "waiting on you"
	goalBlocked = "blocked"
	goalWorking = "working"
	goalReady   = "ready"
	goalNoTasks = "no tasks"
)

type tuiWait struct {
	id      string
	kind    string
	title   string
	link    string
	created *time.Time
	task    api.WorkItem
	goal    api.WorkItem
	project string
}

type tuiGoal struct {
	item  api.WorkItem
	state string
	open  int
}

type tuiData struct {
	waits []tuiWait
	goals []tuiGoal
}

func kindRank(kind string) int {
	switch kind {
	case kindSignOff:
		return 0
	case kindWait:
		return 1
	case kindAsk:
		return 2
	}
	return 3
}

func isGate(it api.WorkItem) bool { return it.AwaitType != "" || it.Type == "gate" }

func deriveTuiData(list api.WorkListResponse) tuiData {
	tree := buildWorkTree(list)
	goals := map[string]api.WorkItem{}
	for _, g := range tree.goals {
		goals[g.goal.item.ID] = g.goal.item
	}
	var tasks []treeRow
	for _, r := range tree.rows() {
		if r.item.Type != "piece" {
			tasks = append(tasks, r)
		}
	}
	waitFor := func(task api.WorkItem, w tuiWait) tuiWait {
		w.task = task
		w.goal = goals[task.Parent]
		w.project = firstOf(task.Projects)
		if w.project == "" {
			w.project = firstOf(w.goal.Projects)
		}
		return w
	}
	var waits []tuiWait
	seen := map[string]bool{}
	for _, gate := range list.WaitingOn {
		if !isGate(gate) {
			continue
		}
		kind := kindWait
		if slices.Contains(gate.Tags, "sign-off") {
			kind = kindSignOff
		}
		w := tuiWait{id: gate.ID, kind: kind, title: gate.Title, link: gate.AwaitID, created: gate.CreatedAt}
		for _, r := range tasks {
			if slices.Contains(r.item.After, gate.ID) {
				w = waitFor(r.item, w)
				break
			}
		}
		waits = append(waits, w)
		seen[gate.ID] = true
	}
	for _, r := range tasks {
		it := r.item
		if it.Status == "closed" || seen[it.ID] {
			continue
		}
		kind := ""
		switch {
		case slices.Contains(it.Tags, "blocked"):
			kind = kindBlocked
		case slices.Contains(it.Tags, "owner"):
			kind = kindAsk
		default:
			continue
		}
		waits = append(waits, waitFor(it, tuiWait{id: it.ID, kind: kind, title: it.Title, created: it.CreatedAt}))
	}
	sort.SliceStable(waits, func(i, j int) bool {
		a, b := waits[i], waits[j]
		if ra, rb := kindRank(a.kind), kindRank(b.kind); ra != rb {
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
	waitingGoals := map[string]bool{}
	for _, w := range waits {
		if w.goal.ID != "" && w.kind != kindBlocked {
			waitingGoals[w.goal.ID] = true
		}
	}
	var goalRows []tuiGoal
	for _, g := range tree.goals {
		goalRows = append(goalRows, tuiGoal{item: g.goal.item, state: goalState(g, waitingGoals[g.goal.item.ID]), open: len(g.tasks)})
	}
	sort.SliceStable(goalRows, func(i, j int) bool {
		if ri, rj := goalRank(goalRows[i].state), goalRank(goalRows[j].state); ri != rj {
			return ri < rj
		}
		return idLess(goalRows[i].item.ID, goalRows[j].item.ID)
	})
	return tuiData{waits: waits, goals: goalRows}
}

func firstOf(list []string) string {
	if len(list) == 0 {
		return ""
	}
	return list[0]
}

func goalState(g treeGoal, waiting bool) string {
	switch {
	case waiting:
		return goalWaiting
	case len(g.tasks) == 0:
		return goalNoTasks
	}
	working := false
	for _, t := range g.tasks {
		if t.blocked {
			return goalBlocked
		}
		if t.state == "active" {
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

func (p palette) kindColor(kind string) color.Color {
	switch kind {
	case kindBlocked:
		return p.blocked
	case kindAsk:
		return p.accent
	}
	return p.wait
}

func (p palette) goalColor(state string) color.Color {
	switch state {
	case goalWaiting:
		return p.wait
	case goalBlocked:
		return p.blocked
	case goalWorking:
		return p.working
	case goalReady:
		return p.ok
	}
	return p.done
}

func waitSince(w tuiWait, loaded time.Time) string {
	if w.created == nil {
		return "seen " + loaded.Format("15:04")
	}
	d := age(loaded.Sub(*w.created))
	d = strings.TrimSuffix(d, " ago")
	if w.kind == kindBlocked || w.kind == kindAsk {
		return "open " + d
	}
	return "waiting " + d
}
