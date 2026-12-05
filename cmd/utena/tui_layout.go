package main

import (
	"image/color"
	"strconv"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

func tuiFit(s string, w int) string {
	s = ansi.Truncate(s, max(w, 0), "…")
	if n := ansi.StringWidth(s); n < w {
		return s + strings.Repeat(" ", w-n)
	}
	return s
}

func tuiWrap(s string, w int) []string {
	var out []string
	for _, para := range strings.Split(s, "\n") {
		if strings.TrimSpace(para) == "" {
			out = append(out, "")
			continue
		}
		out = append(out, strings.Split(ansi.Wrap(para, max(w, 4), ""), "\n")...)
	}
	return out
}

func tuiMore(p palette, n int) string {
	return p.dim("   +" + strconv.Itoa(n) + " more")
}

type tuiSeg struct {
	text string
	fg   color.Color
	bg   color.Color
	bold bool
}

func (s tuiSeg) style(p palette, sel bool) lipgloss.Style {
	st := lipgloss.NewStyle()
	if p.plain {
		return st
	}
	st = st.Bold(s.bold)
	if s.fg != nil {
		st = st.Foreground(s.fg)
	}
	if sel {
		st = st.Background(p.selection)
	} else if s.bg != nil {
		st = st.Background(s.bg)
	}
	return st
}

func tuiLine(p palette, sel bool, w int, right tuiSeg, parts ...tuiSeg) string {
	right.text += " "
	var b strings.Builder
	avail := w - ansi.StringWidth(right.text) - 1
	used := 0
	for _, part := range parts {
		if used >= avail {
			break
		}
		t := ansi.Truncate(part.text, avail-used, "…")
		b.WriteString(part.style(p, sel).Render(t))
		used += ansi.StringWidth(t)
	}
	if gap := w - used - ansi.StringWidth(right.text); gap > 0 {
		b.WriteString(tuiSeg{}.style(p, sel).Render(strings.Repeat(" ", gap)))
	}
	b.WriteString(right.style(p, sel).Render(right.text))
	return b.String()
}

func tuiPill(p palette, kind string) tuiSeg {
	if kind == kindBlocked {
		return tuiSeg{text: " " + kind + " ", fg: p.blocked}
	}
	return tuiSeg{text: " " + kind + " ", fg: p.muted, bg: p.selection}
}

func tuiBox(p palette, title string, rows []string, w int) []string {
	title = ansi.Truncate(title, max(w-6, 1), "…")
	border := p.fg(p.muted)
	out := []string{border.Render("╭─ ") + p.bold().Render(title) + border.Render(" "+strings.Repeat("─", max(w-5-ansi.StringWidth(title), 0))+"╮")}
	for _, r := range rows {
		out = append(out, border.Render("│")+tuiFit(r, w-2)+border.Render("│"))
	}
	return append(out, border.Render("╰"+strings.Repeat("─", w-2)+"╯"))
}

func tuiLabelRow(p palette, label, value string) string {
	return p.dim(tuiFit(label, 10)) + value
}

func tuiWhy(kind string) string {
	switch kind {
	case kindSignOff:
		return "Work waits on your answer and cannot go on without it."
	case kindWait:
		return "Work waits on this and cannot go on until it is closed."
	case kindBlocked:
		return "Tagged blocked: the work stopped and asked."
	}
	return "Tagged as needing a person: the work asked for you."
}

func tuiHints(p palette, w int, pairs []string) string {
	return ansi.Truncate(" "+p.dim(strings.Join(pairs, "  ")), w, "")
}
