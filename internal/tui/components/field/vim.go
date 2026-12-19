package field

import (
	"slices"
	"strings"
	"unicode"

	tea "charm.land/bubbletea/v2"
)

// buffer is the editor under a vim layer: its text and the cursor in it.
type buffer interface {
	text() string
	cursor() (row, col int)
	put(text string, row, col int) // replaces the text and puts the cursor at row, col
	moveRow(down bool)             // moves the cursor one displayed (wrapped) row down or up, keeping its column
}

// snapshot is the text and the cursor in it, for undo.
type snapshot struct {
	text string
	pos  int
}

// vim is a small normal and insert mode over a buffer. It works on the text as one run of runes and a position
// in it, so a motion or an edit is the same in a one-line field and a multi-line one. In insert mode every key
// but esc goes to the editor. In normal mode a printable key is a command and is not passed on; any other key
// (an arrow, say) still reaches the editor.
//
// It has i a I A o O, h l 0 $ w b e W B E gg G (and j k in a multi-line field), x dd D cw ciw yy p P and u, and
// visual mode (v, V: a motion extends the selection; d x c y act on it, esc leaves). The one unnamed register
// takes what dd, yy, x and a visual d x c y remove or copy. It has no counts, named registers, other operators or
// repeat: each is more than a small layer.
type vim struct {
	buf     buffer
	multi   bool
	normal  bool
	pending string     // the operator keys typed so far: "d", "c", "ci", "y" or "g"
	visual  rune       // 'v' or 'V' while a selection is open, else 0; it starts at anchor and ends at the cursor
	anchor  int        // the offset where the selection started
	reg     *Register  // the unnamed register; a form shares one among its fields
	undo    []snapshot // the text before each change, latest last
	base    *snapshot  // the text when the current insert began; pushed on esc if the insert changed it
}

// Register is the unnamed register: what the last dd, yy, x or visual d x c y took. A form gives one to all its
// fields (Share), so a yank in one field pastes in another; a field alone has its own.
type Register struct {
	text  []rune
	lines bool // whether text is whole lines
}

// newVim starts in insert mode.
func newVim(buf buffer, multi bool) *vim {
	v := &vim{buf: buf, multi: multi, reg: &Register{}}
	v.base = v.snap()
	return v
}

// label is the mode as shown next to the field.
func (v *vim) label() string {
	switch v.visual {
	case 'v':
		return "VISUAL"
	case 'V':
		return "V-LINE"
	}
	if v.normal {
		return "NORMAL"
	}
	return "INSERT"
}

// leaveVisual closes a selection, as a field that loses focus does.
func (v *vim) leaveVisual() { v.visual, v.pending = 0, "" }

// setNormal puts the field in normal or insert mode.
func (v *vim) setNormal(on bool) {
	v.leaveVisual()
	if on && !v.normal {
		v.normal = true
		v.clamp()
		return
	}
	v.normal = on
}

func (v *vim) snap() *snapshot {
	r, pos := v.load()
	return &snapshot{string(r), pos}
}

// load is the text and the cursor as an offset into it.
func (v *vim) load() ([]rune, int) {
	r := []rune(v.buf.text())
	row, col := v.buf.cursor()
	pos := 0
	for ; row > 0 && pos < len(r); pos++ {
		if r[pos] == '\n' {
			row--
		}
	}
	return r, min(pos+col, len(r))
}

// store puts r and pos in the buffer.
func (v *vim) store(r []rune, pos int) {
	pos = max(min(pos, len(r)), 0)
	row, col := 0, 0
	for _, c := range r[:pos] {
		if c == '\n' {
			row, col = row+1, 0
		} else {
			col++
		}
	}
	v.buf.put(string(r), row, col)
}

// clamp keeps the cursor on a character, as normal mode does: not past the end of its line unless the line is empty.
func (v *vim) clamp() {
	r, pos := v.load()
	v.store(r, onChar(r, pos))
}

func onChar(r []rune, pos int) int {
	if pos > 0 && (pos >= len(r) || r[pos] == '\n') && r[pos-1] != '\n' {
		return pos - 1
	}
	return pos
}

// update handles msg and says whether it did; the editor gets what it does not handle.
func (v *vim) update(msg tea.Msg) bool {
	k, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return false
	}
	if !v.normal {
		if k.String() != "esc" {
			return false
		}
		v.leaveInsert()
		return true
	}
	switch {
	case k.String() == "esc" && v.visual != 0:
		v.visual, v.pending = 0, ""
	case k.Text != "":
		v.command(k.Text)
	case k.String() == "backspace":
		v.command("h")
	default:
		return false
	}
	return true
}

func (v *vim) leaveInsert() {
	if v.base != nil {
		if cur := v.snap(); cur.text != v.base.text {
			v.undo = append(v.undo, *v.base)
		}
		v.base = nil
	}
	v.normal = true
	r, pos := v.load()
	if pos > 0 && r[pos-1] != '\n' {
		pos--
	}
	v.store(r, onChar(r, pos))
}

// insert leaves normal mode at pos. A command that has saved the text already passes keep.
func (v *vim) insert(r []rune, pos int, saved bool) {
	v.normal = false
	if !saved {
		v.base = v.snap()
	}
	v.store(r, pos)
}

// save keeps the text for undo, before a change.
func (v *vim) save() { v.undo = append(v.undo, *v.snap()) }

// idle is whether the field is in normal mode with no selection open: the form takes esc and j k then, and leaves
// them to the field in insert and in visual mode.
func (v *vim) idle() bool { return v.normal && v.visual == 0 }

func (v *vim) command(s string) {
	r, pos := v.load()
	pending := v.pending
	v.pending = ""
	if v.visual != 0 {
		v.selecting(pending+s, r, pos)
		return
	}
	switch pending + s {
	case "dd", "yy":
		start, end := lineBounds(r, pos)
		v.setReg(r[start:end], true)
		if pending == "d" {
			v.save()
			v.store(deleteRange(r, start, end, true))
		}
	case "cw":
		v.save()
		v.change(r, pos, pos)
	case "ciw":
		v.save()
		v.change(r, wordStart(r, pos), pos)
	case "gg":
		v.store(r, 0)
	case "d", "c", "ci", "g", "y":
		v.pending = pending + s
	}
	if pending != "" || v.motion(s, r, pos) {
		return
	}
	start, end := lineBounds(r, pos)
	switch s {
	case "i":
		v.insert(r, pos, false)
	case "a":
		v.insert(r, min(pos+1, end), false)
	case "I":
		v.insert(r, start, false)
	case "A":
		v.insert(r, end, false)
	case "o", "O":
		if !v.multi {
			return
		}
		v.save()
		at := end
		if s == "O" {
			at = start
		}
		r = append(r[:at], append([]rune{'\n'}, r[at:]...)...)
		v.insert(r, at+btoi(s == "o"), true)
	case "x":
		if pos < end {
			v.save()
			v.setReg(r[pos:pos+1], false)
			v.store(append(r[:pos], r[pos+1:]...), onChar(r[:len(r)-1], pos))
		}
	case "D":
		if pos < end {
			v.save()
			v.store(append(r[:pos], r[end:]...), onChar(append(r[:pos:pos], r[end:]...), pos))
		}
	case "p", "P":
		v.paste(r, pos, s == "p")
	case "v", "V":
		v.visual, v.anchor = rune(s[0]), pos
	case "u":
		v.restore()
	}
}

// motion moves the cursor for the motion key s and says whether s is one; normal and visual mode share it.
func (v *vim) motion(s string, r []rune, pos int) bool {
	start, end := lineBounds(r, pos)
	switch s {
	case "h":
		v.store(r, max(pos-1, start))
	case "l":
		v.store(r, onChar(r, min(pos+1, end)))
	case "0":
		v.store(r, start)
	case "$":
		v.store(r, onChar(r, end))
	case "w", "W":
		v.store(r, onChar(r, nextWord(r, pos, classOf(s))))
	case "e", "E":
		v.store(r, wordEnd(r, pos, classOf(s)))
	case "b", "B":
		v.store(r, prevWord(r, pos, classOf(s)))
	case "G":
		last, _ := lineBounds(r, len(r))
		v.store(r, last)
	case "j", "k":
		if v.multi {
			v.buf.moveRow(s == "j")
			v.clamp()
		}
	default:
		return false
	}
	return true
}

// setReg puts a copy of text in the register.
func (v *vim) setReg(text []rune, lines bool) { *v.reg = Register{slices.Clone(text), lines} }

// paste puts the register after (p) or before (P) the cursor, or below or above its line when the register is
// lines. A one-line field has no lines to paste: it pastes them as text.
func (v *vim) paste(r []rune, pos int, after bool) {
	if len(v.reg.text) == 0 && !v.reg.lines {
		return
	}
	start, end := lineBounds(r, pos)
	lines := v.reg.lines && v.multi
	at, ins, cur := pos, v.reg.text, 0
	switch {
	case lines && after:
		at, ins, cur = end, slices.Concat([]rune{'\n'}, ins), 1
	case lines:
		at, ins = start, slices.Concat(ins, []rune{'\n'})
	case after && pos < end:
		at = pos + 1
	}
	if !lines {
		cur = max(len(ins)-1, 0)
	}
	v.save()
	v.store(slices.Concat(r[:at], ins, r[at:]), at+cur)
}

// selecting is a key in visual mode: a motion moves the cursor end of the selection; d x c y act on it.
func (v *vim) selecting(s string, r []rune, pos int) {
	lo, hi := v.span(r, pos)
	lines := v.visual == 'V'
	switch s {
	case "g":
		v.pending = "g"
	case "gg":
		v.store(r, 0)
	case "v", "V":
		v.visual = rune(s[0]) * rune(btoi(v.visual != rune(s[0])))
	case "y":
		v.setReg(r[lo:hi], lines)
		v.visual = 0
		v.store(r, onChar(r, lo))
	case "d", "x", "c":
		v.setReg(r[lo:hi], lines)
		v.visual = 0
		v.save()
		if s == "c" {
			v.insert(slices.Concat(r[:lo], r[hi:]), lo, true)
			return
		}
		nr, at := deleteRange(r, lo, hi, lines)
		v.store(nr, onChar(nr, at))
	default:
		v.motion(s, r, pos)
	}
}

// span is the selection as offsets lo up to hi (not including hi): the characters from the anchor to the cursor,
// both ends in, or the whole lines they are on.
func (v *vim) span(r []rune, pos int) (lo, hi int) {
	lo, hi = min(v.anchor, pos), max(v.anchor, pos)
	if v.visual == 'V' {
		lo, _ = lineBounds(r, lo)
		_, hi = lineBounds(r, hi)
		return lo, hi
	}
	return min(lo, len(r)), min(hi+1, len(r))
}

// change deletes from from up to the end of the run of like characters at pos, and starts inserting there.
func (v *vim) change(r []rune, from, pos int) {
	end := pos
	if pos < len(r) && r[pos] != '\n' {
		end = runEnd(r, pos)
	}
	v.insert(append(r[:from:from], r[end:]...), from, true)
}

// restore goes back to the last text that differs from this one.
func (v *vim) restore() {
	cur := v.snap()
	for len(v.undo) > 0 {
		last := v.undo[len(v.undo)-1]
		v.undo = v.undo[:len(v.undo)-1]
		if last.text != cur.text {
			r := []rune(last.text)
			v.store(r, onChar(r, last.pos))
			return
		}
	}
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}

// lineBounds is the offset where pos's line starts and the offset of the newline that ends it (or the text's end).
func lineBounds(r []rune, pos int) (start, end int) {
	start, end = pos, pos
	for start > 0 && r[start-1] != '\n' {
		start--
	}
	for end < len(r) && r[end] != '\n' {
		end++
	}
	return start, end
}

// deleteRange removes r from lo up to hi and returns the rest with the cursor offset. For lines (lo and hi are the
// bounds of whole lines) it takes one newline with them, and puts the cursor at the start of the line that is left there.
func deleteRange(r []rune, lo, hi int, lines bool) ([]rune, int) {
	if !lines {
		return slices.Concat(r[:lo], r[hi:]), lo
	}
	if hi < len(r) {
		return slices.Concat(r[:lo], r[hi+1:]), lo
	}
	if lo == 0 {
		return nil, 0
	}
	r = r[:lo-1]
	prev, _ := lineBounds(r, len(r))
	return r, prev
}

// class is 0 for a space or newline, 1 for a letter, digit or underscore, 2 for any other character.
func class(c rune) int {
	switch {
	case unicode.IsSpace(c):
		return 0
	case unicode.IsLetter(c) || unicode.IsDigit(c) || c == '_':
		return 1
	}
	return 2
}

// classOf is the class function a motion uses: a lower-case key is a word, an upper-case key a WORD, where
// anything that is not a space is one class.
func classOf(key string) func(rune) int {
	if key == strings.ToUpper(key) {
		return func(c rune) int { return min(class(c), 1) }
	}
	return class
}

// runEnd is the offset after the run of characters of pos's class that starts at pos, within a line.
func runEnd(r []rune, pos int) int {
	end := pos
	for end < len(r) && r[end] != '\n' && class(r[end]) == class(r[pos]) {
		end++
	}
	return end
}

func wordStart(r []rune, pos int) int {
	if pos >= len(r) {
		return pos
	}
	for pos > 0 && r[pos-1] != '\n' && class(r[pos-1]) == class(r[pos]) {
		pos--
	}
	return pos
}

func nextWord(r []rune, pos int, class func(rune) int) int {
	i := pos
	if i < len(r) && class(r[i]) != 0 {
		for i < len(r) && class(r[i]) == class(r[pos]) {
			i++
		}
	}
	for i < len(r) && class(r[i]) == 0 {
		i++
	}
	return i
}

func wordEnd(r []rune, pos int, class func(rune) int) int {
	i := pos + 1
	for i < len(r) && class(r[i]) == 0 {
		i++
	}
	if i >= len(r) {
		return max(len(r)-1, 0)
	}
	for i+1 < len(r) && class(r[i+1]) == class(r[i]) {
		i++
	}
	return i
}

func prevWord(r []rune, pos int, class func(rune) int) int {
	i := pos - 1
	for i >= 0 && class(r[i]) == 0 {
		i--
	}
	if i < 0 {
		return 0
	}
	for i > 0 && class(r[i-1]) == class(r[i]) {
		i--
	}
	return i
}
