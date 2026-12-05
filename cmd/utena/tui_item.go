package main

import (
	"strings"

	"github.com/charmbracelet/x/ansi"
)

func (m *tuiModel) itemParts(p palette, w int) (head, mid []string) {
	wt := m.item.wait
	tw := min(w-2, tuiTextWidth)
	head = []string{""}
	for _, l := range tuiWrap(wt.title, tw) {
		head = append(head, " "+p.bold().Render(l))
	}
	pill := tuiPill(p, wt.kind)
	rest := waitSince(wt, m.loaded)
	if wt.goal.Title != "" {
		rest = wt.goal.Title + " · " + rest
	}
	head = append(head, " "+pill.style(p, false).Render(pill.text)+" "+p.dim(rest), "")

	bw := min(w-2, 80)
	var asked []string
	if strings.TrimSpace(m.item.notes) != "" {
		for _, l := range tuiWrap(m.item.notes, bw-4) {
			asked = append(asked, " "+l)
		}
		asked = append(asked, "")
	}
	for _, l := range tuiWrap(tuiWhy(wt.kind), bw-4) {
		asked = append(asked, " "+p.dim(l))
	}
	var details []string
	add := func(label, value string) { details = append(details, " "+tuiLabelRow(p, label, value)) }
	if wt.link != "" {
		add("Artifact", "▤ "+wt.link)
	}
	if wt.task.ID != "" && wt.task.ID != wt.id {
		add("Task", wt.task.Title)
	}
	if wt.project != "" {
		add("Project", wt.project)
	}
	add("Id", wt.id)
	for _, l := range tuiBox(p, "What is asked", asked, bw) {
		mid = append(mid, " "+l)
	}
	mid = append(mid, "")
	for _, l := range tuiBox(p, "Details", details, bw) {
		mid = append(mid, " "+l)
	}
	return head, mid
}

func (m *tuiModel) itemMaxScroll() int {
	p := m.palette()
	head, mid := m.itemParts(p, m.w)
	return max(len(mid)-max(m.bodyHeight(m.statusLine(p))-len(head), 0), 0)
}

func (m *tuiModel) viewItem(p palette, w, bh int) []string {
	head, mid := m.itemParts(p, w)
	room := max(bh-len(head), 0)
	if len(mid) > room {
		top := min(m.scroll, len(mid)-room)
		end := top + room
		if end >= len(mid) {
			mid = mid[top:]
		} else {
			mid = append(append([]string{}, mid[top:end-1]...), p.dim("  …"))
		}
	}
	out := append(head, mid...)
	for i, l := range out {
		out[i] = ansi.Truncate(l, w, "")
	}
	return out
}
