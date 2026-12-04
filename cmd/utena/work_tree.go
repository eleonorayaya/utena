package main

import (
	"io"
	"sort"
	"strconv"
	"strings"

	"github.com/eleonorayaya/utena/internal/api"
)

const taskIndent = "  "

func printWorkTree(w io.Writer, list api.WorkListResponse) {
	known := make(map[string]api.WorkItem, len(list.Items)+len(list.WaitingOn))
	for _, it := range list.WaitingOn {
		known[it.ID] = it
	}
	pieces := map[string]bool{}
	for _, it := range list.Items {
		known[it.ID] = it
		if it.Type == "piece" {
			pieces[it.ID] = true
		}
	}
	var roots []api.WorkItem
	children := map[string][]api.WorkItem{}
	var detached []api.WorkItem
	for _, it := range list.Items {
		switch {
		case it.Type == "piece":
			roots = append(roots, it)
		case pieces[it.Parent]:
			children[it.Parent] = append(children[it.Parent], it)
		default:
			detached = append(detached, it)
		}
	}
	sortByID(roots)
	sortByID(detached)
	var rows [][]string
	add := func(it api.WorkItem, indent string) {
		waits := waitsOn(it, known)
		rows = append(rows, []string{treeState(it, waits), indent + it.Title, holder(it), joinWaits(waits), joinOrDash(it.Projects), it.ID})
	}
	for _, piece := range roots {
		add(piece, "")
		for _, task := range inAfterOrder(children[piece.ID]) {
			add(task, taskIndent)
		}
	}
	for _, task := range detached {
		add(task, "")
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

func treeState(it api.WorkItem, waits []string) string {
	switch {
	case it.Type == "piece":
		return "piece"
	case it.Status == "closed":
		return "done"
	case it.Status == "in_progress" || it.Assignee != "":
		return "active"
	case len(waits) > 0:
		return "waiting"
	}
	return "ready"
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
