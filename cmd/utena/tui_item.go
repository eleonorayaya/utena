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

// openDeps is one line per open item the open item waits on (its After entries found in the
// loaded list or the show answer): ⊘ and its name for another item, ⧖ and its text and link for a
// wait on something outside utena. A pause is not a dependency; one with no entry is not named.
func (m *tuiModel) openDeps() []string {
	all := slices.Concat(m.item.waitsFor, m.list.Items, m.list.WaitingOn)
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
		dep, ok := find(id)
		switch {
		case !ok || dep.Status == "closed" || dep.AwaitType == api.AwaitPause:
		case isGate(dep):
			line := "⧖ " + tuiSafeText(dep.Title)
			if dep.AwaitID != "" {
				line += " · " + tuiSafeText(dep.AwaitID)
			}
			if !slices.Contains(titles, line) {
				titles = append(titles, line)
			}
		default:
			if line := "⊘ " + tuiSafeText(dep.Title); !slices.Contains(titles, line) {
				titles = append(titles, line)
			}
		}
	}
	return titles
}

// subtaskLine is one subtask of the open task: ⊘ when it waits, ● when someone works it, its word and who.
func (m *tuiModel) subtaskLine(p palette, t tuiTask) string {
	cell := "  "
	switch {
	case t.state == "waiting":
		cell = "⊘ "
	case t.word != "":
		cell = "● "
	}
	line := cell + tuiSafeText(t.item.Title)
	if t.state == "waiting" {
		return p.fg(p.muted).Render(line)
	}
	if t.word == wordToDo || t.word == wordToApprove || t.word == wordPaused {
		line += "  " + p.fg(p.goalColor(t.word)).Render(t.word)
	}
	if who := m.you(t.who); who != "" {
		line += "  " + p.fg(p.muted).Render(who)
	}
	return line
}

// itemWord is my state word on the Item: the one needs-you signal, empty when it is not mine.
func (m *tuiModel) itemWord() string {
	switch m.item.wait.kind {
	case kindApproval:
		return wordToApprove
	case kindAsk:
		return wordToDo
	case kindPaused:
		return wordPaused
	}
	return ""
}

// itemFoot is the dim last line: the age and the id.
func (m *tuiModel) itemFoot(p palette, w int) string {
	wt := m.item.wait
	var parts []string
	if wt.created != nil {
		parts = append(parts, strings.TrimSuffix(age(m.clock().Sub(*wt.created)), " ago"))
	}
	if wt.created == nil {
		parts = append(parts, "seen "+wt.seen.Format("15:04"))
	}
	parts = append(parts, wt.id)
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
	word := m.itemWord()
	tw := w - 2
	if word != "" {
		tw -= ansi.StringWidth(word) + 2
	}
	for i, l := range tuiWrap(wt.title, tw) {
		if i == 0 && wt.kind == kindOutside {
			l = "⧖ " + l
		}
		line := " " + p.bold().Render(l)
		if i == 0 && word != "" {
			line += strings.Repeat(" ", max(w-1-ansi.StringWidth(l)-ansi.StringWidth(word)-1, 1)) + p.fg(p.goalColor(word)).Render(word)
		}
		head = append(head, line)
	}
	head = append(head, "")
	if wt.kind == kindPaused && wt.reason != "" {
		mid = append(mid, tuiRuled(p, "PAUSED", w))
		mid = append(mid, tuiIndent(tuiWrap(tuiSafeText(wt.reason), w-4))...)
		mid = append(mid, "")
	}
	if notes := tuiSafeLines(m.item.notes); strings.TrimSpace(notes) != "" {
		title := "NOTES"
		if wt.kind == kindApproval || wt.kind == kindAsk {
			title = "ASK"
		}
		mid = append(mid, tuiRuled(p, title, w))
		for i, line := range api.NoteLines(tuiNames(notes)) {
			mid = append(mid, tuiIndent(tuiWrap(fmt.Sprintf("%d. %s", i+1, line), w-4))...)
		}
		mid = append(mid, "")
	}
	if links := m.linkLines(p, w-2); len(links) > 0 {
		mid = append(mid, tuiRuled(p, "LINKS", w))
		mid = append(mid, tuiIndent(links)...)
	}
	if t, ok := m.taskByID(wt.id); ok && len(t.subs) > 0 {
		mid = append(mid, "", tuiRuled(p, "SUBTASKS", w))
		for _, s := range flatTasks(t.subs, 0, func(tuiTask) bool { return true }) {
			mid = append(mid, ansi.Truncate(" "+strings.Repeat("  ", s.depth)+m.subtaskLine(p, s), w, "…"))
		}
	}
	if deps := m.openDeps(); len(deps) > 0 {
		mid = append(mid, "")
		for _, d := range deps {
			for _, l := range tuiWrap(d, w-2) {
				mid = append(mid, " "+p.fg(p.muted).Render(l))
			}
		}
	}
	if n := len(m.notes); n > 0 {
		sent := "kept for the next a or c"
		if wt.kind == kindApproval {
			sent = "a or c sends them"
		}
		mid = append(mid, "", " "+p.fg(p.accent).Render("✎")+" "+p.fg(p.muted).Render(tuiNoteCount(n, "draft")+" · "+sent))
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
