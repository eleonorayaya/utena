package main

import (
	"strings"

	"github.com/charmbracelet/x/ansi"
)

func (m *tuiModel) kindPill(p palette, kind string) string {
	switch kind {
	case kindBlocked:
		return p.pill(kind, pillBlocked)
	case kindAsk:
		return p.pill(kind, pillAccent)
	}
	return p.pill(kind, pillWait)
}

func whyLine(w tuiWait, answered bool) string {
	switch {
	case answered:
		return "Answered"
	case w.kind == kindSignOff:
		return "Sign-off asked of you"
	case w.kind == kindWait:
		return "Waits on you to close it"
	case w.kind == kindBlocked:
		return "Tagged blocked"
	case w.kind == kindTask:
		return "A Task of this Goal"
	}
	return "Tagged as needing you"
}

func tuiSafeLines(s string) string {
	lines := strings.Split(strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n"), "\n")
	for i, l := range lines {
		lines[i] = tuiSafeText(strings.ToValidUTF8(l, ""))
	}
	return strings.Join(lines, "\n")
}

func contextRows(p palette, rows [][2]string) []string {
	width := 0
	for _, r := range rows {
		width = max(width, ansi.StringWidth(r[0]))
	}
	out := make([]string, len(rows))
	for i, r := range rows {
		out[i] = p.fg(p.muted).Render(tuiPad(r[0], width+2)) + r[1]
	}
	return out
}

func (m *tuiModel) artifactLines(p palette, w int) []string {
	link := tuiSafeText(m.item.wait.link)
	if link == "" {
		return []string{p.fg(p.muted).Render("None linked.")}
	}
	lines := []string{"▤ " + p.bold().Render(link)}
	note := m.item.docFail
	if note == "" {
		path, reason := m.docTarget()
		switch {
		case reason != "":
			note = reason
		case path == m.item.wait.link:
			note = "⏎ read it here"
		default:
			note = "⏎ read " + tuiMiddleCut(path, w-len("⏎ read "))
		}
	}
	for _, l := range tuiWrapWords(note, w) {
		lines = append(lines, p.fg(p.muted).Render(l))
	}
	return lines
}

func (m *tuiModel) itemParts(p palette, w, bh int) (head, mid, answer []string) {
	wt := m.item.wait
	wide := w >= tuiWideWidth
	for _, l := range tuiWrap(wt.title, w-2) {
		head = append(head, " "+p.bold().Render(l))
	}
	pills := " " + m.kindPill(p, wt.kind)
	if wt.kind == kindSignOff && m.item.ans.mode == ansDone {
		pills += " " + p.pill("answered", pillOK)
	}
	if wt.goal.Title != "" {
		pills += " " + p.pill("Goal: "+wt.goal.Title, pillAccent)
	}
	head = append(head, pills, "")

	asked := func(cw int) []string {
		notes := tuiSafeLines(m.item.notes)
		if strings.TrimSpace(notes) == "" {
			return nil
		}
		title := "NOTES"
		if wt.kind == kindSignOff || wt.kind == kindWait {
			title = "WHAT IS ASKED"
		}
		return append([]string{tuiRuled(p, title, cw)}, tuiIndent(tuiWrap(notes, cw-4))...)
	}
	since := strings.TrimPrefix(strings.TrimPrefix(waitSince(wt, m.clock()), "waiting "), "open ")
	sinceLabel := "Waiting"
	if wt.kind != kindSignOff && wt.kind != kindWait {
		sinceLabel = "Open for"
	}
	if wt.created == nil {
		since = strings.TrimPrefix(waitSince(wt, m.clock()), "seen ")
		sinceLabel = "Seen"
	}
	lw := w * 55 / 100
	rw := w - lw - 2
	aw := w - 2
	if wide {
		aw = rw - 4
	}
	artifact := m.artifactLines(p, aw)
	var rows [][2]string
	if wt.goal.Title != "" {
		rows = append(rows, [2]string{"Goal", wt.goal.Title})
	}
	if wt.task.ID != "" && wt.task.ID != wt.id {
		rows = append(rows, [2]string{"Task", wt.task.Title})
	}
	if wt.project != "" {
		rows = append(rows, [2]string{"Project", wt.project})
	}
	rows = append(rows, [2]string{"Status", whyLine(wt, wt.kind == kindSignOff && m.item.ans.mode == ansDone)}, [2]string{sinceLabel, since}, [2]string{"Id", wt.id})
	context := contextRows(p, rows)

	answer = m.answerArea(p, w, bh-len(head))

	if wide {
		left := asked(lw)
		right := tuiBox(p, "Artifacts", "", artifact, rw, len(artifact)+2, p.accent)
		right = append(right, tuiBox(p, "Context", "", context, rw, len(context)+2, p.accent)...)
		mid = tuiJoin([][]string{left, right}, []int{lw, rw}, "  ", max(len(left), len(right)))
	} else {
		if a := asked(w); a != nil {
			mid = append(mid, a...)
			mid = append(mid, "")
		}
		mid = append(mid, tuiRuled(p, "ARTIFACTS", w))
		mid = append(mid, tuiIndent(artifact)...)
		mid = append(mid, "", tuiRuled(p, "CONTEXT", w))
		mid = append(mid, tuiIndent(context)...)
	}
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
