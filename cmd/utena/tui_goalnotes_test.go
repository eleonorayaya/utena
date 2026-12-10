package main

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/api"
)

// goalNotesModel is the Goal page of ut-p1 with three notes, an approver and a holder.
func goalNotesModel(t *testing.T, f *tuiFake, opts tuiOptions) *tuiModel {
	t.Helper()
	f.list = tuiFixture()
	f.list.Items[0].Notes = "first note\nsecond note\nthird note"
	f.list.Items[0].Approver = "person:ada"
	f.list.Items[0].Assignee = "ws-one.boss"
	f.showFn = func(id string) (api.WorkShowResponse, error) {
		return api.WorkShowResponse{Item: api.WorkItem{ID: id, Notes: f.list.Items[0].Notes}}, nil
	}
	m := newTestModel(f, opts, 100, 30)
	press(m, "g")
	settle(m, press(m, "enter"))
	require.Equal(t, screenGoal, m.screen)
	return m
}

func TestTUIGoal_HeaderNamesTheOwnerAndTheWorkspace(t *testing.T) {
	t.Parallel()

	m := goalNotesModel(t, &tuiFake{}, tuiOptions{})
	assert.Contains(t, plain(m), "owner ada · runs in ws-one")
}

func TestTUIGoal_NotesShowInFullWithNoCut(t *testing.T) {
	t.Parallel()

	f := &tuiFake{}
	m := goalNotesModel(t, f, tuiOptions{})
	var all []string
	for i := range 20 {
		all = append(all, fmt.Sprintf("note number %d", i+1))
	}
	f.list.Items[0].Notes = strings.Join(all, "\n")
	settle(m, press(m, "r"))
	for range 25 {
		press(m, "k")
	}
	view := plain(m)
	assert.Contains(t, view, "note number 1")
	for range 25 {
		press(m, "j")
	}
	assert.Contains(t, plain(m), "note number 20", "every note is reachable by scrolling")
}

func TestTUIGoal_AddingANoteSavesWhatTheEditorWrote(t *testing.T) {
	t.Parallel()

	f := &tuiFake{editMsg: tuiEditMsg{text: "a brand new note\n"}}
	m := goalNotesModel(t, f, tuiOptions{editor: "vi"})
	cmd := press(m, "n")
	require.Equal(t, screenGoal, m.screen, "n adds a note here, it does not go Home")
	assert.Equal(t, [][2]string{{"vi", ""}}, f.edits)
	assert.NotContains(t, plain(m), "add note:  ⏎", "no one-line prompt when an editor is set")
	_, save := m.Update(cmd())
	_, reread := m.Update(save())
	settle(m, reread)
	assert.Equal(t, []string{"ut-p1 add a brand new note"}, f.noteOps)
}

func TestTUIGoal_AddingANoteWithNoEditorUsesOneLine(t *testing.T) {
	t.Parallel()

	f := &tuiFake{}
	m := goalNotesModel(t, f, tuiOptions{})
	press(m, "n")
	assert.Empty(t, f.edits)
	typeText(m, "typed here")
	assert.Contains(t, plain(m), "add note: typed here")
	_, save := m.Update(press(m, "enter")())
	_ = save
	assert.Equal(t, []string{"ut-p1 add typed here"}, f.noteOps)
}

func TestTUIGoal_AnEmptyEditorSavesNothing(t *testing.T) {
	t.Parallel()

	f := &tuiFake{editMsg: tuiEditMsg{text: "  \n"}}
	m := goalNotesModel(t, f, tuiOptions{editor: "vi"})
	m.Update(press(m, "n")())
	assert.Empty(t, f.noteOps)
	assert.Contains(t, plain(m), "left nothing")
}

func TestTUIGoal_EditOpensTheEditorOnTheSelectedNoteOnly(t *testing.T) {
	t.Parallel()

	f := &tuiFake{editMsg: tuiEditMsg{text: "second, rewritten\n"}}
	m := goalNotesModel(t, f, tuiOptions{editor: "vi"})
	press(m, "tab")
	press(m, "j")
	assert.Contains(t, plain(m), "›  second note")
	cmd := press(m, "e")
	assert.Equal(t, [][2]string{{"vi", "second note"}}, f.edits, "only that note goes to the editor")
	_, save := m.Update(cmd())
	save()
	assert.Equal(t, []string{"ut-p1 2 edit second, rewritten"}, f.noteOps)
}

func TestTUIGoal_AnUnchangedEditSavesNothing(t *testing.T) {
	t.Parallel()

	f := &tuiFake{editMsg: tuiEditMsg{text: "first note\n"}}
	m := goalNotesModel(t, f, tuiOptions{editor: "vi"})
	press(m, "tab")
	m.Update(press(m, "e")())
	assert.Empty(t, f.noteOps)
}

func TestTUIGoal_EditorFailureKeepsTheNote(t *testing.T) {
	t.Parallel()

	f := &tuiFake{editMsg: tuiEditMsg{err: errors.New("exit 1")}}
	m := goalNotesModel(t, f, tuiOptions{editor: "vi"})
	press(m, "tab")
	m.Update(press(m, "e")())
	assert.Empty(t, f.noteOps)
	assert.Contains(t, plain(m), "The editor failed")
}

func TestTUIGoal_RemoveAsksThenRemovesTheSelectedNote(t *testing.T) {
	t.Parallel()

	f := &tuiFake{}
	m := goalNotesModel(t, f, tuiOptions{editor: "vi"})
	press(m, "tab")
	press(m, "j")
	press(m, "j")
	press(m, "x")
	assert.Contains(t, plain(m), "remove note 3?")
	assert.Empty(t, f.noteOps, "nothing is removed before the confirm")
	press(m, "esc")
	assert.Empty(t, f.noteOps)
	press(m, "x")
	press(m, "y")()
	assert.Equal(t, []string{"ut-p1 3 remove"}, f.noteOps)
}

func TestTUIGoal_EAndXNeedASelectedNote(t *testing.T) {
	t.Parallel()

	f := &tuiFake{}
	m := goalNotesModel(t, f, tuiOptions{editor: "vi"})
	press(m, "e")
	press(m, "x")
	assert.Empty(t, f.edits)
	assert.Contains(t, plain(m), "select a note")
}

func TestTUIGoal_KeysMoveFromNotesIntoTasksAndBack(t *testing.T) {
	t.Parallel()

	m := goalNotesModel(t, &tuiFake{}, tuiOptions{})
	assert.False(t, m.inNotes())
	press(m, "k")
	assert.True(t, m.inNotes())
	assert.Equal(t, 2, m.goalNote, "k from the first task lands on the last note")
	press(m, "j")
	assert.False(t, m.inNotes())
	press(m, "enter")
	assert.Equal(t, screenItem, m.screen)
}

func TestTUIGoal_NotesEditedOnTheItemUseTheSameEditorPath(t *testing.T) {
	t.Parallel()

	f := &tuiFake{editMsg: tuiEditMsg{text: "changed\n"}}
	f.showFn = func(id string) (api.WorkShowResponse, error) {
		return api.WorkShowResponse{Item: api.WorkItem{ID: id, Notes: "one\ntwo"}}, nil
	}
	f.list = tuiFixture()
	m := newTestModel(f, tuiOptions{editor: "vi"}, 100, 30)
	press(m, "g")
	press(m, "enter")
	settle(m, press(m, "enter"))
	require.Equal(t, screenItem, m.screen)
	press(m, "e")
	cmd := press(m, "2")
	assert.Equal(t, [][2]string{{"vi", "two"}}, f.edits)
	_, save := m.Update(cmd())
	save()
	assert.Equal(t, []string{"ut-p1.1 2 edit changed"}, f.noteOps)
}

func TestTUIGoal_AttachmentsShowByFileName(t *testing.T) {
	t.Parallel()

	docs := []api.Artifact{goalDoc(), {Item: "ut-d", Name: "data.bin", Version: 1, ContentType: "application/octet-stream", Size: 9}}
	m, _ := goalDocsModel(t, &docs, nil, 120, 35)
	view := plain(m)
	assert.Contains(t, view, "ATTACHMENTS")
	assert.Contains(t, view, "1 ▤ spec.md")
	assert.NotContains(t, view, "spec.md@1")
	assert.NotContains(t, view, "20 bytes")
}

func TestTUIGoal_PageGoldens(t *testing.T) {
	t.Parallel()

	f := &tuiFake{}
	m := goalNotesModel(t, f, tuiOptions{editor: "vi"})
	golden(t, "tui_goalpage_tasks_selected_100x30", plain(m))
	press(m, "k")
	checkShape(t, plain(m), 100, 30)
	golden(t, "tui_goalpage_note_selected_100x30", plain(m))
	press(m, "x")
	golden(t, "tui_goalpage_note_remove_confirm_100x30", plain(m))
	f2 := &tuiFake{}
	m2 := goalNotesModel(t, f2, tuiOptions{})
	press(m2, "n")
	typeText(m2, "a note typed in the one-line prompt")
	golden(t, "tui_goalpage_add_prompt_100x30", plain(m2))
}

func TestTUIGoal_ASmallScreenKeepsTheHeaderAndTheSelectedNote(t *testing.T) {
	t.Parallel()

	f := &tuiFake{}
	m := goalNotesModel(t, f, tuiOptions{})
	var all []string
	for i := range 20 {
		all = append(all, fmt.Sprintf("note number %d", i+1))
	}
	f.list.Items[0].Notes = strings.Join(all, "\n")
	m.Update(tea.WindowSizeMsg{Width: 60, Height: 14})
	settle(m, press(m, "r"))
	for range 10 {
		press(m, "k")
	}
	view := plain(m)
	checkShape(t, view, 60, 14)
	assert.Contains(t, view, "owner ada · runs in ws-one", "the header stays while the notes scroll")
	assert.Contains(t, view, "› ")
	assert.NotContains(t, view, "+-")
}

func TestTUIGoal_OpensAtTheTopOn24Rows(t *testing.T) {
	t.Parallel()

	f := &tuiFake{}
	f.list = tuiFixture()
	var all []string
	for i := range 30 {
		all = append(all, fmt.Sprintf("note number %d", i+1))
	}
	f.list.Items[0].Notes = strings.Join(all, "\n")
	f.list.Items[0].Approver = "person:ada"
	f.list.Items[0].Assignee = "ws-one.boss"
	f.showFn = func(id string) (api.WorkShowResponse, error) {
		return api.WorkShowResponse{Item: api.WorkItem{ID: id, Notes: f.list.Items[0].Notes}}, nil
	}
	m := newTestModel(f, tuiOptions{}, 100, 24)
	press(m, "g")
	settle(m, press(m, "enter"))
	view := plain(m)
	checkShape(t, view, 100, 24)
	assert.Contains(t, view, "owner ada · runs in ws-one")
	assert.Contains(t, view, "NOTES")
	assert.Contains(t, view, "note number 1\n", "the first note is in view")
	assert.Contains(t, view, "more")
	assert.True(t, m.inNotes(), "the cursor is in view, on the first note")
	assert.Equal(t, 0, m.goalNote)
	for range 30 {
		press(m, "j")
	}
	assert.Contains(t, plain(m), "Move work storage to one shared server?", "the view scrolls when the cursor leaves it")
	for range 3 {
		press(m, "j")
	}
	assert.Contains(t, plain(m), "Move work storage", "moving within the tasks keeps them in view")
}

func TestTUIGoal_ShortNotesOn24RowsKeepTheCursorOnTheFirstTask(t *testing.T) {
	t.Parallel()

	f := &tuiFake{}
	m := goalNotesModel(t, f, tuiOptions{})
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 24})
	view := plain(m)
	assert.False(t, m.inNotes())
	assert.Contains(t, view, "NOTES")
	assert.Contains(t, view, "first note")
	assert.Contains(t, view, "Move work storage to one shared server?")
}

func TestTUIGoal_PPausesTheSelectedTaskThroughTheItemsPath(t *testing.T) {
	t.Parallel()

	f := &tuiFake{}
	m := goalNotesModel(t, f, tuiOptions{})
	press(m, "p")
	require.Equal(t, screenItem, m.screen)
	require.Equal(t, "ut-p1.1", m.item.wait.id)
	require.Equal(t, ansText, m.item.ans.mode, "the Item's pause prompt")
	typeLine(m, "waiting for the vendor")
	press(m, "enter")
	require.Equal(t, ansConfirm, m.item.ans.mode)
	assert.Contains(t, plain(m), "utena work pause ut-p1.1 'waiting for the vendor'")
	assert.Empty(t, f.answers, "nothing is sent before the confirm")
	drive(m, press(m, "y"))
	assert.Equal(t, [][3]string{{"ut-p1.1", "pause", "waiting for the vendor"}}, f.answers)
}

func TestTUIGoal_PNeedsATaskRow(t *testing.T) {
	t.Parallel()

	f := &tuiFake{}
	m := goalNotesModel(t, f, tuiOptions{})
	press(m, "tab")
	press(m, "p")
	assert.Equal(t, screenGoal, m.screen)
	assert.Contains(t, plain(m), "select a task to pause")
}
