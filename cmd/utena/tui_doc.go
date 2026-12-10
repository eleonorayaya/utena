package main

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/eleonorayaya/utena/internal/api"
)

const (
	tuiSideStep  = 8
	tuiNoteQuote = 60
)

type tuiMatch struct{ line, col, w int }

// tuiGutter is the cells left of every doc line: the cursor, the note mark and a space.
const tuiGutter = 3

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
	// c is the cursor line; with visual set, the lines from anchor to c are the range.
	c      int
	visual bool
	anchor int
	// chord is the first key of ]n or [n while its second is awaited.
	chord string
	// edit is the note the editor is writing now.
	edit *tuiNote
	// extra is the rows of note text under each line, h the rows and tw the columns the text has.
	extra map[int]int
	h, tw int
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

func (d *tuiDoc) rows(i int) int { return 1 + d.extra[i] }

// span is how many doc lines fit whole in the screen from line y, note text under them included.
func (d *tuiDoc) span(y int) int {
	n, rows := 0, 0
	for i := y; i < len(d.lines); i++ {
		r := d.rows(i)
		if rows+r > d.h && n > 0 {
			break
		}
		rows += r
		n++
	}
	return max(n, 1)
}

// lastTop is the first line of the last full screen.
func (d *tuiDoc) lastTop() int {
	rows, y := 0, len(d.lines)
	for y > 0 && rows+d.rows(y-1) <= d.h {
		rows += d.rows(y - 1)
		y--
	}
	return y
}

// forward is the line n rows below line y, at least one line on.
func (d *tuiDoc) forward(y, n int) int {
	rows, i := 0, y
	for i < len(d.lines) && rows+d.rows(i) <= n {
		rows += d.rows(i)
		i++
	}
	return max(i, y+1)
}

// backward is the line n rows above line y, at least one line up.
func (d *tuiDoc) backward(y, n int) int {
	rows, i := 0, y
	for i > 0 && rows+d.rows(i-1) <= n {
		rows += d.rows(i - 1)
		i--
	}
	return min(i, y-1)
}

func (d *tuiDoc) clamp() {
	d.y = max(0, min(d.y, d.lastTop()))
	d.c = max(0, min(d.c, len(d.lines)-1))
	d.x = max(0, min(d.x, d.longest-d.tw))
}

// follow scrolls so the cursor line shows.
func (d *tuiDoc) follow() {
	d.clamp()
	if d.c < d.y {
		d.y = d.c
	}
	for d.y < d.c && d.c >= d.y+d.span(d.y) {
		d.y++
	}
	d.clamp()
}

// onScreen moves the cursor to the nearest line the screen shows.
func (d *tuiDoc) onScreen() {
	d.clamp()
	d.c = max(d.y, min(d.c, d.y+d.span(d.y)-1))
}

func (d *tuiDoc) search(query string) {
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
		if mt.line >= d.c {
			d.cur = i
			break
		}
	}
	d.reveal()
}

func (d *tuiDoc) step(by int) {
	if len(d.matches) == 0 {
		return
	}
	d.cur = (d.cur + by + len(d.matches)) % len(d.matches)
	d.reveal()
}

// reveal puts the cursor on the current match and scrolls to it.
func (d *tuiDoc) reveal() {
	if len(d.matches) == 0 {
		return
	}
	mt := d.matches[d.cur]
	d.c = mt.line
	d.clamp()
	if mt.line < d.y || mt.line >= d.y+d.span(d.y) {
		d.y = d.backward(mt.line, d.h/2)
		if mt.line == 0 {
			d.y = 0
		}
	}
	if mt.col < d.x || mt.col+mt.w > d.x+d.tw {
		d.x = mt.col - d.tw/3
	}
	d.follow()
}

func (m *tuiModel) docHeight() int {
	return max(m.bodyHeight(m.palette()), 1)
}

// docTextW is the columns the doc text has: the screen less the gutter.
func (m *tuiModel) docTextW() int { return max(m.w-tuiGutter, 1) }

// layoutDoc tells the open doc the screen it is shown on and the rows its notes take.
func (m *tuiModel) layoutDoc() {
	d := &m.doc
	d.h, d.tw = m.docHeight(), m.docTextW()
	d.extra = map[int]int{}
	p := m.palette()
	for line, notes := range m.noteMap() {
		for _, n := range notes {
			d.extra[line] += len(m.noteRows(p, n))
		}
	}
}

func (m *tuiModel) readDocCmd(path string, art *api.Artifact, reload bool) tea.Cmd {
	m.docGen++
	if !reload {
		m.docFrom = m.screen
	}
	src, ctx, gen, w, p, dark := m.src, m.ctx, m.docGen, m.docTextW(), m.palette(), m.isDark()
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
	if m.screen != screenDoc || m.docTextW() == m.doc.width && m.isDark() == m.doc.dark {
		return nil
	}
	m.docGen++
	gen, w, p, dark, path, md, art := m.docGen, m.docTextW(), m.palette(), m.isDark(), m.doc.path, m.doc.md, m.doc.art
	return func() tea.Msg {
		lines, err := renderFor(md, w, p, art)
		return tuiDocMsg{gen: gen, path: path, art: art, md: md, lines: lines, width: w, dark: dark, err: err, reload: true, again: true}
	}
}

func (m *tuiModel) docReply(msg tuiDocMsg) tea.Cmd {
	wantScreen := m.docFrom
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
	if !msg.reload {
		m.screen = screenDoc
		m.doc = tuiDoc{path: msg.path, art: msg.art}
	}
	d := &m.doc
	oldTotal := len(d.lines)
	cursorQuote, cursor := m.noteQuote(d.c), d.c
	d.set(msg.md, msg.lines, msg.width, msg.dark)
	m.relocateNotes(oldTotal)
	if oldTotal > 0 && len(d.lines) > 0 {
		// The cursor stays on the same text; a blank line keeps its place in the doc.
		d.c = m.relocateLine(cursor, cursorQuote, oldTotal)
		d.anchor = max(0, min(d.anchor*len(d.lines)/oldTotal, len(d.lines)-1))
		if msg.again {
			d.y = d.y * len(d.lines) / oldTotal
		}
	}
	m.layoutDoc()
	if d.query != "" {
		d.search(d.query)
	}
	d.follow()
	return m.rerenderCmd()
}

func (m *tuiModel) leaveDoc() tea.Cmd {
	m.doc = tuiDoc{}
	m.docGen++
	if m.docFrom == screenGoal {
		m.screen = screenGoal
		return m.fetch()
	}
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
	m.layoutDoc()
	h := d.h
	chord := d.chord
	d.chord = ""
	if chord != "" && k.String() == "n" {
		m.jumpNote(chord == "]")
		return m, nil
	}
	switch {
	case key.Matches(k, m.keys.back):
		if d.query != "" {
			d.search("")
			return m, nil
		}
		if d.visual {
			d.visual = false
			return m, nil
		}
		return m, m.leaveDoc()
	case k.String() == "]" || k.String() == "[":
		d.chord = k.String()
	case key.Matches(k, m.keys.up):
		d.c--
		d.follow()
	case key.Matches(k, m.keys.down):
		d.c++
		d.follow()
	case key.Matches(k, m.keys.docPageUp):
		d.y = d.backward(d.y, h)
		d.onScreen()
	case key.Matches(k, m.keys.docPageDn):
		d.y = d.forward(d.y, h)
		d.onScreen()
	case key.Matches(k, m.keys.docHalfUp):
		d.y = d.backward(d.y, max(h/2, 1))
		d.onScreen()
	case key.Matches(k, m.keys.docHalfDn):
		d.y = d.forward(d.y, max(h/2, 1))
		d.onScreen()
	case key.Matches(k, m.keys.docTop):
		d.y, d.c = 0, 0
	case key.Matches(k, m.keys.docBottom):
		d.y, d.c = len(d.lines), len(d.lines)-1
	case key.Matches(k, m.keys.left):
		d.x -= tuiSideStep
	case key.Matches(k, m.keys.right):
		d.x += tuiSideStep
	case key.Matches(k, m.keys.visual):
		d.visual, d.anchor = !d.visual, d.c
	case key.Matches(k, m.keys.note):
		d.clamp()
		return m, m.noteStart()
	case key.Matches(k, m.keys.filter):
		d.typing = true
	case key.Matches(k, m.keys.next):
		d.step(1)
	case key.Matches(k, m.keys.prev):
		d.step(-1)
	case key.Matches(k, m.keys.refresh):
		return m, m.readDocCmd(d.path, d.art, true)
	}
	d.clamp()
	return m, nil
}

func (m *tuiModel) docTypeKey(k tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	d := &m.doc
	m.layoutDoc()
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
	d.search(q)
	return m, nil
}

func (m *tuiModel) docLines(p palette, w, h int) []string {
	d := &m.doc
	m.layoutDoc()
	tw := d.tw
	out := make([]string, 0, h)
	byLine := map[int][]lipgloss.Range{}
	end := d.y + d.span(d.y)
	if !p.plain && len(d.matches) > 0 {
		hl := lipgloss.NewStyle().Underline(true).Foreground(p.wait)
		cur := lipgloss.NewStyle().Bold(true).Background(p.wait).Foreground(p.onAccent)
		for i, mt := range d.matches {
			if mt.line < d.y || mt.line >= end {
				continue
			}
			st := hl
			if i == d.cur {
				st = cur
			}
			byLine[mt.line] = append(byLine[mt.line], lipgloss.NewRange(mt.col, mt.col+mt.w, st))
		}
	}
	starts := m.noteMap()
	covered := map[int]bool{}
	for _, n := range m.docNotes() {
		for l := n.line + 1; l <= n.end; l++ {
			covered[l] = true
		}
	}
	lo, hi := d.c, d.c
	if d.visual {
		lo, hi = min(d.anchor, d.c), max(d.anchor, d.c)
	}
	accent := p.fg(p.accent)
	for i := d.y; i < min(end, len(d.lines)); i++ {
		l := d.lines[i]
		on := i == d.c || d.visual && i >= lo && i <= hi
		if rs := byLine[i]; rs != nil {
			l = lipgloss.StyleRanges(l, rs...)
		} else if on && !p.plain {
			l = accent.Bold(true).Render(ansi.Strip(l))
		}
		l = ansi.Cut(l, d.x, d.x+tw)
		cursor, mark := " ", " "
		if on {
			cursor = "›"
		}
		switch {
		case len(starts[i]) > 0:
			mark = "✎"
		case covered[i]:
			mark = "│"
		}
		out = append(out, accent.Render(cursor+mark)+" "+l)
		for _, n := range starts[i] {
			out = append(out, m.noteRows(p, n)...)
		}
	}
	return out
}

// docRange is "43-63 of 480": the doc lines on the screen and all of them.
func (m *tuiModel) docRange() string {
	d := &m.doc
	m.layoutDoc()
	total := len(d.lines)
	out := fmt.Sprintf("%d-%d of %d", min(d.y+1, total), min(d.y+d.span(d.y), total), total)
	if d.longest > d.tw {
		out += fmt.Sprintf(" · columns %d-%d of %d", d.x+1, min(d.x+d.tw, d.longest), d.longest)
	}
	return out
}

func (m *tuiModel) viewDoc(p palette, w, bh int) []string {
	return m.docLines(p, w, max(bh, 1))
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
	back := hint(m.keys.back)
	if n := len(m.docNotes()); n > 0 {
		back[1] = fmt.Sprintf("back (%s kept)", tuiNoteCount(n, ""))
	}
	tail := [][2]string{back, hint(m.keys.help), hint(m.keys.quit)}
	line, page, half := [2]string{"j/k", "line"}, [2]string{"ctrl-f/b", "page"}, [2]string{"ctrl-d/u", "half"}
	ends, search := [2]string{"g/G", "ends"}, [2]string{"/ n/N", "search"}
	note, notes, rng := [2]string{"m", "note"}, [2]string{"]n [n", "notes"}, [2]string{"V", "range"}
	if m.doc.query != "" {
		return [][][2]string{{line, {"n N", "match"}, {"esc", "clear"}, hint(m.keys.help), hint(m.keys.quit)}}
	}
	sel := [][2]string{line, page, half, ends, search, note, notes}
	// the keys of the open doc are never dropped; they only lose their words
	short := [][2]string{{"j/k", ""}, {"ctrl-f/b", ""}, {"ctrl-d/u", ""}, {"g/G", ""}, {"/ n/N", ""}, {"m", ""}, {"]n [n", ""}}
	general := [][][2]string{slices.Concat([][2]string{rng}, tail), tail, tail[1:], tail[1:2]}
	return tuiFooterTries(nil, sel, short, general, 2)
}

type tuiNote struct {
	doc, name   string
	line, end   int
	quote, end2 string
	text        string
}

// tuiNoteCount is "N notes" (or "N draft notes"), singular for one.
func tuiNoteCount(n int, kind string) string {
	word := "notes"
	if n == 1 {
		word = "note"
	}
	if kind != "" {
		word = kind + " " + word
	}
	return fmt.Sprintf("%d %s", n, word)
}

// docID is what tells the open doc from another: an artifact by item and name, a file by its path.
func (m *tuiModel) docID() string {
	if a := m.doc.art; a != nil {
		return "artifact:" + a.Item + "/" + a.Name
	}
	return "file:" + m.doc.path
}

// docName is the file name the notes of the open doc are grouped under.
func (m *tuiModel) docName() string {
	if a := m.doc.art; a != nil {
		return tuiSafeText(a.Name)
	}
	return tuiSafeText(filepath.Base(m.doc.path))
}

// docNotes is the notes of the open doc.
func (m *tuiModel) docNotes() []tuiNote {
	if m.screen != screenDoc {
		return nil
	}
	id := m.docID()
	var out []tuiNote
	for _, n := range m.notes {
		if n.doc == id {
			out = append(out, n)
		}
	}
	return out
}

// noteMap is the notes of the open doc by the line they start on.
func (m *tuiModel) noteMap() map[int][]tuiNote {
	out := map[int][]tuiNote{}
	for _, n := range m.docNotes() {
		out[n.line] = append(out[n.line], n)
	}
	return out
}

const tuiNoteRowsMax = 3

// noteRows is the note text shown dim under its line: not part of the doc.
func (m *tuiModel) noteRows(p palette, n tuiNote) []string {
	room := max(m.w-tuiGutter-4, 4)
	var rows []string
	for _, l := range strings.Split(n.text, "\n") {
		rows = append(rows, tuiWrap(l, room)...)
	}
	if len(rows) > tuiNoteRowsMax {
		rows = append(rows[:tuiNoteRowsMax-1], ansi.Truncate(rows[tuiNoteRowsMax-1], room-1, "")+"…")
	}
	out := make([]string, len(rows))
	for i, r := range rows {
		lead := "  "
		if i == 0 {
			lead = "✎ "
		}
		out[i] = strings.Repeat(" ", tuiGutter) + p.fg(p.muted).Render(lead+r)
	}
	return out
}

// noteQuote is the cleaned text of doc line i, cut to 60 characters.
func (m *tuiModel) noteQuote(i int) string {
	if i < 0 || i >= len(m.doc.lines) {
		return ""
	}
	r := []rune(strings.TrimSpace(tuiSafeText(ansi.Strip(m.doc.lines[i]))))
	return string(r[:min(len(r), tuiNoteQuote)])
}

// noteStart is m: the editor opens on the quoted line (or the first and last of the range V marked)
// and what is written under it is the note.
func (m *tuiModel) noteStart() tea.Cmd {
	d := &m.doc
	lo, hi := d.c, d.c
	if d.visual {
		lo, hi = min(d.anchor, d.c), max(d.anchor, d.c)
	}
	if !d.visual {
		// A blank line is noted on the next line with text.
		for lo < len(d.lines) && m.noteQuote(lo) == "" {
			lo++
		}
		hi = lo
	}
	for lo <= hi && m.noteQuote(lo) == "" {
		lo++
	}
	for hi >= lo && m.noteQuote(hi) == "" {
		hi--
	}
	if lo > hi {
		m.docErr = "Move to a line with text to note it"
		return nil
	}
	if m.src.edit == nil {
		m.docErr = "No editor to write the note in"
		return nil
	}
	n := tuiNote{doc: m.docID(), name: m.docName(), line: lo, end: hi, quote: m.noteQuote(lo), end2: m.noteQuote(hi)}
	d.edit, d.visual = &n, false
	return m.src.edit(m.ctx, m.editorName(), n.block()+"\n\n")
}

// editorName is $VISUAL, else $EDITOR, else vi.
func (m *tuiModel) editorName() string {
	if m.opts.editor != "" {
		return m.opts.editor
	}
	return "vi"
}

// block is the quoted line, or the first and last of a range, as "> LINE".
func (n tuiNote) block() string {
	out := "> " + n.quote
	if n.end > n.line {
		if n.end-n.line > 1 {
			out += "\n> …"
		}
		out += "\n> " + n.end2
	}
	return out
}

// noteTextOf is what was written in the editor under the quote.
func noteTextOf(saved string) string {
	text := strings.ReplaceAll(strings.ReplaceAll(strings.ToValidUTF8(saved, ""), "\r\n", "\n"), "\r", "\n")
	lines := strings.Split(text, "\n")
	for len(lines) > 0 && (strings.HasPrefix(lines[0], ">") || strings.TrimSpace(lines[0]) == "") {
		lines = lines[1:]
	}
	return tuiCleanText(strings.TrimSpace(strings.Join(lines, "\n")))
}

// docEditReply takes what the editor saved for a note; false when no note waits for it.
func (m *tuiModel) docEditReply(msg tuiEditMsg) bool {
	d := &m.doc
	if m.screen != screenDoc || d.edit == nil {
		return false
	}
	n := *d.edit
	d.edit = nil
	text := noteTextOf(msg.text)
	switch {
	case msg.err != nil:
		m.docErr = "The editor failed: " + tuiSafeText(msg.err.Error())
	case text == "":
		m.docErr = "The editor left nothing: no note saved"
	default:
		n.text = text
		m.notes = append(m.notes, n)
		m.layoutDoc()
	}
	return true
}

// jumpNote is ]n or [n: the cursor goes to the next or previous noted line.
func (m *tuiModel) jumpNote(forward bool) {
	d := &m.doc
	best := -1
	for _, n := range m.docNotes() {
		switch {
		case forward && n.line > d.c && (best < 0 || n.line < best):
			best = n.line
		case !forward && n.line < d.c && n.line > best:
			best = n.line
		}
	}
	if best < 0 {
		m.notice = "no more notes that way"
		return
	}
	d.c = best
	d.follow()
}

// notesText is the answer text the notes make: each doc's notes under its file name, each note as
// "> QUOTED LINE" then its text.
func (m *tuiModel) notesText() string {
	var names []string
	for _, n := range m.notes {
		if !slices.Contains(names, n.name) {
			names = append(names, n.name)
		}
	}
	var groups []string
	for _, name := range names {
		parts := []string{"## " + name}
		for _, n := range m.notes {
			if n.name == name {
				parts = append(parts, n.block()+"\n"+n.text)
			}
		}
		groups = append(groups, strings.Join(parts, "\n\n"))
	}
	return strings.Join(groups, "\n\n")
}

// relocateLine is the line that reads as quote after the doc is rendered again; line when quote is
// blank or nothing matches.
func (m *tuiModel) relocateLine(line int, quote string, oldTotal int) int {
	want := line
	if oldTotal > 0 {
		want = line * len(m.doc.lines) / oldTotal
	}
	want = max(0, min(want, len(m.doc.lines)-1))
	if quote == "" || m.noteQuote(line) == quote {
		if quote == "" {
			return want
		}
		return line
	}
	// A wrapped paragraph starts with a shorter or longer line at another width, so
	// a line also reads as the quote when one is the start of the other.
	best, bestExact := -1, false
	for j := range m.doc.lines {
		q := m.noteQuote(j)
		exact := q == quote
		if q == "" || (!exact && !strings.HasPrefix(quote, q) && !strings.HasPrefix(q, quote)) {
			continue
		}
		if best < 0 || (exact && !bestExact) || (exact == bestExact && abs(j-want) < abs(best-want)) {
			best, bestExact = j, exact
		}
	}
	if best < 0 {
		return want
	}
	return best
}

// relocateNotes keeps each note of the open doc on the line it was written on after the doc is
// rendered again: a note whose line no longer reads as its quote moves to the nearest line that does.
func (m *tuiModel) relocateNotes(oldTotal int) {
	id := m.docID()
	for i := range m.notes {
		n := &m.notes[i]
		if n.doc != id {
			continue
		}
		span := n.end - n.line
		n.line = m.relocateLine(n.line, n.quote, oldTotal)
		n.end = min(n.line+span, len(m.doc.lines)-1)
	}
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}
