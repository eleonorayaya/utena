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
)

// tuiNoteEdit is the state of editing or removing one note of the open Item.
type tuiNoteEdit struct {
	mode   noteEditMode
	remove bool
	n      int
	text   string
	err    string
}

type tuiNoteMsg struct {
	id  string
	err error
}

// noteEditMax is the highest note number the keys reach: one digit. The CLI reaches any.
const noteEditMax = 9

func (m *tuiModel) noteEditing() bool {
	return m.screen == screenItem && m.item.ne.mode != noteEditOff
}

func (m *tuiModel) noteLines() []string { return api.NoteLines(tuiSafeLines(m.item.notes)) }

func (m *tuiModel) noteCount() int { return len(m.noteLines()) }

func (m *tuiModel) noteEditStart(k tea.KeyPressMsg) bool {
	if !m.itemWalks() {
		return false
	}
	remove := key.Matches(k, m.keys.removeNote)
	if !remove && !key.Matches(k, m.keys.editNote) {
		return false
	}
	n := min(m.noteCount(), noteEditMax)
	if n == 0 {
		m.notice = "this item has no notes"
		return true
	}
	m.item.ne = tuiNoteEdit{mode: noteEditPick, remove: remove}
	if n == 1 {
		m.noteEditPicked(1)
	}
	return true
}

func (m *tuiModel) noteEditPicked(n int) {
	ne := &m.item.ne
	ne.n = n
	if ne.remove {
		ne.mode = noteEditConfirm
		return
	}
	ne.mode, ne.text = noteEditText, m.noteLines()[n-1]
}

func (m *tuiModel) noteEditKey(k tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	ne := &m.item.ne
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
			m.noteEditPicked(int(k.Text[0] - '0'))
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
	ne := &m.item.ne
	ne.mode = noteEditSending
	src, ctx, id, n := m.src, m.ctx, m.item.wait.id, ne.n
	var text *string
	if !ne.remove {
		t := ne.text
		text = &t
	}
	return func() tea.Msg {
		return tuiNoteMsg{id: id, err: src.changeNote(ctx, id, n, text)}
	}
}

func (m *tuiModel) noteEditReply(msg tuiNoteMsg) tea.Cmd {
	ne := &m.item.ne
	if m.screen != screenItem || msg.id != m.item.wait.id || ne.mode != noteEditSending {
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
	return m.showCmd(m.item.wait)
}

// noteEditLine is the hints line while a note is picked, typed or confirmed.
func (m *tuiModel) noteEditLine(p palette) string {
	ne := m.item.ne
	verb := "edit"
	if ne.remove {
		verb = "remove"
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

func (m *tuiModel) noteEditHints(hint func(key.Binding) [2]string) [][2]string {
	if m.noteCount() == 0 {
		return nil
	}
	return [][2]string{hint(m.keys.editNote), hint(m.keys.removeNote)}
}
