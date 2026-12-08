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

func whyLines(w tuiWait) string {
	switch w.kind {
	case kindSignOff:
		return "Work waits on your answer and cannot go on without it. Any answer closes the question and lets the work go on; utena gives the answer no other meaning. Your answer and text are recorded on the question (utena work show " + w.id + ")."
	case kindWait:
		return "Work waits on this and cannot go on until it is closed. Close it with: utena work close " + w.id
	case kindBlocked:
		return "Tagged blocked: the work stopped and asked."
	case kindTask:
		return "A Task of this Goal: shown to read, not waiting on you."
	}
	return "Tagged as needing a person: the work asked for you."
}

func (m *tuiModel) artifactLines(p palette, w int) []string {
	rows := m.artifactRows(p, w)
	link := tuiSafeText(m.item.wait.link)
	if link == "" {
		if len(rows) > 0 {
			return rows
		}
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
	return append(lines, rows...)
}

func (m *tuiModel) itemParts(p palette, w, bh int) (head, mid, answer []string) {
	wt := m.item.wait
	wide := w >= tuiWideWidth
	for _, l := range tuiWrap(wt.title, w-2) {
		head = append(head, " "+p.bold().Render(l))
	}
	pills := " " + m.kindPill(p, wt.kind)
	switch {
	case wt.kind == kindSignOff && m.item.ans.mode == ansDone:
		pills += " " + p.pill("answered", pillOK)
	case wt.kind != kindBlocked && wt.kind != kindTask && m.item.ans.mode != ansGone:
		pills += " " + p.pill("waiting on you", pillWait)
	}
	if wt.goal.Title != "" {
		pills += " " + p.pill("Goal: "+wt.goal.Title, pillAccent)
	}
	head = append(head, pills, "")

	asked := func(cw int) []string {
		if strings.TrimSpace(m.item.notes) == "" {
			return nil
		}
		return append([]string{tuiRuled(p, "WHAT IS ASKED", cw)}, tuiIndent(tuiWrap(m.item.notes, cw-4))...)
	}
	why := func(cw int) []string {
		return append([]string{tuiRuled(p, "WHY IT IS HERE", cw)}, tuiIndent(tuiWrap(whyLines(wt), cw-4))...)
	}
	label := func(s string) string { return p.fg(p.muted).Render(tuiFit(s, 8)) }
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
	var context []string
	if wt.goal.Title != "" {
		context = append(context, label("Goal")+wt.goal.Title)
	}
	if wt.task.ID != "" && wt.task.ID != wt.id {
		context = append(context, label("Task")+wt.task.Title)
	}
	if wt.project != "" {
		context = append(context, label("Project")+wt.project)
	}
	context = append(context, label(sinceLabel)+since, label("Id")+wt.id)

	answer = m.answerArea(p, w, bh-len(head))

	if wide {
		left := append(asked(lw), "")
		left = append(left, why(lw)...)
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
		mid = append(mid, "")
		mid = append(mid, why(w)...)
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
