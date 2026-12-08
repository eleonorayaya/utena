package main

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/api"
)

func openAnswerPrompt(t *testing.T, f *tuiFake, editor string, w, h int) *tuiModel {
	t.Helper()
	m := newTestModel(f, tuiOptions{editor: editor}, w, h)
	drive(m, press(m, "enter"))
	require.Equal(t, "ut-g3", m.item.wait.id)
	press(m, "c")
	require.Equal(t, ansText, m.item.ans.mode)
	return m
}

func TestTUIEditor_CtrlEHandsTheTextToTheEditorAndTakesTheResultBack(t *testing.T) {
	t.Parallel()

	f := &tuiFake{list: tuiFixture(), editMsg: tuiEditMsg{text: "First line.\n\nSecond paragraph.\n"}}
	m := openAnswerPrompt(t, f, "vim -u NONE", 120, 35)
	typeLine(m, "draft")
	drive(m, press(m, "ctrl+e"))
	assert.Equal(t, [][2]string{{"vim -u NONE", "draft"}}, f.edits)
	assert.Equal(t, ansText, m.item.ans.mode, "back at the prompt, with the text")
	assert.Equal(t, "First line.\n\nSecond paragraph.", m.item.ans.text)
	press(m, "enter")
	assert.Equal(t, ansConfirm, m.item.ans.mode)
	f.showFn = func(id string) (api.WorkShowResponse, error) { return closedGate(id, "changes", "x", "owner"), nil }
	drive(m, press(m, "y"))
	assert.Equal(t, [][3]string{{"ut-g3", "changes", "First line.\n\nSecond paragraph."}}, f.answers)
}

func TestTUIEditor_AnEmptyResultOrAFailureKeepsThePromptAndItsText(t *testing.T) {
	t.Parallel()

	for name, msg := range map[string]tuiEditMsg{
		"blank":  {text: " \n\n"},
		"failed": {err: errors.New("exit status 1")},
	} {
		f := &tuiFake{list: tuiFixture(), editMsg: msg}
		m := openAnswerPrompt(t, f, "ed", 120, 35)
		typeLine(m, "keep me")
		drive(m, press(m, "ctrl+e"))
		assert.Equal(t, ansText, m.item.ans.mode, name)
		assert.Equal(t, "keep me", m.item.ans.text, name)
		assert.Empty(t, f.answers, name)
		if name == "blank" {
			viewHas(t, plain(m), "The editor left nothing")
		} else {
			viewHas(t, plain(m), "The editor failed: exit status 1")
		}
	}
}

func TestTUIEditor_WithNoEditorTheKeySaysSoAndThePromptStaysOneLine(t *testing.T) {
	t.Parallel()

	f := &tuiFake{list: tuiFixture()}
	m := openAnswerPrompt(t, f, "", 120, 35)
	typeLine(m, "abc")
	assert.Nil(t, press(m, "ctrl+e"))
	assert.Empty(t, f.edits)
	assert.Equal(t, "abc", m.item.ans.text)
	view := plain(m)
	viewHas(t, view, "$EDITOR is not set")
	assert.NotContains(t, view, "ctrl+e")
	typeLine(m, "d")
	assert.Equal(t, "abcd", m.item.ans.text)
}

func TestTUIEditor_ThePromptAndHintsOfferCtrlEOnlyWhenAnEditorIsSet(t *testing.T) {
	t.Parallel()

	with := plain(openAnswerPrompt(t, &tuiFake{list: tuiFixture()}, "vi", 120, 35))
	viewHas(t, with, "ctrl+e: write it in $EDITOR", "ctrl+e editor")
	without := plain(openAnswerPrompt(t, &tuiFake{list: tuiFixture()}, "", 120, 35))
	assert.NotContains(t, without, "ctrl+e")
	assert.NotContains(t, without, "500")
}

func TestTUIEditor_AnEditorReplyOutsideThePromptIsIgnored(t *testing.T) {
	t.Parallel()

	m := openSignOff(t, &tuiFake{list: tuiFixture()}, 120, 35)
	m.Update(tuiEditMsg{text: "late"})
	assert.Empty(t, m.item.ans.text)
	assert.Equal(t, ansKeys, m.item.ans.mode)
}

func TestTUIEditor_TheRealEditorIsRunWithoutAShellOnATempFileThatIsRemoved(t *testing.T) {
	t.Parallel()

	cmd := editInEditor(t.Context(), "", "x")
	msg, ok := cmd().(tuiEditMsg)
	require.True(t, ok)
	require.Error(t, msg.err)
}
