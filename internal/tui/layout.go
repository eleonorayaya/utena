package tui

import (
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

const (
	maxColumn = 100
	minColumn = 20
	// chromeLines are the header, the blank line under it, the blank line above the key bar and the key bar.
	chromeLines = 4
)

// ColumnWidth is the width of the one reading column: min(100, width-8), never wider than the screen.
func ColumnWidth(width int) int {
	c := min(maxColumn, width-8)
	if c < minColumn {
		c = min(width, minColumn)
	}
	return max(c, 0)
}

// BodyHeight is the lines left for a page under the header and above the key bar.
func BodyHeight(height int) int { return max(height-chromeLines, 0) }

func fit(s string, w int) string {
	if ansi.StringWidth(s) <= w {
		return s
	}
	return ansi.Truncate(s, w, "…")
}

// spread puts left and right at the two ends of a line w wide; the left truncates first.
func spread(left, right string, w int) string {
	if right == "" {
		return fit(left, w)
	}
	rw := ansi.StringWidth(right)
	if rw >= w {
		return fit(right, w)
	}
	left = fit(left, w-rw-1)
	gap := w - ansi.StringWidth(left) - rw
	return left + strings.Repeat(" ", max(gap, 0)) + right
}

// center indents every line of block so a column of width col sits in the middle of width.
func center(block string, col, width int) string {
	pad := strings.Repeat(" ", max((width-col)/2, 0))
	lines := strings.Split(block, "\n")
	for i, l := range lines {
		if l != "" {
			lines[i] = pad + fit(l, col)
		}
	}
	return strings.Join(lines, "\n")
}

// fitHeight cuts or pads block to exactly h lines.
func fitHeight(block string, h int) string {
	lines := strings.Split(block, "\n")
	if len(lines) > h {
		lines = lines[:h]
	}
	for len(lines) < h {
		lines = append(lines, "")
	}
	return strings.Join(lines, "\n")
}

func (m *Model) header(col int) string {
	t := m.theme
	left := t.Bold(RoleTextStrong).Render(m.page().Title())
	right := ""
	if m.need > 0 {
		right = t.Fg(RoleNeeds).Render("◆") + t.Fg(RoleTextSecondary).Render(" "+plural(m.need)+" need you")
	}
	if len(m.pages) == 1 && m.unseenNews() {
		hint := t.Fg(RoleNew).Render("✦") + t.Fg(RoleTextMuted).Render(" what’s new")
		if right != "" {
			right += "   "
		}
		right += hint
	}
	return spread(left, right, col)
}

func plural(n int) string {
	return itoa(n)
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for ; n > 0; n /= 10 {
		b = append([]byte{byte('0' + n%10)}, b...)
	}
	return string(b)
}

func (m *Model) keyBar(col int) string {
	t := m.theme
	var parts []string
	for _, k := range m.page().Keys() {
		parts = append(parts, renderKey(t, k))
	}
	if len(m.pages) == 1 && m.unseenNews() && len(parts) < 4 {
		parts = append(parts, renderKey(t, Key{"W", "what’s new"}))
	}
	parts = append(parts, renderKey(t, Key{"?", "more"}))
	if m.news {
		parts = []string{renderKey(t, Key{"esc", "close"}), renderKey(t, Key{"q", "quit"})}
	} else if m.overlay {
		parts = []string{renderKey(t, Key{"?", "close"}), renderKey(t, Key{"q", "quit"})}
	}
	return fit(strings.Join(parts, "   "), col)
}

func renderKey(t *Theme, k Key) string {
	return t.Fg(RoleText).Render(k.Key) + " " + t.Fg(RoleTextMuted).Render(k.Label)
}

// globalKeys are the keys of the frame, on every page.
var globalKeys = []Key{
	{"?", "show or hide all keys"},
	{"W", "what’s new"},
	{"q", "quit"},
	{"ctrl+c", "quit"},
}

func (m *Model) helpBody(col int) string {
	t := m.theme
	var b strings.Builder
	section := func(title string, keys []Key) {
		if len(keys) == 0 {
			return
		}
		b.WriteString(t.Bold(RoleTextStrong).Render(title) + "\n\n")
		for _, k := range keys {
			b.WriteString("  " + t.Fg(RoleText).Render(padRight(k.Key, 8)) + t.Fg(RoleTextSecondary).Render(k.Label) + "\n")
		}
		b.WriteString("\n")
	}
	p := m.page()
	section("Keys", append(append([]Key{}, p.Keys()...), p.MoreKeys()...))
	section("Everywhere", globalKeys)
	if m.warning != "" {
		b.WriteString(t.Fg(RoleSentBack).Render("!") + " " + t.Fg(RoleTextSecondary).Render(m.warning) + "\n")
	}
	return strings.TrimRight(b.String(), "\n")
}

func padRight(s string, w int) string {
	if n := w - lipgloss.Width(s); n > 0 {
		return s + strings.Repeat(" ", n)
	}
	return s + " "
}
