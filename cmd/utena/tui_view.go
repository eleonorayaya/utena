package main

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/eleonorayaya/utena/internal/api"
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
	crumbs := 0
	if m.crumbsOn() {
		crumbs = 1
	}
	bh -= crumbs
	var body []string
	switch {
	case m.help:
		body = m.viewHelp(p, m.w, bh)
	case m.creating() && m.create.mode >= createConfirm:
		body = m.viewCreateConfirm(p, m.w, bh)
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
	if crumbs > 0 {
		body = append([]string{m.crumbLine(p, m.w)}, body...)
		bh += crumbs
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
	h := m.h - 2
	if m.statusLine(p) != "" {
		h--
	}
	if m.crumbsOn() {
		h--
	}
	return h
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
	if m.goalItem.showErr != "" && m.screen == screenGoal {
		parts = append(parts, p.fg(p.err).Render(m.goalItem.showErr))
	}
	if m.creating() && m.create.err != "" && m.create.mode == createConfirm {
		parts = append(parts, p.fg(p.err).Render(tuiSafeText(m.create.err)))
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
	// The tabs name the two top pages; the breadcrumb line under them says where the page lives.
	tabs := tab("Home", m.screen == screenNow && !m.help) + tab("Goals", m.screen == screenGoals && !m.help)
	var counts []string
	if n := m.countKind(kindApproval); n > 0 {
		counts = append(counts, strconv.Itoa(n)+" to approve")
	}
	if n := len(m.data.waits) - m.countKind(kindApproval); n > 0 {
		counts = append(counts, strconv.Itoa(n)+" to do")
	}
	count := ""
	if len(counts) > 0 {
		count = p.onBar(p.wait, false).Render(" " + strings.Join(counts, " · ") + " ")
	}
	clock := p.onBar(p.muted, false).Render(" " + m.clock().Format("15:04") + " ")
	right := count + clock
	gap := m.w - ansi.StringWidth(left) - ansi.StringWidth(tabs) - ansi.StringWidth(right)
	if gap < 1 {
		right = count
		gap = m.w - ansi.StringWidth(left) - ansi.StringWidth(tabs) - ansi.StringWidth(right)
	}
	return ansi.Truncate(left+tabs+p.onBar(p.muted, false).Render(strings.Repeat(" ", max(gap, 0)))+right, m.w, "")
}

func (m *tuiModel) hintsLine(p palette) string {
	if m.filtering {
		return ansi.Truncate(" "+p.fg(p.accent).Render("/")+m.filter+p.fg(p.muted).Render("▏  ⏎ keep  esc clear"), m.w, "")
	}
	if m.creating() && !m.help {
		if m.create.mode == createConfirm {
			verb := "make it"
			if m.create.edit {
				verb = "send it"
			}
			if m.create.cancel {
				verb = "cancel it"
			}
			return tuiHints(p, m.w, [][2]string{{"y", verb}, {"esc", "back"}})
		}
		return m.createLine(p)
	}
	if m.noteEditing() && !m.help {
		return m.noteEditLine(p)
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
		first := [][2]string{{"↑↓", "scroll"}}
		if g := m.goalHint(); g != ([2]string{}) {
			first = append(first, g)
		}
		if m.linkOpenable() {
			first = append(first, m.openHint())
		}
		sel := slices.Concat(m.linkHints(hint), m.noteEditHints(hint))
		tries = tuiFooterTries(first, sel, sel, [][][2]string{
			core(hint(m.keys.back)),
			{hint(m.keys.back), hint(m.keys.help), hint(m.keys.quit)},
			{hint(m.keys.help), hint(m.keys.quit)},
		}, 2)
	case m.screen == screenGoal:
		move, docs := [2]string{"↑↓", "move"}, hint(m.keys.docs)
		back, help, quit := hint(m.keys.back), hint(m.keys.help), hint(m.keys.quit)
		var sel, short []([2]string)
		var general [][][2]string
		sec := [2]string{"tab", "notes"}
		if m.inNotes() {
			sec[1] = "tasks"
		}
		if m.inNotes() {
			sel = [][2]string{hint(m.keys.noteAdd), hint(m.keys.editNote), hint(m.keys.removeNote)}
			short = [][2]string{{"n", "add"}, {"e", "edit"}, {"x", "remove"}}
			general = [][][2]string{
				core(sec, hint(m.keys.open), hint(m.keys.toggle), docs, back),
				core(sec, back),
				core(back),
				{back, help, quit},
				{help, quit},
			}
		} else {
			sel = [][2]string{hint(m.keys.open), hint(m.keys.toggle), hint(m.keys.pause), hint(m.keys.newTask), hint(m.keys.editTitle)}
			short = sel
			add := hint(m.keys.noteAdd)
			var tier [][2]string
			if m.goalNoteCount() > 0 {
				tier = [][2]string{add, sec}
			} else {
				tier = [][2]string{add}
			}
			general = [][][2]string{
				core(slices.Concat(tier, [][2]string{docs, hint(m.keys.filter), back})...),
				core(slices.Concat(tier, [][2]string{docs, back})...),
				core(slices.Concat(tier, [][2]string{back})...),
				core(back),
				{back, help, quit},
				{help, quit},
			}
			if len(m.goalItem.artifacts) == 0 {
				for i := range general[:2] {
					general[i] = slices.DeleteFunc(general[i], func(p [2]string) bool { return p == docs })
				}
			}
		}
		tries = tuiFooterTries([][2]string{move}, sel, short, general, len(general)-1)
	case m.screen == screenGoals:
		move, other := [2]string{"↑↓", "move"}, [2]string{"n", "Home"}
		tries = [][][2]string{
			core(move, hint(m.keys.open), hint(m.keys.toggle), hint(m.keys.newTask), hint(m.keys.newGoal), hint(m.keys.editTitle), hint(m.keys.cancel), other, hint(m.keys.filter)),
			core(move, hint(m.keys.open), hint(m.keys.toggle), hint(m.keys.newTask), hint(m.keys.newGoal), hint(m.keys.editTitle), hint(m.keys.cancel), hint(m.keys.filter)),
			{move, hint(m.keys.open), hint(m.keys.toggle), hint(m.keys.newTask), hint(m.keys.newGoal), hint(m.keys.editTitle), hint(m.keys.cancel), hint(m.keys.filter), hint(m.keys.help), hint(m.keys.quit)},
			core(move, hint(m.keys.open), hint(m.keys.toggle), hint(m.keys.newTask), hint(m.keys.editTitle), other, hint(m.keys.filter)),
			core(move, hint(m.keys.open), hint(m.keys.toggle), hint(m.keys.filter)),
			core(move, hint(m.keys.open), hint(m.keys.toggle)),
			{move, hint(m.keys.open), hint(m.keys.toggle), hint(m.keys.help), hint(m.keys.quit)},
		}
	default:
		other := hint(m.keys.toGoals)
		tries = [][][2]string{
			core([2]string{"↑↓", "move"}, hint(m.keys.open), hint(m.keys.newTask), hint(m.keys.newGoal), other, hint(m.keys.filter)),
			core([2]string{"↑↓", "move"}, hint(m.keys.open), hint(m.keys.newTask), other, hint(m.keys.filter)),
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
	case screenGoals:
		groups = m.keys.goalsHelp()
	case screenGoal:
		groups = m.keys.goalHelp()
	case screenDoc:
		groups = m.keys.docHelp()
	}
	keyW := 8
	if m.screen == screenDoc {
		keyW = 14
	}
	var lines []string
	for gi, group := range groups {
		if gi > 0 {
			lines = append(lines, "")
		}
		for _, b := range group {
			lines = append(lines, p.fg(p.accent).Render(tuiFit(b.Help().Key, keyW))+" "+b.Help().Desc)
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

// homeKind is the Home block a row is drawn as.
type homeKind int

const (
	homeApprove homeKind = iota
	homeTodo
	homeWorking
	homeOutside
	homePaused
)

// homeSection is one block of Home: its heading and rows.
type homeSection struct {
	title string
	rows  []tuiWait
	kind  homeKind
}

// homeRow is one Home row: two lines, the title (with its state word at the end when it applies),
// then a dim context line. An ask names its project and goal and its docs; an agent row names the
// agent, the workspace and the goal. Never an id.
func (m *tuiModel) homeRow(p palette, w int, wt tuiWait, sel bool, sec homeKind) []string {
	mark := tuiSeg{m.mark(sel, "w:"+wt.id), p.accent, true}
	switch sec {
	case homeOutside:
		block := []string{tuiLine(p, sel, w, "", mark, tuiSeg{"⧖ " + tuiSafeText(wt.title), p.muted, false})}
		if wt.link != "" {
			block = append(block, tuiLine(p, false, w, "", tuiSeg{"    ▤ " + tuiShowName(tuiSafeText(wt.link)), p.faint, false}))
		}
		return block
	case homeApprove, homeTodo:
		word := wordToDo
		if sec == homeApprove {
			word = wordToApprove
		}
		right := p.fg(p.goalColor(word)).Render(word + " ")
		block := []string{tuiLine(p, sel, w, right, mark, tuiSeg{tuiSafeText(wt.title), nil, true})}
		ctx := homeContext(wt)
		if docs := m.homeDocs(wt); docs != "" {
			if ctx != "" {
				ctx += "  "
			}
			ctx += "▤ " + docs
		}
		return append(block, tuiLine(p, false, w, p.fg(p.faint).Render(waitSince(wt, m.clock())+" "), tuiSeg{"    " + ctx, p.muted, false}))
	}
	// An agent row: Working now, or Paused (dim).
	title := tuiSeg{tuiSafeText(wt.title), nil, false}
	right := ""
	if sec == homePaused {
		title.fg = p.muted
	} else if m.blocked(wt) {
		right = p.fg(p.blocked).Render("blocked ")
	}
	block := []string{tuiLine(p, sel, w, right, mark, title)}
	return append(block, tuiLine(p, false, w, "", tuiSeg{"    " + m.agentContext(wt), p.faint, false}))
}

// homeContext is "project › goal" for an ask; a goal's own ask names the project only.
func homeContext(wt tuiWait) string {
	var parts []string
	if wt.project != "" {
		parts = append(parts, wt.project)
	}
	if wt.goal.Title != "" && wt.goal.ID != wt.id {
		parts = append(parts, wt.goal.Title)
	}
	return tuiSafeText(strings.Join(parts, " › "))
}

// homeDocs is the file names of the docs an ask carries.
func (m *tuiModel) homeDocs(wt tuiWait) string {
	it := wt.task
	if it.ID == "" {
		it = wt.goal
	}
	links := it.Links
	if len(links) == 0 && wt.link != "" {
		links = []string{wt.link}
	}
	var names []string
	for _, l := range links {
		names = append(names, tuiShowName(tuiSafeText(l)))
	}
	return strings.Join(names, " ")
}

// agentContext is "agent · workspace · goal or task" for a row an agent works.
func (m *tuiModel) agentContext(wt tuiWait) string {
	var parts []string
	if who := m.you(whoName(wt.task.Assignee)); who != "" {
		parts = append(parts, who)
	}
	if ws, _, ok := strings.Cut(wt.task.Assignee, "."); ok && !strings.HasPrefix(wt.task.Assignee, "person:") {
		parts = append(parts, ws)
	}
	if wt.goal.Title != "" {
		parts = append(parts, wt.goal.Title)
	} else if wt.task.Parent != "" {
		for _, it := range m.list.Items {
			if it.ID == wt.task.Parent {
				parts = append(parts, it.Title)
			}
		}
	}
	return tuiSafeText(strings.Join(parts, " · "))
}

// blocked is true when the agent holding wt's task waits on a prompt: the state agent ls reports.
func (m *tuiModel) blocked(wt tuiWait) bool {
	return wt.task.Assignee != "" && m.agents[wt.task.Assignee] == "blocked"
}

// homeHay is what the Home filter also searches besides the title: the agent, the workspace and the goal.
func homeHay(wt tuiWait) string {
	return wt.task.Assignee + " " + wt.goal.Title
}

// workingLine is one dim line (Goals and Goal pages): the title, then who and the workspace on the
// right.
func (m *tuiModel) workingLine(p palette, w int, wt tuiWait, sel bool, mark tuiSeg) string {
	right := ""
	if who := m.you(whoName(wt.task.Assignee)); who != "" {
		right += p.fg(p.muted).Render(who + " ")
		if ws, _, ok := strings.Cut(wt.task.Assignee, "."); ok && !strings.HasPrefix(wt.task.Assignee, "person:") {
			right += p.fg(p.faint).Render(ws + " ")
		}
	}
	return tuiLine(p, sel, w, right, mark, tuiSeg{wt.title, p.muted, false})
}

func (m *tuiModel) mark(sel bool, _ string) string {
	if sel {
		return "› "
	}
	return "  "
}

// you is a person as a row names them: "you" for the signed-in person.
func (m *tuiModel) you(who string) string {
	if who != "" && who == m.me {
		return "you"
	}
	return who
}

// goalLine is one goal row. The grid of every list: a 2-cell gutter, a 2-cell disclosure cell
// (▸ collapsed, ▾ open, · no tasks), then the title; a task sits 2 cells deeper, a subtask 2 more.
func (m *tuiModel) goalLine(p palette, w int, long bool, g tuiGoal) string {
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
	dim := g.open == 0 && len(g.pausedTasks) > 0
	if dim {
		counts = append(counts, strconv.Itoa(len(g.pausedTasks))+" paused")
	}
	count := strings.Join(counts, " · ")
	if count != "" {
		count += " "
	}
	sel := g.item.ID == m.goals.id
	fold := "· "
	if len(g.tasks) > 0 {
		fold = "▸ "
		if m.expanded[g.item.ID] {
			fold = "▾ "
		}
	}
	parts := []tuiSeg{{m.mark(sel, "g:"+g.item.ID), p.accent, true}, {fold, p.muted, false}, {g.item.Title, nil, true}}
	if dim && !sel {
		parts[2] = tuiSeg{g.item.Title, p.muted, false}
	}
	return tuiLine(p, sel, w, p.fg(p.muted).Render(count), parts...)
}

// taskLine is one task row on the same grid as goalLine; indent is the space before it when it
// sits under a goal row, and the task's depth adds 2 cells per level. The cell before the title is
// ▸/▾ for a task with subtasks, else ⊘ when it waits, ● when someone works it, else blank.
func (m *tuiModel) taskLine(p palette, sel bool, w int, t tuiTask, indent string, open bool) string {
	mark := tuiSeg{m.mark(sel, "t:"+t.item.ID), p.accent, true}
	pad := tuiSeg{indent + strings.Repeat("  ", t.depth), nil, false}
	cell := tuiSeg{"  ", nil, false}
	title := tuiSeg{t.item.Title, nil, true}
	switch {
	case len(t.subs) > 0:
		cell = tuiSeg{"▸ ", p.muted, false}
		if open {
			cell.text = "▾ "
		}
	case t.state == "waiting":
		cell = tuiSeg{"⊘ ", p.muted, false}
	case t.word != "":
		cell = tuiSeg{"● ", p.goalColor(t.word), false}
	}
	if t.state == "waiting" {
		title = tuiSeg{t.item.Title, p.muted, false}
	}
	right := ""
	if t.word == wordToDo || t.word == wordToApprove || t.word == wordPaused {
		right = p.fg(p.goalColor(t.word)).Render(t.word) + " "
	}
	if who := m.you(t.who); who != "" {
		right += p.fg(p.muted).Render(who + " ")
	}
	return tuiLine(p, sel, w, right, mark, pad, cell, title)
}

func (m *tuiModel) viewNow(p palette, w, bh int) []string {
	approve, todo, working, outside, paused := m.visHome()
	sections := []homeSection{{"TO APPROVE", approve, homeApprove}, {"TO DO", todo, homeTodo}, {"WORKING NOW", working, homeWorking}, {"WAITING OUTSIDE", outside, homeOutside}, {"PAUSED", paused, homePaused}}
	var lines []string
	var starts, ends []int // the first line and the end of each row in lines
	idx := 0
	for _, s := range sections {
		if len(s.rows) == 0 {
			continue
		}
		if len(lines) > 0 {
			lines = append(lines, "")
		}
		lines = append(lines, tuiRuled(p, s.title+"  "+strconv.Itoa(len(s.rows)), w))
		for _, wt := range s.rows {
			starts = append(starts, len(lines))
			lines = append(lines, m.homeRow(p, w, wt, idx == m.now.idx, s.kind)...)
			ends = append(ends, len(lines))
			idx++
		}
	}
	if len(starts) == 0 {
		none := "Nothing waits on you."
		if m.filter != "" {
			none = "No match."
		}
		return []string{p.fg(p.muted).Render("  " + none)}
	}
	if len(lines) <= bh {
		return lines
	}
	sel := min(max(m.now.idx, 0), len(starts)-1)
	start := 0
	if ends[sel] > bh-1 {
		start = ends[sel] - (bh - 1)
	}
	end := start + bh - 1
	if end >= len(lines) {
		return lines[len(lines)-bh:]
	}
	hidden := 0
	for _, s := range starts {
		if s >= end {
			hidden++
		}
	}
	return append(slices.Clone(lines[start:end]), tuiMore(p, hidden))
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
	var blocks [][]string
	sel := 0
	for _, g := range goals {
		if g.item.ID == m.goals.id {
			sel = len(blocks)
		}
		blocks = append(blocks, []string{m.goalLine(p, w, w >= tuiWideWidth, g)})
		for _, t := range m.openTasks(g) {
			if t.item.ID == m.goals.id {
				sel = len(blocks)
			}
			blocks = append(blocks, []string{m.taskLine(p, t.item.ID == m.goals.id, w, t, "  ", m.expanded[t.item.ID])})
		}
	}
	pausedGoals := m.pausedGoals()
	if paused := m.goalsPaused(); len(paused)+len(pausedGoals) > 0 {
		blocks = append(blocks, []string{tuiRuled(p, "PAUSED  "+strconv.Itoa(len(paused)+len(pausedGoals)), w)})
		for _, g := range pausedGoals {
			on := g.item.ID == m.goals.id
			if on {
				sel = len(blocks)
			}
			blocks = append(blocks, []string{tuiLine(p, on, w, "", tuiSeg{m.mark(on, ""), p.accent, true}, tuiSeg{"  ", nil, false}, tuiSeg{g.item.Title, p.muted, false})})
		}
		for _, t := range paused {
			if t.item.ID == m.goals.id {
				sel = len(blocks)
			}
			blocks = append(blocks, []string{m.workingLine(p, w, t.wait, t.item.ID == m.goals.id, tuiSeg{m.mark(t.item.ID == m.goals.id, ""), p.accent, true})})
		}
	}
	out = append(out, windowed(p, blocks, sel, 1, bh-1)...)
	return out
}

// goalWaits is one line per open item the goal waits for, up to three, then +N.
func (m *tuiModel) goalWaits(p palette, w int) []string {
	var out []string
	waits := m.goalItem.waitsFor
	for i, it := range waits {
		if i == 3 {
			out = append(out, p.fg(p.muted).Render(" +"+strconv.Itoa(len(waits)-3)))
			break
		}
		out = append(out, ansi.Truncate(p.fg(p.muted).Render(" waits for "+it.ID+" "+tuiSafeText(it.Title)), w, "…"))
	}
	return out
}

// goalAttachments is the goal's artifacts by file name, side by side, wrapped to the width.
func (m *tuiModel) goalAttachments(p palette, w int) []string {
	var names []string
	for i, a := range m.goalItem.artifacts {
		name := "▤ " + tuiSafeText(a.Name)
		if i < 9 {
			name = strconv.Itoa(i+1) + " " + name
		}
		if !markdownArtifact(a) {
			name += fmt.Sprintf(" · %s", a.ContentType)
		}
		names = append(names, name)
	}
	var out []string
	if len(names) > 0 || m.goalItem.artErr != "" {
		out = []string{tuiRuled(p, "ATTACHMENTS", w)}
	}
	if m.goalItem.artErr != "" {
		out = append(out, "   "+p.fg(p.muted).Render(tuiSafeText(m.goalItem.artErr)))
	}
	if len(names) == 0 {
		return out
	}
	line := ""
	for _, n := range names {
		if line != "" && ansi.StringWidth(line)+3+ansi.StringWidth(n) > w-3 {
			out = append(out, "   "+line)
			line = ""
		}
		if line != "" {
			line += "   "
		}
		line += n
	}
	return append(out, "   "+line)
}

// goalOwner is "owner <name or you> · runs in <workspace>": the goal's approver and its holder's
// workspace. A part with no value is left out.
func (m *tuiModel) goalOwner(g tuiGoal) string {
	var parts []string
	if ap := g.item.Approver; ap != "" && ap != "none" {
		if who := m.you(whoName(ap)); who != "" {
			parts = append(parts, "owner "+who)
		}
	}
	if ws, _, ok := strings.Cut(g.item.Assignee, "."); ok && !strings.HasPrefix(g.item.Assignee, "person:") {
		parts = append(parts, "runs in "+ws)
	}
	return strings.Join(parts, " · ")
}

// goalNoteBlocks is each note as its own block of wrapped lines; the selected one has the mark.
func (m *tuiModel) goalNoteBlocks(p palette, w int) [][]string {
	var blocks [][]string
	sel := min(m.goalNote, max(m.goalNoteCount()-1, 0))
	for i, n := range api.NoteLines(tuiSafeLines(m.goalItem.notes)) {
		on := m.inNotes() && i == sel
		var lines []string
		for j, l := range tuiWrap(tuiNames(n), w-4) {
			lead := "   "
			if j == 0 && on {
				lead = p.fg(p.accent).Bold(true).Render("›") + "  "
			}
			if on {
				l = p.fg(p.accent).Bold(true).Render(l)
			}
			lines = append(lines, lead+l)
		}
		blocks = append(blocks, lines)
	}
	return blocks
}

func (m *tuiModel) viewGoal(p palette, w, bh int) []string {
	g, ok := m.goalByID(m.goals.id)
	if !ok {
		return nil
	}
	all := m.visTasks()
	tasks := all[:len(all)-len(m.visPaused(g))]
	paused := all[len(tasks):]
	var lines []string
	selStart, selEnd := 0, 0
	mark := func(sel bool, from int) {
		if sel {
			selStart, selEnd = from, len(lines)
		}
	}
	lines = append(lines, ansi.Truncate(" "+p.bold().Render(g.item.Title), w, "…"))
	if o := m.goalOwner(g); o != "" {
		lines = append(lines, ansi.Truncate(p.fg(p.muted).Render(" "+o), w, "…"))
	}
	lines = append(lines, m.goalWaits(p, w)...)
	pinned := len(lines)
	if notes := m.goalNoteBlocks(p, w); len(notes) > 0 {
		lines = append(lines, "", tuiRuled(p, "NOTES", w))
		sel := min(m.goalNote, len(notes)-1)
		for i, b := range notes {
			from := len(lines)
			lines = append(lines, b...)
			mark(m.inNotes() && i == sel, from)
		}
	}
	if att := m.goalAttachments(p, w); len(att) > 0 {
		lines = append(lines, "")
		lines = append(lines, att...)
	}
	if len(tasks) == 0 && len(paused) == 0 && m.filter != "" {
		lines = append(lines, "", p.fg(p.muted).Render("  No match."))
	}
	if len(tasks) > 0 {
		lines = append(lines, "", tuiRuled(p, "TASKS", w))
		for i, t := range tasks {
			from := len(lines)
			lines = append(lines, m.taskLine(p, !m.inNotes() && i == m.tasks.idx, w, t, "", !m.collapsed[t.item.ID]))
			mark(!m.inNotes() && i == m.tasks.idx, from)
		}
	}
	if len(paused) > 0 {
		lines = append(lines, "", tuiRuled(p, "PAUSED", w))
		for j, t := range paused {
			on := !m.inNotes() && len(tasks)+j == m.tasks.idx
			from := len(lines)
			lines = append(lines, m.workingLine(p, w, t.wait, on, tuiSeg{m.mark(on, ""), p.accent, true}))
			mark(on, from)
		}
	}
	if len(lines) <= bh {
		return lines
	}
	// The header stays; the rest scrolls so the selected row (note or task) is in view.
	head, body, room := lines[:pinned], lines[pinned:], bh-pinned
	selStart, selEnd = selStart-pinned, selEnd-pinned
	// The page opens at the top and scrolls only when the selected row would leave the view. A task
	// below the first screen at opening hands the cursor to NOTES, so the cursor is always in view.
	if m.goalFresh {
		m.goalFresh = false
		if !m.inNotes() && m.goalNoteCount() > 0 && selEnd > room-2 {
			m.goalOnNotes = true
			return m.viewGoal(p, w, bh)
		}
	}
	start := min(max(m.goalStart, 0), max(len(body)-room, 0))
	if selStart < start {
		start = selStart
	}
	end := start + room
	if end >= len(body) {
		m.goalStart = start
		return append(slices.Clone(head), body[start:]...)
	}
	end--
	if selEnd > end {
		start += selEnd - end
		end = selEnd
	}
	m.goalStart = start
	return append(append(slices.Clone(head), body[start:end]...), tuiMore(p, len(body)-end))
}
