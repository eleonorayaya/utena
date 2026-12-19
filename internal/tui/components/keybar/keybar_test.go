package keybar_test

import (
	"strings"
	"testing"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/tui/components/keybar"
	"github.com/eleonorayaya/utena/internal/tui/keymap"
	"github.com/eleonorayaya/utena/internal/tui/theme"
	"github.com/eleonorayaya/utena/internal/tui/tuitest"
)

// host runs a key bar as a program, given the key maps to draw.
func host(th *theme.Theme, maps ...keymap.KeyMap) *tuitest.Host {
	var m keybar.Model
	return &tuitest.Host{
		Theme: th,
		OnMsg: func(msg tea.Msg) tea.Cmd {
			var cmd tea.Cmd
			m, cmd = m.Update(msg)
			return cmd
		},
		Draw: func(t *theme.Theme) string { return m.View(t, "", maps...) },
	}
}

func text(t *testing.T, width int, keys ...key.Binding) string {
	t.Helper()
	h, ok := tuitest.Run(t, host(tuitest.PlainTheme(), short(keys...)), width, 4).(*tuitest.Host)
	require.True(t, ok)
	return ansi.Strip(h.Frame())
}

func short(keys ...key.Binding) keymap.KeyMap { return keymap.PageKeys{Short: keys} }

var (
	next = keymap.Bind("n", "next", "n")
	open = keymap.Bind("enter", "open", "enter")
	more = keymap.Bind("?", "more", "?")
)

func TestNavigationKeysAreLeftOutOfTheBarButStayInTheFullHelp(t *testing.T) {
	km := keymap.PageKeys{
		Short: []key.Binding{
			keymap.Bind("j", "down", "j", "down"), keymap.Bind("k", "up", "k", "up"),
			keymap.Bind("h", "old side", "h", "left"), keymap.Bind("pgup", "scroll up", "pgup", "ctrl+u"),
			next, open,
		},
		Full: [][]key.Binding{{keymap.Bind("j", "down", "j", "down")}},
	}
	got := text(t, 80, km.Short...)
	assert.Contains(t, got, "n next")
	assert.Contains(t, got, "enter open")
	for _, s := range []string{"down", "up", "old side", "scroll"} {
		assert.NotContains(t, got, s)
	}
	assert.Len(t, km.FullHelp()[0], 1)
}

func TestTheKeysOfSeveralMapsAreDrawnOnOneLineSeparatedByThreeSpaces(t *testing.T) {
	h, ok := tuitest.Run(t, host(tuitest.PlainTheme(), short(next, open), short(more)), 80, 4).(*tuitest.Host)
	require.True(t, ok)
	assert.Equal(t, "n next   enter open   ? more", ansi.Strip(h.Frame()))
}

func TestWhatDoesNotFitAt46ColumnsIsCutAtAKeyWithAnEllipsisAndMoreStays(t *testing.T) {
	long := keymap.Bind("n", "next thing that needs you", "n")
	got := text(t, 46, long, open, keymap.Bind("s", "send back with a note", "s"), more)
	assert.Equal(t, "n next thing that needs you …   ? more", got)
}

func TestAKeyIsDrawnInTheTextRoleAndItsWordInTheMutedRole(t *testing.T) {
	th := tuitest.RoleTheme()
	h, ok := tuitest.Run(t, host(th, short(next)), 80, 4).(*tuitest.Host)
	require.True(t, ok)
	assert.Contains(t, h.Frame(), "\x1b[1;38;2;34;185;48mn\x1b[m", "bold, in the text role")
	tuitest.RequireFg(t, th, h.Frame(), theme.RoleTextMuted, "next")
}

func TestAStatusIsDrawnInTheErrorRole(t *testing.T) {
	th := tuitest.RoleTheme()
	var m keybar.Model
	m, _ = m.Update(tea.WindowSizeMsg{Width: 40, Height: 1})
	tuitest.RequireFg(t, th, m.View(th, "offline", short(next)), theme.RoleError, "offline")
}

func TestAStatusSitsAtTheRight(t *testing.T) {
	var m keybar.Model
	m, _ = m.Update(tea.WindowSizeMsg{Width: 40, Height: 1})
	got := ansi.Strip(m.View(tuitest.PlainTheme(), "offline · updated 14:03", short(next, more)))
	assert.Equal(t, "n next   ? more  offline · updated 14:03", got)
	assert.Equal(t, 40, ansi.StringWidth(got))
}

func TestADisabledKeyIsLeftOut(t *testing.T) {
	off := keymap.Bind("a", "approve", "a")
	off.SetEnabled(false)
	assert.Equal(t, "n next   ? more", text(t, 80, next, off, more))
}

func TestAKeyBarThatDoesNotFitEndsInAnEllipsis(t *testing.T) {
	got := text(t, 30, keymap.Bind("n", "next thing that needs you", "n"), open)
	assert.LessOrEqual(t, ansi.StringWidth(got), 30)
	assert.Contains(t, got, "…")
}

func TestTheShortKeysOfEachMapAreDrawnInTurn(t *testing.T) {
	h, ok := tuitest.Run(t, host(tuitest.PlainTheme(), keymap.PageKeys{Short: []key.Binding{next, open}, Full: [][]key.Binding{{next, open, more}}}, short(more)), 80, 4).(*tuitest.Host)
	require.True(t, ok)
	assert.Equal(t, "n next   enter open   ? more", ansi.Strip(h.Frame()), "only the short keys")
}

func TestMoreStaysWhenManyKeysAreDropped(t *testing.T) {
	got := text(t, 20, next, open, keymap.Bind("s", "send back", "s"), more)
	assert.LessOrEqual(t, ansi.StringWidth(got), 20)
	assert.Contains(t, got, "…")
	assert.True(t, strings.HasSuffix(got, "? more"), got)
}

func TestAKeyIsBold(t *testing.T) {
	var m keybar.Model
	m, _ = m.Update(tea.WindowSizeMsg{Width: 40, Height: 1})
	out := m.View(tuitest.RoleTheme(), "", short(next))
	assert.Regexp(t, "\x1b\\[[0-9;]*1[0-9;]*m[^\x1b]*n", out, "the key is bold")
}
