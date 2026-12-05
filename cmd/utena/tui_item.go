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

	section := func(label string, lines ...string) {
		if len(mid) > 0 {
			mid = append(mid, "")
		}
		mid = append(mid, tuiRuled(p, label, w))
		for _, l := range lines {
			mid = append(mid, "  "+l)
		}
	}
	if strings.TrimSpace(m.item.notes) != "" {
		section("What is asked", tuiWrap(m.item.notes, tw-2)...)
	}
	section("Why it is here", tuiWrap(tuiWhy(wt.kind), tw-2)...)
	artifact := p.dim("None linked.")
	if wt.link != "" {
		artifact = "▤ " + wt.link
	}
	section("Artifact", artifact)
	var context []string
	if wt.task.ID != "" && wt.task.ID != wt.id {
		context = append(context, tuiLabelRow(p, "Task", wt.task.Title))
	}
	if wt.project != "" {
		context = append(context, tuiLabelRow(p, "Project", wt.project))
	}
	section("Context", append(context, tuiLabelRow(p, "Id", wt.id))...)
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
