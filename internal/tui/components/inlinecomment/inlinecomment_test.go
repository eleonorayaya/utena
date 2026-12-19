package inlinecomment_test

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"

	"github.com/eleonorayaya/utena/internal/tui/components/inlinecomment"
	"github.com/eleonorayaya/utena/internal/tui/tuitest"
)

var (
	enter      = tea.KeyPressMsg{Code: tea.KeyEnter}
	shiftEnter = tea.KeyPressMsg{Code: tea.KeyEnter, Mod: tea.ModShift}
	esc        = tea.KeyPressMsg{Code: tea.KeyEscape}
)

func newModel(initial string) *inlinecomment.Model {
	return inlinecomment.New(tuitest.PlainTheme(), 20, initial)
}

func typeIn(m *inlinecomment.Model, s string) {
	for _, c := range s {
		m.Update(tuitest.Key(c))
	}
}

func text(m *inlinecomment.Model) string { return ansi.Strip(strings.Join(m.Lines(), "\n")) }

func TestTheBoxIsBorderedAndExactlyAsWideAsAsked(t *testing.T) {
	m := newModel("hello")
	rows := strings.Split(text(m), "\n")
	assert.Greater(t, len(rows), 2)
	for _, r := range rows[:len(rows)-1] {
		assert.Equal(t, 20, ansi.StringWidth(r), r)
	}
	assert.True(t, strings.HasPrefix(rows[0], "╭"))
	assert.True(t, strings.HasPrefix(rows[len(rows)-2], "╰"), "the caption is under the box")
	assert.Contains(t, rows[1], "hello")
	m.SetWidth(30)
	assert.Equal(t, 30, ansi.StringWidth(strings.Split(text(m), "\n")[0]))
}

func TestEnterSavesTheTypedText(t *testing.T) {
	m := newModel("")
	typeIn(m, "  why  ")
	m.Update(enter)
	assert.Equal(t, inlinecomment.Saved, m.State())
	assert.Equal(t, "why", m.Body())
}

func TestShiftEnterAndAltEnterStartANewLine(t *testing.T) {
	m := newModel("")
	typeIn(m, "a")
	m.Update(shiftEnter)
	typeIn(m, "b")
	m.Update(tea.KeyPressMsg{Code: tea.KeyEnter, Mod: tea.ModAlt})
	typeIn(m, "c")
	assert.Equal(t, inlinecomment.Editing, m.State())
	m.Update(enter)
	assert.Equal(t, "a\nb\nc", m.Body())
}

func TestEscCancels(t *testing.T) {
	m := newModel("keep")
	m.Update(esc)
	assert.Equal(t, inlinecomment.Cancelled, m.State())
}

func TestAnEmptyCommentIsRefusedUntilThereIsText(t *testing.T) {
	m := newModel("  ")
	m.Update(enter)
	assert.Equal(t, inlinecomment.Editing, m.State())
	assert.Contains(t, text(m), "the comment is empty")
	typeIn(m, "x")
	assert.NotContains(t, text(m), "the comment is empty")
	m.Update(enter)
	assert.Equal(t, inlinecomment.Saved, m.State())
}

func TestTheBoxGrowsWithTheTextUpToALimit(t *testing.T) {
	m := newModel("")
	before := len(m.Lines())
	for range 20 {
		m.Update(shiftEnter)
	}
	after := len(m.Lines())
	assert.Greater(t, after, before)
	assert.LessOrEqual(t, after, 11, "eight rows of text, the box edges and the caption")
}

func TestTheCaptionNamesTheLabelAndTheKeys(t *testing.T) {
	m := inlinecomment.New(tuitest.PlainTheme(), 50, "")
	rows := strings.Split(text(m), "\n")
	assert.Equal(t, "enter comment · esc cancel", strings.TrimSpace(rows[len(rows)-1]))
	m.SetLabel("lines 8-9")
	rows = strings.Split(text(m), "\n")
	assert.Equal(t, "lines 8-9 · enter comment · esc cancel", strings.TrimSpace(rows[len(rows)-1]))
	for _, r := range rows {
		assert.LessOrEqual(t, ansi.StringWidth(r), 50, r)
	}
}

func TestOnAPhoneTheCaptionNamesBForCancelWhileTheCommentIsEmpty(t *testing.T) {
	m := inlinecomment.New(tuitest.PlainTheme(), 50, "")
	m.SetPhone(true)
	m.SetLabel("line 8")
	last := func() string {
		rows := strings.Split(text(m), "\n")
		return strings.TrimSpace(rows[len(rows)-1])
	}
	assert.Equal(t, "line 8 · enter comment · b cancel", last())
	typeIn(m, "x")
	assert.Equal(t, "line 8 · enter comment", last())
	m.Update(tea.KeyPressMsg{Code: tea.KeyBackspace})
	assert.Equal(t, "line 8 · enter comment · b cancel", last())
}

func TestTheCaptionStaysAboveARefusal(t *testing.T) {
	m := inlinecomment.New(tuitest.PlainTheme(), 50, "")
	m.Update(enter)
	rows := strings.Split(text(m), "\n")
	assert.Contains(t, rows[len(rows)-2], "esc cancel")
	assert.Contains(t, rows[len(rows)-1], "the comment is empty")
}

func TestKeysNameSaveNewlineAndCancel(t *testing.T) {
	var helps []string
	for _, k := range newModel("").Keys() {
		helps = append(helps, k.Help().Key+" "+k.Help().Desc)
	}
	assert.Equal(t, []string{"enter save", "shift+enter newline", "esc cancel"}, helps)
}
