package main

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/api"
)

func openAnswerPrompt(t *testing.T, f *tuiFake, editor string, w, h int) *tuiModel {
	t.Helper()
	m := newTestModel(f, tuiOptions{editor: editor}, w, h)
	drive(m, press(m, "enter"))
	require.Equal(t, "ut-p3.1", m.item.wait.id)
	press(m, "p")
	require.Equal(t, ansText, m.item.ans.mode, "p pauses with a one-line prompt; a and c open the editor")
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
	assert.Equal(t, [][3]string{{"ut-p3.1", "pause", "First line.\n\nSecond paragraph."}}, f.answers)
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

type editRunner struct {
	cmd tea.Cmd
	msg tuiEditMsg
}

func (r *editRunner) Init() tea.Cmd { return r.cmd }

func (r *editRunner) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if m, ok := msg.(tuiEditMsg); ok {
		r.msg = m
		return r, tea.Quit
	}
	return r, nil
}

func (r *editRunner) View() tea.View { return tea.NewView("") }

func runEditor(t *testing.T, editor, text string) tuiEditMsg {
	t.Helper()
	r := &editRunner{cmd: editInEditor(t.Context(), editor, text)}
	_, err := tea.NewProgram(r, tea.WithInput(nil), tea.WithOutput(io.Discard)).Run()
	require.NoError(t, err)
	return r.msg
}

func TestTUIEditor_EditInEditorGivesTheEditorTheDraftReturnsTheEditedTextAndRemovesTheFile(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	script := filepath.Join(dir, "editor.sh")
	seen := filepath.Join(dir, "seen")
	pathFile := filepath.Join(dir, "path")
	body := "#!/bin/sh\ncp \"$2\" \"" + seen + "\"\nprintf '%s' \"$2\" > \"" + pathFile + "\"\nprintf 'appended\\n' >> \"$2\"\n"
	require.NoError(t, os.WriteFile(script, []byte(body), 0o700))

	msg := runEditor(t, script+" flag", "the draft\n")

	require.NoError(t, msg.err)
	assert.Equal(t, "the draft\nappended\n", msg.text)
	draft, err := os.ReadFile(seen)
	require.NoError(t, err)
	assert.Equal(t, "the draft\n", string(draft))
	path, err := os.ReadFile(pathFile)
	require.NoError(t, err)
	assert.NoFileExists(t, string(path))
}

func TestTUIEditor_EditInEditorRunsNoShellAndRemovesTheFileWhenTheEditorFails(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	script := filepath.Join(dir, "fail.sh")
	pathFile := filepath.Join(dir, "path")
	require.NoError(t, os.WriteFile(script, []byte("#!/bin/sh\nprintf '%s' \"$1\" > \""+pathFile+"\"\nexit 3\n"), 0o700))
	marker := filepath.Join(dir, "shell-ran")

	msg := runEditor(t, script+" ; touch "+marker, "x")

	require.Error(t, msg.err)
	assert.NoFileExists(t, marker)
	path, err := os.ReadFile(pathFile)
	require.NoError(t, err)
	assert.NotEmpty(t, string(path))
	assert.NoFileExists(t, string(path))
}

func TestTUIEditor_EditInEditorWithAnEmptyEditorIsAnError(t *testing.T) {
	t.Parallel()

	msg, ok := editInEditor(t.Context(), "", "x")().(tuiEditMsg)
	require.True(t, ok)
	require.Error(t, msg.err)
}
