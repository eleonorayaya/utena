package main

import (
	"slices"
	"strconv"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

const (
	tuiTextWidth = 76
	tuiWideWidth = 100
)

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
	bh := m.bodyHeight(status)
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

func (m *tuiModel) bodyHeight(status string) int {
	if status != "" {
		return m.h - 3
	}
	return m.h - 2
}

func (m *tuiModel) tooSmall() string {
	return "Needs at least " + strconv.Itoa(tuiMinWidth) + "×" + strconv.Itoa(tuiMinHeight) +
		" (this is " + strconv.Itoa(m.w) + "×" + strconv.Itoa(m.h) + ").\nq quits"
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
	name := "Now"
	if m.screen == screenItem {
		name = "Item"
	}
	return " " + p.fg(p.accent).Render("utena") + "  " + p.dim(name)
}

func (m *tuiModel) hintsLine(p palette) string {
	hint := func(b key.Binding) string { return b.Help().Key + " " + b.Help().Desc }
	var pairs []string
	switch {
	case m.help:
		pairs = []string{hint(m.keys.back), hint(m.keys.quit)}
	case m.screen == screenItem:
		pairs = []string{hint(m.keys.back), hint(m.keys.refresh), hint(m.keys.help), hint(m.keys.quit)}
	default:
		pairs = []string{hint(m.keys.open), hint(m.keys.refresh), hint(m.keys.help), hint(m.keys.quit)}
	}
	return tuiHints(p, m.w, pairs)
}

func (m *tuiModel) viewHelp(p palette, w, bh int) []string {
	groups := m.keys.nowHelp()
	if m.screen == screenItem {
		groups = m.keys.itemHelp()
	}
	out := []string{"", " Keys"}
	for gi, group := range groups {
		if gi > 0 {
			out = append(out, "")
		}
		for _, b := range group {
			out = append(out, "   "+tuiFit(b.Help().Key, 8)+" "+p.dim(b.Help().Desc))
		}
	}
	out = append(out, "", p.dim("   A linked file is shown as text; reading it here is not built yet."))
	if m.opts.warning != "" {
		out = append(out, "")
		for _, l := range tuiWrap(m.opts.warning, w-4) {
			out = append(out, "   "+p.fg(p.wait).Render(l))
		}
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

func windowed(p palette, groups [][]string, sel, room int) []string {
	if room < 1 {
		return nil
	}
	total := 0
	for _, g := range groups {
		total += len(g)
	}
	if total <= room {
		return slices.Concat(groups...)
	}
	if room < 2 {
		return groups[min(sel, len(groups)-1)][:1]
	}
	show := room - 1
	start := 0
	for used := 0; ; start++ {
		used = 0
		for _, g := range groups[start : sel+1] {
			used += len(g)
		}
		if used <= show || start == sel {
			break
		}
	}
	var out []string
	end := start
	for end < len(groups) && len(out)+len(groups[end]) <= show {
		out = append(out, groups[end]...)
		end++
	}
	return append(out, tuiMore(p, len(groups)-(end-start)))
}

func (m *tuiModel) waitRows(p palette, w int) [][]string {
	rows := make([][]string, 0, len(m.data.waits))
	for i, wt := range m.data.waits {
		sel := i == m.sel
		mark := "  "
		if sel {
			mark = "▸ "
		}
		ageSeg := tuiSeg{text: strings.TrimPrefix(waitSince(wt, m.loaded), "waiting "), fg: p.muted}
		kindSeg := tuiSeg{text: tuiFit(wt.kind, 10), fg: p.muted}
		if wt.kind == kindBlocked {
			ageSeg.fg = p.blocked
			kindSeg.fg = p.blocked
		}
		row := []string{tuiLine(p, sel, w, ageSeg, tuiSeg{text: " "}, tuiSeg{text: mark, fg: p.accent, bold: true}, kindSeg, tuiSeg{text: wt.title, bold: sel})}
		if w >= tuiWideWidth {
			if sub := strings.Join(slices.DeleteFunc([]string{wt.goal.Title, wt.link}, func(s string) bool { return s == "" }), " · "); sub != "" {
				row = append(row, "             "+p.dim(sub))
			}
		}
		rows = append(rows, row)
	}
	return rows
}

func (m *tuiModel) goalRows(p palette, w int) [][]string {
	rows := make([][]string, 0, len(m.data.goals))
	for _, g := range m.data.goals {
		state := tuiSeg{text: g.state, fg: p.muted}
		if g.state == goalBlocked {
			state.fg = p.blocked
		}
		rows = append(rows, []string{tuiLine(p, false, w, state, tuiSeg{text: "   "}, tuiSeg{text: g.item.Title})})
	}
	return rows
}

func lineCount(groups [][]string) int {
	n := 0
	for _, g := range groups {
		n += len(g)
	}
	return n
}

func (m *tuiModel) viewNow(p palette, w, bh int) []string {
	waits, goals := m.waitRows(p, w), m.goalRows(p, w)
	waitRoom, goalRoom := splitRows(bh-5, max(lineCount(waits), 1), max(lineCount(goals), 1), 3)
	out := []string{"", tuiRuled(p, "Waits on you  "+strconv.Itoa(len(waits)), w)}
	if len(waits) == 0 {
		out = append(out, p.dim("   Nothing waits on you."))
	} else {
		out = append(out, windowed(p, waits, m.sel, waitRoom)...)
	}
	out = append(out, "", tuiRuled(p, "In flight  "+strconv.Itoa(len(goals)), w))
	if len(goals) == 0 {
		return append(out, p.dim("   Nothing in flight."))
	}
	return append(out, windowed(p, goals, 0, goalRoom)...)
}
