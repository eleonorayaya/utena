package main

import (
	"strconv"
	"strings"
	"unicode/utf8"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/eleonorayaya/utena/internal/api"
)

type noteEditMode int

const (
	noteEditOff noteEditMode = iota
	// noteEditPick waits for the digit of the note to change.
	noteEditPick
	noteEditText
	noteEditConfirm
	noteEditSending
	// noteEditEditor waits for $VISUAL or $EDITOR to return.
	noteEditEditor
)

// tuiNoteEdit is the state of editing or removing one note of the open Item.
type tuiNoteEdit struct {
	mode   noteEditMode
	remove bool
	// add appends a new note instead of changing note n.
	add  bool
	n    int
	text string
	err  string
}

type tuiNoteMsg struct {
	id  string
	err error
}

// noteEditMax is the highest note number the keys reach: one digit. The CLI reaches any.
const noteEditMax = 9

// noteTarget is the item whose notes the open page edits: the Goal page's goal or the open Item.
func (m *tuiModel) noteTarget() *tuiItem {
	if m.screen == screenGoal {
		return &m.goalItem
	}
	return &m.item
}

func (m *tuiModel) noteEditing() bool {
	return (m.screen == screenItem || m.screen == screenGoal) && m.noteTarget().ne.mode != noteEditOff
}

func (m *tuiModel) noteLines() []string { return api.NoteLines(tuiSafeLines(m.noteTarget().notes)) }

// editorSet is true when notes are written in $VISUAL or $EDITOR, not in a one-line prompt.
func (m *tuiModel) editorSet() bool { return m.opts.editor != "" && m.src.edit != nil }

func (m *tuiModel) noteCount() int { return len(m.noteLines()) }

// noteEditStart is e or x on the Item: pick the note by its digit, then the same path as the Goal page.
func (m *tuiModel) noteEditStart(k tea.KeyPressMsg) (tea.Cmd, bool) {
	if !m.itemWalks() {
		return nil, false
	}
	remove := key.Matches(k, m.keys.removeNote)
	if !remove && !key.Matches(k, m.keys.editNote) {
		return nil, false
	}
	n := min(m.noteCount(), noteEditMax)
	if n == 0 {
		m.notice = "this item has no notes"
		return nil, true
	}
	m.item.ne = tuiNoteEdit{mode: noteEditPick, remove: remove}
	if n == 1 {
		return m.noteEditPicked(1), true
	}
	return nil, true
}

// noteAddStart is n on the Goal page: a new note, written in the editor or, with none set, one line.
func (m *tuiModel) noteAddStart() tea.Cmd {
	m.goalItem.ne = tuiNoteEdit{add: true, mode: noteEditText}
	if m.editorSet() {
		m.goalItem.ne.mode = noteEditEditor
		return m.src.edit(m.ctx, m.opts.editor, "")
	}
	return nil
}

// noteEditSelected is e or x on the Goal page's selected note n (1-based).
func (m *tuiModel) noteEditSelected(n int, remove bool) tea.Cmd {
	m.goalItem.ne = tuiNoteEdit{remove: remove}
	return m.noteEditPicked(n)
}

// noteEditPicked is the one path for changing note n: remove asks first, an edit opens the editor on
// that note only, or a one-line prompt when no editor is set.
func (m *tuiModel) noteEditPicked(n int) tea.Cmd {
	ne := &m.noteTarget().ne
	ne.n = n
	if ne.remove {
		ne.mode = noteEditConfirm
		return nil
	}
	if m.editorSet() {
		ne.mode = noteEditEditor
		return m.src.edit(m.ctx, m.opts.editor, m.noteLines()[n-1])
	}
	ne.mode, ne.text = noteEditText, m.noteLines()[n-1]
	return nil
}

// noteEditorReply takes what the editor saved when a note waits for it; false when none does.
func (m *tuiModel) noteEditorReply(msg tuiEditMsg) (tea.Cmd, bool) {
	if !m.noteEditing() || m.noteTarget().ne.mode != noteEditEditor {
		return nil, false
	}
	ne := &m.noteTarget().ne
	text := tuiCleanText(strings.TrimSpace(strings.ReplaceAll(strings.ToValidUTF8(msg.text, ""), "\r\n", "\n")))
	if !ne.add {
		text = strings.TrimSpace(noteOneLine(text))
	}
	switch {
	case msg.err != nil:
		m.notice = "The editor failed: " + tuiSafeText(msg.err.Error())
	case text == "":
		m.notice = "The editor left nothing: no note saved"
	case !ne.add && text == m.noteLines()[ne.n-1]:
		m.notice = "No change"
	default:
		ne.text = text
		return m.sendNoteEdit(), true
	}
	*ne = tuiNoteEdit{}
	return nil, true
}

func (m *tuiModel) noteEditKey(k tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	ne := &m.noteTarget().ne
	ne.err = ""
	if k.String() == "ctrl+c" {
		return m, tea.Quit
	}
	switch ne.mode {
	case noteEditPick:
		switch {
		case k.String() == "esc":
			*ne = tuiNoteEdit{}
		case len(k.Text) == 1 && k.Text >= "1" && int(k.Text[0]-'0') <= min(m.noteCount(), noteEditMax):
			return m, m.noteEditPicked(int(k.Text[0] - '0'))
		}
	case noteEditText:
		switch {
		case key.Matches(k, m.keys.confirm):
			ne.text = strings.TrimSpace(ne.text)
			if ne.text == "" {
				ne.err = "Write a line first"
				return m, nil
			}
			return m, m.sendNoteEdit()
		case k.String() == "esc":
			*ne = tuiNoteEdit{}
		case k.String() == "backspace":
			_, n := utf8.DecodeLastRuneInString(ne.text)
			ne.text = ne.text[:len(ne.text)-n]
		case k.Text != "":
			ne.text += noteOneLine(k.Text)
		}
	case noteEditConfirm:
		switch {
		case key.Matches(k, m.keys.yes):
			return m, m.sendNoteEdit()
		case k.String() == "esc":
			*ne = tuiNoteEdit{}
		}
	}
	return m, nil
}

// noteOneLine is s cleaned for a note: a note is one line.
func noteOneLine(s string) string {
	return strings.ReplaceAll(tuiSafeLines(s), "\n", " ")
}

func (m *tuiModel) sendNoteEdit() tea.Cmd {
	ne := &m.noteTarget().ne
	ne.mode = noteEditSending
	src, ctx, id, n, add := m.src, m.ctx, m.noteTarget().wait.id, ne.n, ne.add
	var text *string
	if !ne.remove {
		t := ne.text
		text = &t
	}
	return func() tea.Msg {
		if add {
			return tuiNoteMsg{id: id, err: src.addNote(ctx, id, *text)}
		}
		return tuiNoteMsg{id: id, err: src.changeNote(ctx, id, n, text)}
	}
}

func (m *tuiModel) noteEditReply(msg tuiNoteMsg) tea.Cmd {
	if m.screen != screenItem && m.screen != screenGoal {
		return nil
	}
	it := m.noteTarget()
	ne := &it.ne
	if msg.id != it.wait.id || ne.mode != noteEditSending {
		return nil
	}
	if msg.err != nil {
		ne.mode, ne.err = noteEditText, "Not saved: "+tuiSafeText(msg.err.Error())
		if ne.remove {
			ne.mode = noteEditConfirm
		}
		return nil
	}
	*ne = tuiNoteEdit{}
	return m.showCmd(it.wait)
}

// noteEditLine is the hints line while a note is picked, typed or confirmed.
func (m *tuiModel) noteEditLine(p palette) string {
	ne := m.noteTarget().ne
	verb := "edit"
	if ne.remove {
		verb = "remove"
	}
	if ne.add {
		verb = "add"
	}
	pre := " " + p.fg(p.accent).Render("✎ "+verb+" note: ")
	var body, post string
	switch ne.mode {
	case noteEditPick:
		body, post = "", "which one? 1-"+strconv.Itoa(min(m.noteCount(), noteEditMax))+"  esc cancel"
	case noteEditText:
		body, post = ne.text, "▏  ⏎ save  esc cancel"
	case noteEditConfirm:
		body, post = "", "remove note "+strconv.Itoa(ne.n)+"?  y remove  esc cancel"
	case noteEditSending:
		body, post = "", "saving…"
	case noteEditEditor:
		body, post = "", "in the editor…"
	}
	if ne.err != "" {
		post += "  " + ne.err
	}
	body = strings.ReplaceAll(body, "\n", "↵")
	if avail := m.w - ansi.StringWidth(pre) - ansi.StringWidth(post) - 1; ansi.StringWidth(body) > avail {
		body = ansi.TruncateLeft(body, ansi.StringWidth(body)-max(avail-1, 0), "…")
	}
	return ansi.Truncate(pre+body+p.fg(p.muted).Render(post), m.w, "")
}

// noteEditHints is the Item's e and x, shown when it has notes.
func (m *tuiModel) noteEditHints(hint func(key.Binding) [2]string) [][2]string {
	if m.noteCount() == 0 {
		return nil
	}
	return [][2]string{hint(m.keys.editNote), hint(m.keys.removeNote)}
}
