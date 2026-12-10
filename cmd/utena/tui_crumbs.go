package main

import (
	"path/filepath"
	"strings"

	"github.com/charmbracelet/x/ansi"
)

const tuiCrumbSep = " › "

// crumbsOn is true on the pages that carry a breadcrumb line: the Goal, the Item and the Reader.
func (m *tuiModel) crumbsOn() bool {
	return m.screen == screenGoal || m.screen == screenItem || m.screen == screenDoc
}

// goalTrail is where a goal lives: its project, then its title.
func (m *tuiModel) goalTrail(id, title string) []string {
	var trail []string
	if g, ok := m.goalByID(id); ok {
		trail = append(trail, tuiSafeText(firstOf(g.item.Projects)))
		title = g.item.Title
	}
	return append(trail, tuiSafeText(title))
}

// itemTrail is where the open Item lives: its project, its goal, the tasks it is a subtask of and
// its own title. It is built from the item alone, never from the page it was opened from.
func (m *tuiModel) itemTrail() []string {
	wt := m.item.wait
	var trail []string
	if wt.project != "" {
		trail = append(trail, tuiSafeText(wt.project))
	}
	if wt.goal.ID != "" && wt.goal.ID != wt.id {
		trail = append(trail, tuiSafeText(wt.goal.Title))
	}
	if wt.task.ID == wt.id {
		byID := map[string]string{}
		for _, it := range m.list.Items {
			byID[it.ID] = it.Title
		}
		var up []string
		for parent := wt.task.Parent; parent != "" && parent != wt.goal.ID && len(up) < 16; {
			title, ok := byID[parent]
			if !ok {
				break
			}
			up = append([]string{tuiSafeText(title)}, up...)
			for _, it := range m.list.Items {
				if it.ID == parent {
					parent = it.Parent
					break
				}
			}
		}
		trail = append(trail, up...)
	}
	return append(trail, tuiSafeText(wt.title))
}

// crumbs is the location shown under the tabs.
func (m *tuiModel) crumbs() []string {
	switch m.screen {
	case screenGoal:
		return m.goalTrail(m.goalItem.wait.id, m.goalItem.wait.title)
	case screenItem:
		return m.itemTrail()
	case screenDoc:
		name := tuiSafeText(filepath.Base(m.doc.path))
		if m.doc.art != nil {
			name = tuiSafeText(m.doc.art.Name)
		}
		if m.docFrom == screenGoal {
			return append(m.goalTrail(m.goalItem.wait.id, m.goalItem.wait.title), name)
		}
		// A file attached to the goal hangs under the goal, however it was opened.
		if g := m.item.wait.goal; m.doc.art != nil && g.ID != "" && m.doc.art.Item == g.ID {
			return append(m.goalTrail(g.ID, g.Title), name)
		}
		return append(m.itemTrail(), name)
	}
	return nil
}

// tuiCutCrumbs shortens the segments but the last to fit w: the longest are cut in the middle
// first, and the last segment is never cut.
func tuiCutCrumbs(segs []string, w int) []string {
	if len(segs) == 0 {
		return nil
	}
	last := len(segs) - 1
	room := w - 2 - ansi.StringWidth(segs[last]) - len(segs[:last])*ansi.StringWidth(tuiCrumbSep)
	out := append([]string{}, segs...)
	if last == 0 {
		return out
	}
	room = max(room, last*4)
	sum := func(limit int) int {
		n := 0
		for _, s := range segs[:last] {
			n += min(ansi.StringWidth(s), limit)
		}
		return n
	}
	limit := 0
	for l := 1; l <= w; l++ {
		if sum(l) > room {
			break
		}
		limit = l
	}
	limit = max(limit, 4)
	for i, s := range segs[:last] {
		out[i] = tuiMiddle(s, limit)
	}
	return out
}

// tuiMiddle cuts s in its middle with … to at most w cells.
func tuiMiddle(s string, w int) string {
	n := ansi.StringWidth(s)
	if n <= w {
		return s
	}
	keep := w - 1
	head := (keep + 1) / 2
	tail := keep - head
	return ansi.Truncate(s, head, "") + "…" + ansi.TruncateLeft(s, n-tail, "")
}

func (m *tuiModel) crumbLine(p palette, w int) string {
	right := ""
	if m.screen == screenDoc {
		right = m.docRange()
	}
	segs := tuiCutCrumbs(m.crumbs(), w-ansi.StringWidth(right)-1)
	var b strings.Builder
	b.WriteString(" ")
	for i, s := range segs {
		switch {
		case i == len(segs)-1:
			b.WriteString(p.bold().Render(s))
		default:
			b.WriteString(p.fg(p.muted).Render(s + tuiCrumbSep))
		}
	}
	if right == "" {
		return ansi.Truncate(b.String(), w, "")
	}
	left := ansi.Truncate(b.String(), max(w-ansi.StringWidth(right)-1, 0), "")
	return left + strings.Repeat(" ", max(w-ansi.StringWidth(left)-ansi.StringWidth(right)-1, 1)) + p.fg(p.muted).Render(right)
}
