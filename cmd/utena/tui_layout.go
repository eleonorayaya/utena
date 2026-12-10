package main

import (
	"image/color"
	"slices"
	"strconv"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

func tuiPad(s string, w int) string {
	if n := ansi.StringWidth(s); n < w {
		return s + strings.Repeat(" ", w-n)
	}
	return ansi.Truncate(s, w, "")
}

func tuiFit(s string, w int) string {
	return tuiPad(ansi.Truncate(s, max(w, 0), "…"), max(w, 0))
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

func tuiWrapWords(s string, w int) []string {
	w = max(w, 4)
	var lines []string
	cur := ""
	for _, word := range strings.Fields(s) {
		for ansi.StringWidth(word) > w {
			if cur != "" {
				lines, cur = append(lines, cur), ""
			}
			lines = append(lines, ansi.Truncate(word, w, ""))
			word = ansi.TruncateLeft(word, w, "")
		}
		switch {
		case cur == "":
			cur = word
		case ansi.StringWidth(cur)+1+ansi.StringWidth(word) <= w:
			cur += " " + word
		default:
			lines, cur = append(lines, cur), word
		}
	}
	if cur != "" {
		lines = append(lines, cur)
	}
	return lines
}

func tuiIndent(lines []string) []string {
	out := make([]string, len(lines))
	for i, l := range lines {
		out[i] = "  " + l
	}
	return out
}

func tuiRuled(p palette, title string, w int) string {
	t := p.fg(p.muted).Render(title) + " "
	n := max(w-ansi.StringWidth(title)-1, 0)
	return t + p.fg(p.faint).Render(strings.Repeat("─", n))
}

func tuiMore(p palette, n int) string {
	return p.fg(p.muted).Render("  +" + strconv.Itoa(n) + " more")
}

type tuiSeg struct {
	text string
	fg   color.Color
	bold bool
}

func tuiLine(p palette, sel bool, w int, right string, parts ...tuiSeg) string {
	style := func(fg color.Color, bold bool) lipgloss.Style {
		s := lipgloss.NewStyle()
		if p.plain {
			return s
		}
		if sel && fg == nil && bold {
			fg = p.accent
		}
		s = s.Bold(bold || sel)
		if fg != nil {
			s = s.Foreground(fg)
		}
		return s
	}
	var b strings.Builder
	avail := w - ansi.StringWidth(right)
	if right != "" {
		avail--
	}
	used := 0
	for _, part := range parts {
		if used >= avail {
			break
		}
		t := ansi.Truncate(part.text, avail-used, "…")
		b.WriteString(style(part.fg, part.bold).Render(t))
		used += ansi.StringWidth(t)
	}
	if gap := avail - used; gap > 0 {
		b.WriteString(style(nil, false).Render(strings.Repeat(" ", gap)))
	}
	if right != "" {
		b.WriteString(style(nil, false).Render(" "))
	}
	b.WriteString(right)
	return b.String()
}

func tuiBox(p palette, title, info string, lines []string, w, h int, titleColor color.Color) []string {
	w, h = max(w, 6), max(h, 2)
	st := p.fg(p.border)
	t := ""
	if title != "" {
		t = " " + ansi.Truncate(title, w-6, "…") + " "
	}
	top := st.Render("╭─") + p.boldFg(titleColor).Render(t) + st.Render(strings.Repeat("─", max(w-3-ansi.StringWidth(t), 0))+"╮")
	out := []string{ansi.Truncate(top, w, "")}
	for k := 0; k < h-2; k++ {
		l := ""
		if k < len(lines) {
			l = lines[k]
		}
		out = append(out, st.Render("│")+" "+tuiPad(ansi.Truncate(l, w-4, "…"), w-4)+" "+st.Render("│"))
	}
	in := ""
	if info != "" {
		in = " " + info + " "
	}
	iw := ansi.StringWidth(in)
	if iw > w-4 {
		in, iw = "", 0
	}
	bottom := st.Render("╰" + strings.Repeat("─", max(w-3-iw, 0)))
	if iw > 0 {
		bottom += p.fg(p.muted).Render(in) + st.Render("─")
	} else {
		bottom = st.Render("╰" + strings.Repeat("─", w-2))
	}
	bottom += st.Render("╯")
	return append(out, ansi.Truncate(bottom, w, ""))
}

func tuiHints(p palette, w int, pairs [][2]string) string {
	hs := make([]string, 0, len(pairs))
	for _, kv := range pairs {
		h := p.fg(p.accent).Render(kv[0])
		if kv[1] != "" {
			h += " " + p.fg(p.muted).Render(kv[1])
		}
		hs = append(hs, h)
	}
	return ansi.Truncate(" "+strings.Join(hs, p.fg(p.faint).Render(" • ")), w, "")
}

// tuiFooterTries is the footer, widest first, for every page. lead is always
// shown, then sel: the keys of what is selected or open (never dropped, only
// shortened to selShort when the width calls for it). Only the general tiers,
// longest first, give way; the last one should hold ? help.
// The first rich general tiers hold esc back: they are tried with both forms of
// sel before esc back goes, so a long sel is shortened rather than lose it.
func tuiFooterTries(lead, sel, selShort [][2]string, general [][][2]string, rich int) [][][2]string {
	var tries [][][2]string
	for _, part := range [][][][2]string{general[:rich], general[rich:]} {
		for _, s := range [][][2]string{sel, selShort} {
			for _, g := range part {
				tries = append(tries, slices.Concat(lead, s, g))
			}
		}
	}
	return tries
}

func tuiHintsWidth(pairs [][2]string) int {
	n := 1
	for i, kv := range pairs {
		n += ansi.StringWidth(kv[0])
		if kv[1] != "" {
			n += 1 + ansi.StringWidth(kv[1])
		}
		if i > 0 {
			n += 3
		}
	}
	return n
}
