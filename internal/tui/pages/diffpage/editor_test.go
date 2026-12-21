package diffpage_test

import (
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/tui/common"
	"github.com/eleonorayaya/utena/internal/tui/components/inlinecomment"
	"github.com/eleonorayaya/utena/internal/tui/store/comments"
	"github.com/eleonorayaya/utena/internal/tui/tuitest"
)

func press(f *frame, keys ...string) {
	for _, k := range keys {
		switch k {
		case "enter":
			f.send(tea.KeyPressMsg{Code: tea.KeyEnter})
		default:
			f.send(tea.KeyPressMsg{Code: rune(k[0]), Text: k})
		}
	}
}

func typed(f *frame, s string) {
	for _, r := range s {
		f.send(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
}

func TestCOpensAnInlineEditorUnderTheLineAndEnterSavesAnAdd(t *testing.T) {
	for _, width := range []int{100, 130} {
		f, _ := openThreads(t, width)
		press(f, "j") // sbs: the new side has no old line, so the cursor is on +new line
		if width < 120 {
			press(f, "j")
		}
		press(f, "c")
		i, rows := rowOf(t, f.text(), "╭")
		n, _ := rowOf(t, f.text(), "new line")
		assert.Greater(t, i, n, "the editor is under the line")
		assert.Contains(t, rows[i+1], "│", "a box")
		if width >= 120 {
			assert.Greater(t, strings.Index(rows[i], "╭"), 65, "on the new side the editor is in the right half")
		}
		typed(f, "why")
		press(f, "enter")
		require.NotEmpty(t, f.sent)
		add, ok := f.sent[len(f.sent)-1].(comments.AddMsg)
		require.True(t, ok, "%T", f.sent[len(f.sent)-1])
		assert.Equal(t, "why", add.Body)
		assert.Equal(t, 7, add.From)
		assert.Equal(t, 7, add.To)
		assert.Equal(t, 2, add.Version)
		assert.Equal(t, "diff-utena", add.Name)
		assert.NotContains(t, f.text(), "╭", "the editor is gone")
	}
}

func TestFocusedIsTrueOnlyWhileTheCommentEditorIsOpen(t *testing.T) {
	f, _ := openThreads(t, 100)
	assert.False(t, f.page.Focused())
	press(f, "c")
	assert.True(t, f.page.Focused())
	f.send(tea.KeyPressMsg{Code: tea.KeyEscape})
	assert.False(t, f.page.Focused())
}

func TestVMarksARangeOnOneSideForC(t *testing.T) {
	f, _ := openThreads(t, 130)
	press(f, "j", "v", "j") // the new side: +new line, tail
	assert.Equal(t, 2, strings.Count(f.text(), "▸"), "both lines of the range carry the mark")
	press(f, "c")
	typed(f, "range")
	press(f, "enter")
	add := f.sent[len(f.sent)-1].(comments.AddMsg)
	assert.Equal(t, 7, add.From)
	assert.Equal(t, 8, add.To)
}

func TestEscCancelsTheEditor(t *testing.T) {
	f, _ := openThreads(t, 100)
	n := len(f.sent)
	press(f, "c")
	f.send(tea.KeyPressMsg{Code: tea.KeyEscape})
	assert.NotContains(t, f.text(), "╭")
	assert.Len(t, f.sent, n)
	assert.Equal(t, inlinecomment.Editing, inlinecomment.Editing)
}

func TestOnAPhoneEnterOnAnEmptyCommentCancelsTheEditor(t *testing.T) {
	f, _ := openThreads(t, 46)
	n := len(f.sent)
	press(f, "c")
	require.Contains(t, f.text(), "╭")
	press(f, "enter")
	assert.NotContains(t, f.text(), "╭", "a phone has no esc, so enter on an empty comment closes the editor")
	assert.NotContains(t, f.text(), "the comment is empty")
	assert.Len(t, f.sent, n)

	g, _ := openThreads(t, 100)
	press(g, "c", "enter")
	assert.Contains(t, g.text(), "the comment is empty", "off a phone enter on an empty comment is refused")
}

func TestEEditsTheDraftAtTheCursor(t *testing.T) {
	f, _ := openThreads(t, 100)
	press(f, "j", "j", "j") // tail, which has the draft
	press(f, "e")
	assert.Contains(t, f.text(), "needs a test", "the editor holds the draft's text")
	i, rows := rowOf(t, f.text(), "╭")
	assert.NotContains(t, rows[i-1], "draft · not sent")
	typed(f, "!")
	press(f, "enter")
	ed, ok := f.sent[len(f.sent)-1].(comments.EditMsg)
	require.True(t, ok, "%T", f.sent[len(f.sent)-1])
	assert.Equal(t, 3, ed.Number)
	assert.Equal(t, "needs a test!", ed.Body)
}

func TestEOnALineWithNoDraftDoesNothing(t *testing.T) {
	f, _ := openThreads(t, 100)
	press(f, "e")
	assert.NotContains(t, f.text(), "╭")
}

func bar(f *frame) string {
	var s []string
	for _, b := range f.page.Keys().ShortHelp() {
		s = append(s, b.Help().Key+" "+b.Help().Desc)
	}
	return strings.Join(s, " | ")
}

func TestRShowsTheSendDialogAndTheKeyBarCountsDrafts(t *testing.T) {
	f, _ := openThreads(t, 100)
	assert.Contains(t, bar(f), "R send review (1)")
	press(f, "R")
	require.NotEmpty(t, f.sent)
	show, ok := f.sent[len(f.sent)-1].(common.ShowMsg)
	require.True(t, ok, "%T", f.sent[len(f.sent)-1])
	view := ansi.Strip(show.Overlay.View(tuitest.PlainTheme()))
	assert.Contains(t, view, "Send review on t1")
	assert.Contains(t, view, "a.go:3 needs a test", "the reason starts with the draft as file:line and text")
}

func TestTheDraftsClearAfterTheReviewIsSentAndStayWhenItFails(t *testing.T) {
	f, fc := openThreads(t, 100)
	fc.Fail = errors.New("boom")
	var cmd tea.Cmd
	*f.c, cmd = f.c.Send("t1", "", false)
	sent := cmd().(comments.Sent)
	require.Error(t, sent.Err)
	*f.c, cmd = f.c.Update(sent)
	f.run(cmd)
	assert.Contains(t, bar(f), "send review (1)", "a failed send keeps the drafts")

	fc.Fail = nil
	*f.c, cmd = f.c.Send("t1", "", false)
	sent = cmd().(comments.Sent)
	require.NoError(t, sent.Err)
	*f.c, cmd = f.c.Update(sent)
	f.run(cmd)
	assert.NotContains(t, bar(f), "send review")
	assert.NotContains(t, f.text(), "draft · not sent")
}
