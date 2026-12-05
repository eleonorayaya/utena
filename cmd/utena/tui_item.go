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
	dim := []string{wt.kind}
	if wt.goal.Title != "" {
		dim = append(dim, wt.goal.Title)
	}
	dim = append(dim, waitSince(wt, m.loaded))
	head = append(head, " "+p.dim(strings.Join(dim, " · ")), "")

	if strings.TrimSpace(m.item.notes) != "" {
		for _, l := range tuiWrap(m.item.notes, tw) {
			mid = append(mid, " "+l)
		}
		mid = append(mid, "")
	}
	fact := func(label, value string) {
		mid = append(mid, " "+p.dim(tuiFit(label, 10))+value)
	}
	if wt.link != "" {
		fact("Artifact", wt.link)
	}
	if wt.task.ID != "" && wt.task.ID != wt.id {
		fact("Task", wt.task.Title)
	}
	if wt.project != "" {
		fact("Project", wt.project)
	}
	fact("Id", wt.id)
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
