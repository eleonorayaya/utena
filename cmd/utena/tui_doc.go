package main

import (
	"fmt"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/eleonorayaya/utena/internal/api"
)

const tuiSideStep = 8

type tuiMatch struct{ line, col, w int }

type tuiDoc struct {
	path    string
	art     *api.Artifact
	md      string
	lines   []string
	width   int
	dark    bool
	longest int
	y, x    int
	query   string
	typing  bool
	plain   []string
	matches []tuiMatch
	cur     int
}

type tuiDocMsg struct {
	gen    int
	path   string
	art    *api.Artifact
	md     string
	lines  []string
	width  int
	dark   bool
	err    error
	reload bool
	again  bool
}

func (d *tuiDoc) set(md string, lines []string, width int, dark bool) {
	d.md, d.lines, d.width, d.dark, d.plain = md, lines, width, dark, nil
	d.longest = 0
	for _, l := range lines {
		d.longest = max(d.longest, ansi.StringWidth(l))
	}
}

func (d *tuiDoc) clamp(h, w int) {
	d.y = max(0, min(d.y, len(d.lines)-h))
	d.x = max(0, min(d.x, d.longest-w))
}

func (d *tuiDoc) search(query string, h, w int) {
	d.query = query
	d.matches, d.cur = nil, 0
	if query == "" {
		return
	}
	if d.plain == nil {
		d.plain = make([]string, len(d.lines))
		for i, l := range d.lines {
			d.plain[i] = strings.ToLower(ansi.Strip(l))
		}
	}
	q := strings.ToLower(query)
	qw := ansi.StringWidth(q)
	for i, l := range d.plain {
		for from := 0; ; {
			at := strings.Index(l[from:], q)
			if at < 0 {
				break
			}
			at += from
			d.matches = append(d.matches, tuiMatch{line: i, col: ansi.StringWidth(l[:at]), w: qw})
			from = at + len(q)
		}
	}
	for i, mt := range d.matches {
		if mt.line >= d.y {
			d.cur = i
			break
		}
	}
	d.reveal(h, w)
}

func (d *tuiDoc) step(by, h, w int) {
	if len(d.matches) == 0 {
		return
	}
	d.cur = (d.cur + by + len(d.matches)) % len(d.matches)
	d.reveal(h, w)
}

func (d *tuiDoc) reveal(h, w int) {
	if len(d.matches) == 0 {
		return
	}
	mt := d.matches[d.cur]
	if mt.line < d.y || mt.line >= d.y+h {
		d.y = mt.line - h/2
	}
	if mt.col < d.x || mt.col+mt.w > d.x+w {
		d.x = mt.col - w/3
	}
	d.clamp(h, w)
}

func (m *tuiModel) docHeight() int {
	return max(m.bodyHeight(m.palette())-1, 1)
}

func (m *tuiModel) openDoc() tea.Cmd {
	if m.item.wait.link == "" || m.item.ans.mode == ansGone {
		return nil
	}
	path, reason := m.docTarget()
	if reason != "" {
		m.docErr = reason
		return nil
	}
	return m.readDocCmd(path, nil, false)
}

func (m *tuiModel) readDocCmd(path string, art *api.Artifact, reload bool) tea.Cmd {
	m.docGen++
	src, ctx, gen, w, p, dark := m.src, m.ctx, m.docGen, m.w, m.palette(), m.isDark()
	return func() tea.Msg {
		var data []byte
		var err error
		if art != nil {
			data, err = src.readArtifact(ctx, *art)
		} else {
			data, err = src.readDoc(ctx, path)
		}
		if err != nil {
			return tuiDocMsg{gen: gen, path: path, art: art, err: err, reload: reload}
		}
		if len(data) > tuiDocLimit {
			return tuiDocMsg{gen: gen, path: path, art: art, err: tuiDocTooLarge{size: int64(len(data))}, reload: reload}
		}
		md := cleanDoc(data)
		lines, err := renderFor(md, w, p, art)
		return tuiDocMsg{gen: gen, path: path, art: art, md: md, lines: lines, width: w, dark: dark, err: err, reload: reload}
	}
}

func (m *tuiModel) rerenderCmd() tea.Cmd {
	if m.screen != screenDoc || m.w == m.doc.width && m.isDark() == m.doc.dark {
		return nil
	}
	m.docGen++
	gen, w, p, dark, path, md, art := m.docGen, m.w, m.palette(), m.isDark(), m.doc.path, m.doc.md, m.doc.art
	return func() tea.Msg {
		lines, err := renderFor(md, w, p, art)
		return tuiDocMsg{gen: gen, path: path, art: art, md: md, lines: lines, width: w, dark: dark, err: err, reload: true, again: true}
	}
}

func (m *tuiModel) docReply(msg tuiDocMsg) tea.Cmd {
	wantScreen := screenItem
	if msg.reload {
		wantScreen = screenDoc
	}
	if msg.gen != m.docGen || m.screen != wantScreen {
		return nil
	}
	if msg.err != nil {
		text := tuiDocFailure(msg.err, msg.path)
		m.docErr = text
		if m.screen == screenItem {
			m.item.docFail = text
		}
		return nil
	}
	m.renders++
	h, w := m.docHeight(), m.w
	if !msg.reload {
		m.screen = screenDoc
		m.doc = tuiDoc{path: msg.path, art: msg.art}
	}
	d := &m.doc
	oldTotal := len(d.lines)
	d.set(msg.md, msg.lines, msg.width, msg.dark)
	if msg.again && oldTotal > 0 {
		d.y = d.y * len(d.lines) / oldTotal
	}
	d.clamp(h, w)
	if d.query != "" {
		d.search(d.query, h, w)
	}
	return m.rerenderCmd()
}

func (m *tuiModel) leaveDoc() tea.Cmd {
	m.doc = tuiDoc{}
	m.docGen++
	m.screen = screenItem
	if check := m.reconcileItem(true); check != nil {
		return tea.Batch(check, m.fetchList())
	}
	if m.screen != screenItem {
		return nil
	}
	return m.fetch()
}

func (m *tuiModel) docKey(k tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	d := &m.doc
	h, w := m.docHeight(), m.w
	switch {
	case key.Matches(k, m.keys.back):
		if d.query != "" {
			d.search("", h, w)
			return m, nil
		}
		return m, m.leaveDoc()
	case key.Matches(k, m.keys.up):
		d.y--
	case key.Matches(k, m.keys.down):
		d.y++
	case key.Matches(k, m.keys.docPageUp):
		d.y -= h
	case key.Matches(k, m.keys.docPageDn):
		d.y += h
	case key.Matches(k, m.keys.top):
		d.y = 0
	case key.Matches(k, m.keys.bottom):
		d.y = len(d.lines)
	case key.Matches(k, m.keys.left):
		d.x -= tuiSideStep
	case key.Matches(k, m.keys.right):
		d.x += tuiSideStep
	case key.Matches(k, m.keys.filter):
		d.typing = true
	case key.Matches(k, m.keys.next):
		d.step(1, h, w)
	case key.Matches(k, m.keys.prev):
		d.step(-1, h, w)
	case key.Matches(k, m.keys.refresh):
		return m, m.readDocCmd(d.path, d.art, true)
	}
	d.clamp(h, w)
	return m, nil
}

func (m *tuiModel) docTypeKey(k tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	d := &m.doc
	q := d.query
	switch {
	case k.String() == "ctrl+c":
		return m, tea.Quit
	case key.Matches(k, m.keys.confirm):
		d.typing = false
		return m, nil
	case k.String() == "esc":
		q, d.typing = "", false
	case k.String() == "backspace":
		if q == "" {
			d.typing = false
		} else {
			_, n := utf8.DecodeLastRuneInString(q)
			q = q[:len(q)-n]
		}
	case k.Text != "":
		q += k.Text
	}
	d.search(q, m.docHeight(), m.w)
	return m, nil
}

func (m *tuiModel) docLines(p palette, w, h int) []string {
	d := &m.doc
	out := make([]string, 0, h)
	byLine := map[int][]lipgloss.Range{}
	if !p.plain && len(d.matches) > 0 {
		hl := lipgloss.NewStyle().Underline(true).Foreground(p.wait)
		cur := lipgloss.NewStyle().Bold(true).Background(p.wait).Foreground(p.onAccent)
		for i, mt := range d.matches {
			if mt.line < d.y || mt.line >= d.y+h {
				continue
			}
			st := hl
			if i == d.cur {
				st = cur
			}
			byLine[mt.line] = append(byLine[mt.line], lipgloss.NewRange(mt.col, mt.col+mt.w, st))
		}
	}
	for i := d.y; i < min(d.y+h, len(d.lines)); i++ {
		l := d.lines[i]
		if rs := byLine[i]; rs != nil {
			l = lipgloss.StyleRanges(l, rs...)
		}
		if d.x > 0 {
			l = ansi.Cut(l, d.x, d.x+w)
		}
		out = append(out, l)
	}
	return out
}

func (m *tuiModel) docRule(p palette, w, h int) string {
	d := &m.doc
	total := len(d.lines)
	first, end := min(d.y+1, total), min(d.y+h, total)
	pct := 100
	if total > 0 {
		pct = (end*100 + total/2) / total
	}
	lines := fmt.Sprintf("lines %d-%d of %d", first, end, total)
	cols := ""
	if d.longest > w {
		cols = fmt.Sprintf(" · columns %d-%d of %d", d.x+1, min(d.x+w, d.longest), d.longest)
	}
	rights := []string{lines + fmt.Sprintf(" · %d%%", pct) + cols, lines + cols}
	for _, left := range []string{d.path, filepath.Base(d.path)} {
		for _, right := range rights {
			if dashes := w - ansi.StringWidth(left) - ansi.StringWidth(right) - 2; dashes >= 3 {
				return p.fg(p.muted).Render(left) + " " + p.fg(p.faint).Render(strings.Repeat("─", dashes)) + " " + p.fg(p.muted).Render(right)
			}
		}
	}
	return ansi.Truncate(p.fg(p.muted).Render(filepath.Base(d.path)+" "+lines+cols), w, "")
}

func (m *tuiModel) viewDoc(p palette, w, bh int) []string {
	h := max(bh-1, 1)
	return append([]string{m.docRule(p, w, h)}, m.docLines(p, w, h)...)
}

func (m *tuiModel) docTarget() (path, reason string) {
	return tuiDocPath(m.item.wait.link, m.opts.home, m.opts.cwd)
}

func (m *tuiModel) docOpenable() bool {
	if m.item.ans.mode == ansGone {
		return false
	}
	_, reason := m.docTarget()
	return reason == ""
}

func (m *tuiModel) searchCount() string {
	d := &m.doc
	if d.query == "" {
		return ""
	}
	if len(d.matches) == 0 {
		return "no match"
	}
	return fmt.Sprintf("%d of %d matches", d.cur+1, len(d.matches))
}

func (m *tuiModel) searchStatus() string {
	return "search: " + m.doc.query + " (" + m.searchCount() + ", esc clears)"
}

func (m *tuiModel) docHints(hint func(key.Binding) [2]string) [][][2]string {
	tail := [][2]string{hint(m.keys.back), hint(m.keys.help), hint(m.keys.quit)}
	scroll, side, page, search := [2]string{"↑↓", "scroll"}, [2]string{"←→", "sideways"}, [2]string{"space", "page"}, [2]string{"/", "search"}
	if m.doc.query != "" {
		return [][][2]string{{scroll, {"n N", "match"}, {"esc", "clear"}, hint(m.keys.help), hint(m.keys.quit)}}
	}
	return [][][2]string{
		append([][2]string{scroll, side, page, search}, tail...),
		append([][2]string{scroll, side, search}, tail...),
		append([][2]string{scroll, search}, tail...),
		tail,
	}
}
