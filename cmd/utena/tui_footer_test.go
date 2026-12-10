package main

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func footerOf(m *tuiModel) string {
	lines := strings.Split(plain(m), "\n")
	return lines[len(lines)-1]
}

func TestTUIFooter_AGoalNoteKeepsNEAndXAtEveryWidth(t *testing.T) {
	t.Parallel()

	for _, w := range []int{80, 100, 140} {
		m := goalNotesModel(t, &tuiFake{}, tuiOptions{editor: "vi"})
		m.Update(tea.WindowSizeMsg{Width: w, Height: 30})
		press(m, "k")
		require.True(t, m.inNotes())
		viewHas(t, footerOf(m), "n add", "e edit", "x remove", "? help")
	}
}

func TestTUIFooter_AGoalTaskRowKeepsEnterSpaceAndPAt80(t *testing.T) {
	t.Parallel()

	m := goalNotesModel(t, &tuiFake{}, tuiOptions{})
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 30})
	require.False(t, m.inNotes())
	viewHas(t, footerOf(m), "⏎ open", "space expand", "p pause", "? help")
}

func TestTUIFooter_TheReaderKeepsItsKeysAt80(t *testing.T) {
	t.Parallel()

	m := openViewer(t, docFake(longDoc(40)), tuiOptions{}, 80, 24)
	last := footerOf(m)
	viewHas(t, last, "j/k", "ctrl-f/b", "ctrl-d/u", "g/G", "/ n/N", "m", "]n [n", "? help")
	assert.LessOrEqual(t, len([]rune(last)), 80)
}

func TestTUIFooter_GeneralKeysGoFirstAndHelpListsAll(t *testing.T) {
	t.Parallel()

	m := goalNotesModel(t, &tuiFake{}, tuiOptions{editor: "vi"})
	press(m, "k")
	m.Update(tea.WindowSizeMsg{Width: 60, Height: 30})
	assert.NotContains(t, footerOf(m), "r refresh")
	viewHas(t, footerOf(m), "e edit", "x remove")
	press(m, "?")
	viewHas(t, plain(m), "edit a note", "remove a note")
}

func TestTUIFooter_EAndXWorkOnASelectedNote(t *testing.T) {
	t.Parallel()

	f := &tuiFake{}
	m := goalNotesModel(t, f, tuiOptions{editor: "vi"})
	press(m, "k")
	press(m, "x")
	press(m, "y")()
	assert.Equal(t, []string{"ut-p1 3 remove"}, f.noteOps)
	press(m, "e")
	assert.NotEmpty(t, plain(m))
}
