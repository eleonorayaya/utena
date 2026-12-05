package main

import (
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
	case m.screen == screenItem:
		body = m.viewItem(p, m.w, bh)
	default:
		body = m.viewNow(p, m.w, bh)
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
	if m.loadErr != "" {
		parts = append(parts, p.fg(p.err).Render(m.loadErr))
	}
	if m.item.showErr != "" && m.screen == screenItem {
		parts = append(parts, p.fg(p.err).Render(m.item.showErr))
	}
	if m.notice != "" {
		parts = append(parts, p.fg(p.wait).Render(m.notice))
	}
	if len(m.list.Items) >= 100 {
		parts = append(parts, p.fg(p.wait).Render("100 items (the server's limit: more may exist)"))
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
	tabs := tab("Now", m.screen == screenNow && !m.help)
	if m.screen == screenItem {
		tabs = tab("Now", false) + p.onBar(p.muted, false).Render("›") + tab("Item", true)
	}
	n := len(m.data.waits)
	count := strconv.Itoa(n) + " wait on you"
	if n == 1 {
		count = "1 waits on you"
	}
	clock := p.onBar(p.muted, false).Render(" " + m.loaded.Format("15:04") + " ")
	right := p.pill(count, pillWait) + clock
	gap := m.w - ansi.StringWidth(left) - ansi.StringWidth(tabs) - ansi.StringWidth(right)
	if gap < 1 {
		right = p.pill(count, pillWait)
		gap = m.w - ansi.StringWidth(left) - ansi.StringWidth(tabs) - ansi.StringWidth(right)
	}
	return ansi.Truncate(left+tabs+p.onBar(p.muted, false).Render(strings.Repeat(" ", max(gap, 0)))+right, m.w, "")
}

func (m *tuiModel) hintsLine(p palette) string {
	hint := func(b key.Binding) [2]string { return [2]string{b.Help().Key, b.Help().Desc} }
	var pairs [][2]string
	switch {
	case m.help:
		pairs = [][2]string{hint(m.keys.back), hint(m.keys.quit)}
	case m.screen == screenItem:
		pairs = [][2]string{{"↑↓", "next"}, hint(m.keys.back), hint(m.keys.refresh), hint(m.keys.help), hint(m.keys.quit)}
	default:
		pairs = [][2]string{{"↑↓", "move"}, hint(m.keys.open), hint(m.keys.refresh), hint(m.keys.help), hint(m.keys.quit)}
	}
	return tuiHints(p, m.w, pairs)
}

func (m *tuiModel) viewHelp(p palette, w, bh int) []string {
	groups := m.keys.nowHelp()
	if m.screen == screenItem {
		groups = m.keys.itemHelp()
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
	blocks := make([][]string, 0, len(m.data.waits))
	for i, wt := range m.data.waits {
		sel := i == m.sel
		mark := "  "
		if sel {
			mark = "▸ "
		}
		right := p.fg(p.muted).Render(waitSince(wt, m.loaded) + " ")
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
				meta += wt.link
			}
			if meta != "" {
				block = append(block, tuiLine(p, false, w, "", tuiSeg{"            ", nil, false}, tuiSeg{meta, p.muted, false}))
			}
		}
		blocks = append(blocks, block)
	}
	return blocks
}

func (m *tuiModel) goalLines(p palette, w int, long bool) []string {
	lines := make([]string, 0, len(m.data.goals))
	for _, g := range m.data.goals {
		count := strconv.Itoa(g.open) + " open"
		if long {
			count = strconv.Itoa(g.open) + " Tasks open"
			if g.open == 1 {
				count = "1 Task open"
			}
		}
		lines = append(lines, tuiLine(p, false, w, p.fg(p.muted).Render(count), tuiSeg{"● " + tuiFit(g.state, 14) + " ", p.goalColor(g.state), false}, tuiSeg{g.item.Title, nil, true}))
	}
	return lines
}

func (m *tuiModel) viewNow(p palette, w, bh int) []string {
	wide := w >= tuiWideWidth
	waits := m.data.waits
	out := []string{tuiRuled(p, "WAITS ON YOU  "+strconv.Itoa(len(waits)), w)}
	per := 1
	if wide {
		per = 2
	}
	if wide {
		goalsH := 3
		if len(m.data.goals) > 0 {
			goalsH = min(len(m.data.goals)+2, max(4, bh/3))
		}
		room := bh - 1 - 1 - goalsH
		if len(waits) == 0 {
			out = append(out, p.fg(p.muted).Render("  Nothing waits on you."))
		} else {
			out = append(out, windowed(p, m.waitBlocks(p, w, true), m.sel, per, room)...)
		}
		out = append(out, "")
		goals := m.goalLines(p, w-4, true)
		if len(goals) == 0 {
			goals = []string{p.fg(p.muted).Render("No Goals in flight.")}
		}
		if len(goals) > goalsH-2 {
			goals = append(goals[:max(goalsH-3, 0)], tuiMore(p, len(goals)-max(goalsH-3, 0)))
		}
		return append(out, tuiBox(p, "Goals in flight", strconv.Itoa(len(m.data.goals)), goals, w, goalsH, p.accentAlt)...)
	}
	avail := bh - 3
	waitRows, goalRows := splitRows(avail, max(len(waits), 1), max(len(m.data.goals), 1), 3)
	if len(waits) == 0 {
		out = append(out, p.fg(p.muted).Render("  Nothing waits on you."))
	} else {
		out = append(out, windowed(p, m.waitBlocks(p, w, false), m.sel, 1, waitRows)...)
	}
	out = append(out, "", tuiRuled(p, "GOALS IN FLIGHT", w))
	goals := m.goalLines(p, w, false)
	switch {
	case len(goals) == 0:
		out = append(out, p.fg(p.muted).Render("  No Goals in flight."))
	case len(goals) > goalRows:
		keep := max(goalRows-1, 0)
		out = append(out, goals[:keep]...)
		out = append(out, tuiMore(p, len(goals)-keep))
	default:
		out = append(out, goals...)
	}
	return out
}
