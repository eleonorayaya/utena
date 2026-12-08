package main

import (
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

const tuiWideWidth = 100

func (m *tuiModel) View() tea.View {
	v := tea.NewView(m.render())
	v.AltScreen = true
	return v
}

func (m *tuiModel) render() string {
	if m.w < tuiMinWidth || m.h < tuiMinHeight {
		return m.tooSmall()
	}
	p := m.palette()
	status := m.statusLine(p)
	bh := m.h - 2
	if status != "" {
		bh--
	}
	var body []string
	switch {
	case m.help:
		body = m.viewHelp(p, m.w, bh)
	case m.screen == screenDoc:
		body = m.viewDoc(p, m.w, bh)
	case m.screen == screenItem:
		body = m.viewItem(p, m.w, bh)
	case m.screen == screenGoals:
		body = m.viewGoals(p, m.w, bh)
	case m.screen == screenGoal:
		body = m.viewGoal(p, m.w, bh)
	default:
		body = m.viewNow(p, m.w, bh)
	}
	if !m.stale.IsZero() && !m.help && m.screen != screenDoc {
		for i, l := range body {
			body[i] = p.fg(p.muted).Render(ansi.Strip(l))
		}
	}
	lines := []string{m.header(p)}
	for i := range bh {
		l := ""
		if i < len(body) {
			l = body[i]
		}
		lines = append(lines, ansi.Truncate(l, m.w, ""))
	}
	if status != "" {
		lines = append(lines, ansi.Truncate(status, m.w, "…"))
	}
	lines = append(lines, m.hintsLine(p))
	return strings.Join(lines, "\n")
}

func (m *tuiModel) bodyHeight(p palette) int {
	if m.statusLine(p) != "" {
		return m.h - 3
	}
	return m.h - 2
}

func (m *tuiModel) tooSmall() string {
	return "utena tui needs at least " + strconv.Itoa(tuiMinWidth) + "×" + strconv.Itoa(tuiMinHeight) + "\n" +
		"this terminal is " + strconv.Itoa(m.w) + "×" + strconv.Itoa(m.h) + "\n" +
		"q quits"
}

func (m *tuiModel) statusLine(p palette) string {
	var parts []string
	if !m.stale.IsZero() {
		parts = append(parts, p.fg(p.err).Render("STALE since "+m.stale.Format("15:04:05")))
	}
	if m.loadErr != "" {
		parts = append(parts, p.fg(p.err).Render(m.loadErr))
	}
	if m.item.showErr != "" && m.screen == screenItem {
		parts = append(parts, p.fg(p.err).Render(m.item.showErr))
	}
	if m.docErr != "" {
		parts = append(parts, p.fg(p.err).Render(m.docErr))
	}
	if m.screen == screenItem && m.item.ans.err != "" {
		parts = append(parts, p.fg(p.err).Render(tuiSafeText(m.item.ans.err)))
	}
	if m.screen == screenDoc && m.doc.query != "" && !m.doc.typing {
		parts = append(parts, p.fg(p.wait).Render(m.searchStatus()))
	}
	if m.notice != "" {
		parts = append(parts, p.fg(p.wait).Render(m.notice))
	}
	if len(m.list.Items) >= 100 {
		parts = append(parts, p.fg(p.wait).Render("100 items (the server's limit: more may exist)"))
	}
	if m.filter != "" && !m.filtering {
		parts = append(parts, p.fg(p.wait).Render("filter: "+m.filter+" (esc clears)"))
	}
	if m.warning != "" {
		parts = append(parts, p.fg(p.wait).Render(m.warning))
	}
	if len(parts) == 0 {
		return ""
	}
	return " " + strings.Join(parts, "  ")
}

func (m *tuiModel) header(p palette) string {
	left := p.appPill("utena")
	tab := func(name string, on bool) string {
		if on {
			return p.onBar(p.accent, true).Render(" " + name + " ")
		}
		return p.onBar(p.muted, false).Render(" " + name + " ")
	}
	crumb := func(names ...string) string {
		var parts []string
		for i, n := range names {
			parts = append(parts, tab(n, i == len(names)-1))
		}
		return strings.Join(parts, p.onBar(p.muted, false).Render("›"))
	}
	var tabs string
	switch {
	case m.screen == screenDoc && !m.help:
		names := []string{"Now", "Item"}
		if m.from == screenGoal {
			names = []string{"Goals", "Goal", "Item"}
		}
		tabs = crumb(append(names, filepath.Base(m.doc.path))...)
	case m.help || m.screen == screenNow:
		tabs = tab("Now", m.screen == screenNow) + tab("Goals", false)
		if m.help {
			tabs = tab("Now", false) + tab("Goals", false)
		}
	case m.screen == screenGoals:
		tabs = tab("Now", false) + tab("Goals", true)
	case m.screen == screenGoal:
		tabs = crumb("Goals", "Goal")
	case m.from == screenGoal:
		tabs = crumb("Goals", "Goal", "Item")
	default:
		tabs = crumb("Now", "Item")
	}
	n := len(m.data.waits)
	count := strconv.Itoa(n) + " wait on you"
	if n == 1 {
		count = "1 waits on you"
	}
	clock := p.onBar(p.muted, false).Render(" " + m.clock().Format("15:04") + " ")
	right := p.pill(count, pillWait) + clock
	gap := m.w - ansi.StringWidth(left) - ansi.StringWidth(tabs) - ansi.StringWidth(right)
	if gap < 1 {
		right = p.pill(count, pillWait)
		gap = m.w - ansi.StringWidth(left) - ansi.StringWidth(tabs) - ansi.StringWidth(right)
	}
	return ansi.Truncate(left+tabs+p.onBar(p.muted, false).Render(strings.Repeat(" ", max(gap, 0)))+right, m.w, "")
}

func (m *tuiModel) hintsLine(p palette) string {
	if m.filtering {
		return ansi.Truncate(" "+p.fg(p.accent).Render("/")+m.filter+p.fg(p.muted).Render("▏  ⏎ keep  esc clear"), m.w, "")
	}
	if m.screen == screenDoc && m.doc.typing && !m.help {
		return ansi.Truncate(" "+p.fg(p.accent).Render("/")+m.doc.query+p.fg(p.muted).Render("▏  "+m.searchCount()+"  ⏎ keep  esc clear"), m.w, "")
	}
	hint := func(b key.Binding) [2]string { return [2]string{b.Help().Key, b.Help().Desc} }
	core := func(first ...[2]string) [][2]string {
		return append(first, hint(m.keys.refresh), hint(m.keys.help), hint(m.keys.quit))
	}
	var tries [][][2]string
	switch {
	case m.help:
		tries = [][][2]string{{hint(m.keys.back), hint(m.keys.quit)}}
	case m.screen == screenDoc:
		tries = m.docHints(hint)
	case m.screen == screenItem && m.answerKeysOn() && m.item.ans.mode != ansNoAction:
		tries = m.answerHints(hint)
	case m.screen == screenItem:
		first := [][2]string{{"↑↓", "next"}}
		if m.linkOpenable() {
			first = append(first, m.openHint())
		}
		tries = [][][2]string{
			core(append(slices.Concat(first, m.linkHints(hint)), hint(m.keys.back))...),
			core(append(first, hint(m.keys.back))...),
			core([2]string{"↑↓", "next"}, hint(m.keys.back)),
		}
	case m.screen == screenGoal:
		tries = [][][2]string{
			core([2]string{"↑↓", "move"}, hint(m.keys.open), hint(m.keys.filter), hint(m.keys.back)),
			core([2]string{"↑↓", "move"}, hint(m.keys.open), hint(m.keys.back)),
		}
	default:
		other := hint(m.keys.toGoals)
		if m.screen == screenGoals {
			other = [2]string{"n", "Now"}
		}
		tries = [][][2]string{
			core([2]string{"↑↓", "move"}, hint(m.keys.open), other, hint(m.keys.filter)),
			core([2]string{"↑↓", "move"}, hint(m.keys.open), hint(m.keys.filter)),
			core([2]string{"↑↓", "move"}, hint(m.keys.open)),
		}
	}
	for _, pairs := range tries {
		if tuiHintsWidth(pairs) <= m.w {
			return tuiHints(p, m.w, pairs)
		}
	}
	return tuiHints(p, m.w, tries[len(tries)-1])
}

func (m *tuiModel) viewHelp(p palette, w, bh int) []string {
	groups := m.keys.nowHelp()
	switch m.screen {
	case screenItem:
		groups = m.keys.itemHelp()
		if m.answerKeysOn() {
			groups = append(groups, m.keys.answerHelp())
		}
	case screenGoal:
		groups = m.keys.goalHelp()
	case screenDoc:
		groups = m.keys.docHelp()
	}
	var lines []string
	for gi, group := range groups {
		if gi > 0 {
			lines = append(lines, "")
		}
		for _, b := range group {
			lines = append(lines, p.fg(p.accent).Render(tuiFit(b.Help().Key, 8))+" "+b.Help().Desc)
		}
	}
	bw := min(w-4, 64)
	if m.opts.warning != "" {
		lines = append(lines, "")
		for _, l := range tuiWrap(m.opts.warning, bw-4) {
			lines = append(lines, p.fg(p.wait).Render(l))
		}
	}
	box := tuiBox(p, "Keys", "", lines, bw, len(lines)+2, p.accent)
	out := make([]string, 0, bh)
	for range max((bh-len(box))/2, 0) {
		out = append(out, "")
	}
	for _, l := range box {
		out = append(out, strings.Repeat(" ", max((w-bw)/2, 0))+l)
	}
	return out
}

func splitRows(avail, a, b, minB int) (int, int) {
	if a+b <= avail {
		return a, b
	}
	rb := min(b, max(minB, avail/3))
	ra := avail - rb
	if a < ra {
		ra = a
		rb = min(b, avail-a)
	}
	return max(ra, 0), max(rb, 0)
}

func windowed(p palette, blocks [][]string, sel, per, room int) []string {
	if per < 1 || room < 1 {
		return nil
	}
	n := room / per
	if len(blocks) <= n {
		return flatten(blocks)
	}
	if n < 2 {
		return flatten(blocks[min(sel, len(blocks)-1):][:1])
	}
	show := n - 1
	start := 0
	if sel >= show {
		start = sel - show + 1
	}
	out := flatten(blocks[start : start+show])
	return append(out, tuiMore(p, len(blocks)-show))
}

func flatten(blocks [][]string) []string {
	var out []string
	for _, b := range blocks {
		out = append(out, b...)
	}
	return out
}

func (m *tuiModel) waitBlocks(p palette, w int, two bool) [][]string {
	waits := m.visWaits()
	blocks := make([][]string, 0, len(waits))
	for i, wt := range waits {
		sel := i == m.now.idx
		mark := m.mark(sel, "w:"+wt.id)
		right := p.fg(p.muted).Render(waitSince(wt, m.clock()) + " ")
		block := []string{tuiLine(p, sel, w, right, tuiSeg{mark, p.accent, true}, tuiSeg{tuiFit(wt.kind, 9) + " ", p.kindColor(wt.kind), false}, tuiSeg{wt.title, nil, true})}
		if two {
			meta := ""
			if wt.goal.Title != "" {
				meta = "Goal: " + wt.goal.Title
			}
			if wt.link != "" {
				if meta != "" {
					meta += " · "
				}
				meta += tuiSafeText(wt.link)
			}
			if meta != "" {
				block = append(block, tuiLine(p, false, w, "", tuiSeg{"            ", nil, false}, tuiSeg{meta, p.muted, false}))
			}
		}
		blocks = append(blocks, block)
	}
	return blocks
}

func (m *tuiModel) mark(sel bool, key string) string {
	switch {
	case sel:
		return "› "
	case m.changed[key]:
		return "* "
	}
	return "  "
}

func (m *tuiModel) goalLines(p palette, w int, long, pick bool, goals []tuiGoal) []string {
	lines := make([]string, 0, len(goals))
	for i, g := range goals {
		var counts []string
		if g.open > 0 {
			counts = append(counts, strconv.Itoa(g.open)+" open")
			if long {
				counts[0] = strconv.Itoa(g.open) + " Tasks open"
				if g.open == 1 {
					counts[0] = "1 Task open"
				}
			}
		}
		if n := g.forYou(); n > 0 {
			counts = append(counts, strconv.Itoa(n)+" for you")
		}
		count := strings.Join(counts, " · ")
		if count != "" {
			count += " "
		}
		sel := pick && i == m.goals.idx
		state := tuiSeg{strings.Repeat(" ", 10), nil, false}
		if g.hasBlocked() {
			state = tuiSeg{"● " + tuiFit(goalBlocked, 7) + " ", p.goalColor(goalBlocked), false}
		}
		parts := []tuiSeg{state, {g.item.Title, nil, true}}
		if pick {
			parts = append([]tuiSeg{{m.mark(sel, "g:"+g.item.ID), p.accent, true}}, parts...)
		}
		lines = append(lines, tuiLine(p, sel, w, p.fg(p.muted).Render(count), parts...))
	}
	return lines
}

const tuiWaitsLegend = "⊘ waits on the item above"

func (m *tuiModel) legend(p palette, w int) []string {
	return []string{ansi.Truncate(" "+p.fg(p.muted).Render(tuiWaitsLegend), w, "")}
}

func (m *tuiModel) taskLine(p palette, sel bool, w int, t tuiTask) string {
	mark := tuiSeg{m.mark(sel, "t:"+t.item.ID), p.accent, true}
	if t.state == "waiting" {
		return tuiLine(p, sel, w, "", mark, tuiSeg{"⊘ " + t.item.Title, p.muted, false})
	}
	word := tuiSeg{strings.Repeat(" ", 13), nil, false}
	if t.word != "" {
		word = tuiSeg{"● " + tuiFit(t.word, 10) + " ", p.goalColor(t.word), false}
	}
	right := ""
	if t.who != "" {
		right = p.fg(p.muted).Render(t.who + " ")
	}
	return tuiLine(p, sel, w, right, mark, word, tuiSeg{t.item.Title, nil, true})
}

func (m *tuiModel) viewNow(p palette, w, bh int) []string {
	wide := w >= tuiWideWidth
	waits, flight := m.visWaits(), m.visFlight()
	out := []string{tuiRuled(p, "WAITS ON YOU  "+strconv.Itoa(len(waits)), w)}
	per := 1
	if wide {
		per = 2
	}
	empty := func(text string) []string { return []string{p.fg(p.muted).Render("  " + text)} }
	goalsNone := "No Goals in flight."
	if m.filter != "" {
		goalsNone = "No match."
	}
	waitsNone := "Nothing waits on you."
	if m.filter != "" {
		waitsNone = "No match."
	}
	if wide {
		goalsH := 3
		if len(flight) > 0 {
			goalsH = min(len(flight)+2, max(4, bh/3))
		}
		room := bh - 1 - 1 - goalsH
		if len(waits) == 0 {
			out = append(out, empty(waitsNone)...)
		} else {
			out = append(out, windowed(p, m.waitBlocks(p, w, true), m.now.idx, per, room)...)
		}
		out = append(out, "")
		goals := m.goalLines(p, w-4, true, false, flight)
		if len(goals) == 0 {
			goals = []string{p.fg(p.muted).Render(goalsNone)}
		}
		if len(goals) > goalsH-2 {
			goals = append(goals[:max(goalsH-3, 0)], tuiMore(p, len(goals)-max(goalsH-3, 0)))
		}
		return append(out, tuiBox(p, "Goals in flight", strconv.Itoa(len(flight)), goals, w, goalsH, p.accentAlt)...)
	}
	avail := bh - 3
	waitRows, goalRows := splitRows(avail, max(len(waits), 1), max(len(flight), 1), 3)
	if len(waits) == 0 {
		out = append(out, empty(waitsNone)...)
	} else {
		out = append(out, windowed(p, m.waitBlocks(p, w, false), m.now.idx, 1, waitRows)...)
	}
	out = append(out, "", tuiRuled(p, "GOALS IN FLIGHT  "+strconv.Itoa(len(flight)), w))
	goals := m.goalLines(p, w, false, false, flight)
	switch {
	case len(goals) == 0:
		out = append(out, empty(goalsNone)...)
	case len(goals) > goalRows:
		keep := max(goalRows-1, 0)
		out = append(out, goals[:keep]...)
		out = append(out, tuiMore(p, len(goals)-keep))
	default:
		out = append(out, goals...)
	}
	return out
}

func (m *tuiModel) viewGoals(p palette, w, bh int) []string {
	goals := m.visGoals()
	out := []string{tuiRuled(p, "GOALS  "+strconv.Itoa(len(goals)), w)}
	if len(goals) == 0 {
		none := "No Goals."
		if m.filter != "" {
			none = "No match."
		}
		return append(out, p.fg(p.muted).Render("  "+none))
	}
	lines := m.goalLines(p, w, w >= tuiWideWidth, true, goals)
	blocks := make([][]string, len(lines))
	for i, l := range lines {
		blocks[i] = []string{l}
	}
	room := bh - 1
	waits := slices.ContainsFunc(goals, func(g tuiGoal) bool {
		return slices.ContainsFunc(g.tasks, func(t tuiTask) bool { return t.state == "waiting" })
	})
	if waits {
		room--
	}
	out = append(out, windowed(p, blocks, m.goals.idx, 1, room)...)
	if waits {
		out = append(out, m.legend(p, w)...)
	}
	return out
}

const tuiGoalNotesMax = 8

func (m *tuiModel) goalNotes(p palette, g tuiGoal, w, bh int) []string {
	notes := tuiSafeLines(g.item.Notes)
	if strings.TrimSpace(notes) == "" {
		return nil
	}
	lines := tuiIndent(tuiWrap(notes, w-4))
	limit := min(tuiGoalNotesMax, max(bh-8, 1))
	if len(lines) > limit {
		lines = append(lines[:limit-1], p.fg(p.muted).Render("  …"))
	}
	return append(append([]string{tuiRuled(p, "NOTES", w)}, lines...), "")
}

func (m *tuiModel) viewGoal(p palette, w, bh int) []string {
	g, ok := m.goalByID(m.goals.id)
	if !ok {
		return nil
	}
	head := " " + p.bold().Render(g.item.Title)
	if g.hasBlocked() {
		head += " " + p.fg(p.goalColor(goalBlocked)).Render("● "+goalBlocked)
	}
	tasks := m.visTasks()
	out := []string{ansi.Truncate(head, w, "…"), ""}
	out = append(out, m.goalNotes(p, g, w, bh)...)
	out = append(out, tuiRuled(p, "TASKS  "+strconv.Itoa(len(tasks)), w))
	if len(tasks) == 0 {
		none := "No Tasks."
		if m.filter != "" {
			none = "No match."
		}
		return append(out, p.fg(p.muted).Render("  "+none))
	}
	blocks := make([][]string, len(tasks))
	for i, t := range tasks {
		blocks[i] = []string{m.taskLine(p, i == m.tasks.idx, w, t)}
	}
	room := bh - len(out)
	waits := slices.ContainsFunc(tasks, func(t tuiTask) bool { return t.state == "waiting" })
	if waits {
		room--
	}
	out = append(out, windowed(p, blocks, m.tasks.idx, 1, room)...)
	if waits {
		out = append(out, m.legend(p, w)...)
	}
	return out
}
