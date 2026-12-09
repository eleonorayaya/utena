package main

import (
	"fmt"
	"slices"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/eleonorayaya/utena/internal/api"
)

// goalHint is the hint for o, or the zero pair when the item has no goal.
func (m *tuiModel) goalHint() [2]string {
	if m.item.wait.goal.ID == "" {
		return [2]string{}
	}
	return [2]string{"o", "goal"}
}

// openDeps is the titles of the open items the open item waits on (its After
// entries found in the loaded list); one with no entry in the list is not named.
func (m *tuiModel) openDeps() []string {
	all := slices.Concat(m.list.Items, m.list.WaitingOn)
	find := func(id string) (api.WorkItem, bool) {
		for _, x := range all {
			if x.ID == id {
				return x, true
			}
		}
		return api.WorkItem{}, false
	}
	self, _ := find(m.item.wait.id)
	var titles []string
	for _, id := range self.After {
		if dep, ok := find(id); ok && dep.Status != "closed" {
			titles = append(titles, tuiSafeText(dep.Title))
		}
	}
	return titles
}

// itemFoot is the last line: what my part is, the goal, the age and the id.
func (m *tuiModel) itemFoot(p palette, w int) string {
	wt := m.item.wait
	var parts []string
	switch wt.kind {
	case kindApproval:
		parts = append(parts, "You approve this")
	case kindWait, kindAsk:
		parts = append(parts, "You do this")
	case kindPaused:
		parts = append(parts, "Paused")
	}
	if wt.goal.Title != "" {
		parts = append(parts, tuiSafeText(wt.goal.Title))
	}
	parts = append(parts, waitSince(wt, m.clock()), wt.id)
	return ansi.Truncate(" "+p.fg(p.muted).Render(strings.Join(parts, " · ")), w, "")
}

func tuiSafeLines(s string) string {
	lines := strings.Split(strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n"), "\n")
	for i, l := range lines {
		lines[i] = tuiSafeText(strings.ToValidUTF8(l, ""))
	}
	return strings.Join(lines, "\n")
}

func (m *tuiModel) itemParts(p palette, w, bh int) (head, mid, answer []string) {
	wt := m.item.wait
	for _, l := range tuiWrap(wt.title, w-2) {
		head = append(head, " "+p.bold().Render(l))
	}
	head = append(head, "")
	if wt.kind == kindPaused && wt.reason != "" {
		mid = append(mid, tuiRuled(p, "PAUSED", w))
		mid = append(mid, tuiIndent(tuiWrap(tuiSafeText(wt.reason), w-4))...)
		mid = append(mid, "")
	}
	if notes := tuiSafeLines(m.item.notes); strings.TrimSpace(notes) != "" {
		title := "NOTES"
		if wt.kind == kindApproval || wt.kind == kindWait {
			title = "WHAT IS ASKED"
		}
		mid = append(mid, tuiRuled(p, title, w))
		for i, line := range api.NoteLines(notes) {
			mid = append(mid, tuiIndent(tuiWrap(fmt.Sprintf("%d. %s", i+1, line), w-4))...)
		}
		mid = append(mid, "")
	}
	mid = append(mid, tuiRuled(p, "LINKS", w))
	mid = append(mid, tuiIndent(m.linkLines(p, w-2))...)
	if n := len(m.notes[wt.id]); n > 0 && wt.kind == kindApproval {
		mid = append(mid, "", " "+p.fg(p.accent).Render("✎")+" "+p.fg(p.muted).Render(tuiNoteCount(n, "draft")+" · a or c sends them"))
	}
	if deps := m.openDeps(); len(deps) > 0 {
		mid = append(mid, "")
		for _, l := range tuiWrap("⊘ "+strings.Join(deps, ", "), w-2) {
			mid = append(mid, " "+p.fg(p.muted).Render(l))
		}
		mid = append(mid, m.legend(p, w)...)
	}
	answer = m.answerArea(p, w, bh-len(head)-1)
	answer = append(answer, m.itemFoot(p, w))
	return head, mid, answer
}

func (m *tuiModel) itemRoom(head, answer []string, bh int) int {
	return max(bh-len(head)-len(answer), 0)
}

func (m *tuiModel) itemMaxScroll() int {
	p := m.palette()
	bh := m.bodyHeight(p)
	head, mid, answer := m.itemParts(p, m.w, bh)
	return max(len(mid)-m.itemRoom(head, answer, bh), 0)
}

func (m *tuiModel) viewItem(p palette, w, bh int) []string {
	head, mid, answer := m.itemParts(p, w, bh)
	room := m.itemRoom(head, answer, bh)
	if room < 1 {
		mid = nil
	} else if len(mid) > room {
		top := min(m.scroll, len(mid)-room)
		end := top + room
		if end >= len(mid) {
			mid = mid[top:]
		} else {
			mid = append(append([]string{}, mid[top:end-1]...), p.fg(p.muted).Render("  …"))
		}
	}
	lines := append(head, mid...)
	for len(lines) < bh-len(answer) {
		lines = append(lines, "")
	}
	out := append(lines, answer...)
	for i, l := range out {
		out[i] = ansi.Truncate(l, w, "")
	}
	return out
}
