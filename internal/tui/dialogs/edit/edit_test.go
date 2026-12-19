package edit_test

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/tui/common"
	"github.com/eleonorayaya/utena/internal/tui/dialogs/edit"
	"github.com/eleonorayaya/utena/internal/tui/store/work"
	"github.com/eleonorayaya/utena/internal/tui/tuitest"
)

var item = api.WorkItem{ID: "ut-1", Title: "Old", Description: "why", Acceptance: "done when"}

func send(d common.Overlay, msgs ...tea.Msg) (common.Overlay, tea.Cmd) {
	var cmd tea.Cmd
	for _, m := range msgs {
		d, cmd = d.Update(m)
	}
	return d, cmd
}

// edited runs a command and returns the work.EditMsg it, or a command inside it, makes.
func edited(cmd tea.Cmd) (work.EditMsg, bool) {
	if cmd == nil {
		return work.EditMsg{}, false
	}
	switch m := cmd().(type) {
	case work.EditMsg:
		return m, true
	case tea.BatchMsg:
		for _, c := range m {
			if got, ok := edited(c); ok {
				return got, true
			}
		}
	}
	return work.EditMsg{}, false
}

func enter() tea.Msg { return tea.KeyPressMsg{Code: tea.KeyEnter} }

func TestTheFormStartsOnTheCurrentValues(t *testing.T) {
	v := ansi.Strip(edit.New(tuitest.PlainTheme(), item).View(tuitest.PlainTheme()))
	for _, want := range []string{"Old", "why", "done when"} {
		assert.Contains(t, v, want)
	}
}

func TestTheDialogIsHeadedByTheTitleAndSaves(t *testing.T) {
	d, _ := send(edit.New(tuitest.PlainTheme(), item), tea.WindowSizeMsg{Width: 2, Height: 30})
	v := ansi.Strip(d.View(tuitest.PlainTheme()))
	assert.True(t, strings.HasPrefix(v, "O…\n"), "the title, cut to the width: %q", v)
	assert.NotContains(t, v, "ut-1")
	d, _ = send(edit.New(tuitest.PlainTheme(), item), tea.WindowSizeMsg{Width: 60, Height: 30})
	v = ansi.Strip(d.View(tuitest.PlainTheme()))
	assert.True(t, strings.HasPrefix(v, "Old\n"))
	assert.Contains(t, v, "enter  Save")
}

func TestEnterSendsOnlyWhatChanged(t *testing.T) {
	_, cmd := send(edit.New(tuitest.PlainTheme(), item), tuitest.Key('!'), enter())
	got, ok := edited(cmd)
	require.True(t, ok)
	title := "Old!"
	assert.Equal(t, work.EditMsg{ID: "ut-1", Title: &title}, got)
}

func TestAnUnchangedEditIsRefusedInTheForm(t *testing.T) {
	d, cmd := send(edit.New(tuitest.PlainTheme(), item), enter())
	_, ok := edited(cmd)
	assert.False(t, ok)
	assert.Contains(t, ansi.Strip(d.View(tuitest.PlainTheme())), "nothing changed")
}

func TestTabsInATextAreNotRewrittenByAnEditOfTheTitle(t *testing.T) {
	tabbed := api.WorkItem{ID: "ut-2", Title: "Old", Description: "a\tb", Acceptance: "c\td"}
	d := edit.New(tuitest.PlainTheme(), tabbed)
	_, cmd := send(d, enter())
	_, ok := edited(cmd)
	assert.False(t, ok, "untouched: nothing changed")

	_, cmd = send(edit.New(tuitest.PlainTheme(), tabbed), tuitest.Key('!'), enter())
	got, ok := edited(cmd)
	require.True(t, ok)
	title := "Old!"
	assert.Equal(t, work.EditMsg{ID: "ut-2", Title: &title}, got, "the title only")
}

func TestARealChangeToATextWithTabsIsSent(t *testing.T) {
	tabbed := api.WorkItem{ID: "ut-2", Title: "Old", Description: "a\tb"}
	_, cmd := send(edit.New(tuitest.PlainTheme(), tabbed), tea.KeyPressMsg{Code: tea.KeyTab}, tuitest.Key('x'), tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl})
	got, ok := edited(cmd)
	require.True(t, ok)
	require.NotNil(t, got.Description)
	assert.Contains(t, *got.Description, "x")
	assert.Nil(t, got.Title)
	assert.Nil(t, got.Acceptance)
}

func TestATrailingSpaceInTheTitleIsNoEdit(t *testing.T) {
	d, cmd := send(edit.New(tuitest.PlainTheme(), item), tuitest.Key(' '), enter())
	_, ok := edited(cmd)
	assert.False(t, ok)
	assert.Contains(t, ansi.Strip(d.View(tuitest.PlainTheme())), "nothing changed")
}

func TestClearingTheDescriptionIsRefusedInTheForm(t *testing.T) {
	msgs := []tea.Msg{tea.KeyPressMsg{Code: tea.KeyTab}}
	for range "why" {
		msgs = append(msgs, tea.KeyPressMsg{Code: tea.KeyBackspace})
	}
	d, cmd := send(edit.New(tuitest.PlainTheme(), item), append(msgs, tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl})...)
	_, ok := edited(cmd)
	assert.False(t, ok)
	assert.Contains(t, ansi.Strip(d.View(tuitest.PlainTheme())), "description must not be empty")
}

func TestAnEmptyTitleIsRefusedInTheForm(t *testing.T) {
	msgs := []tea.Msg{}
	for range "Old" {
		msgs = append(msgs, tea.KeyPressMsg{Code: tea.KeyBackspace})
	}
	d, cmd := send(edit.New(tuitest.PlainTheme(), item), append(msgs, enter())...)
	_, ok := edited(cmd)
	assert.False(t, ok)
	assert.Contains(t, ansi.Strip(d.View(tuitest.PlainTheme())), "a title is needed")
}
