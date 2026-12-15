package keybar_test

import (
	"testing"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/eleonorayaya/utena/internal/tui/components/keybar"
	"github.com/eleonorayaya/utena/internal/tui/keymap"
	"github.com/eleonorayaya/utena/internal/tui/theme"
	"github.com/eleonorayaya/utena/internal/tui/tuitest"
)

func host(keys ...key.Binding) func(th *theme.Theme) *tuitest.Host {
	return func(th *theme.Theme) *tuitest.Host {
		m := keybar.New(keys...)
		return &tuitest.Host{
			Theme: th,
			OnMsg: func(msg tea.Msg) tea.Cmd {
				var cmd tea.Cmd
				m, cmd = m.Update(msg)
				return cmd
			},
			Draw: func(t *theme.Theme) string { return m.View(t) },
		}
	}
}

func TestKeyBarGolden(t *testing.T) {
	next, open, more := keymap.Bind("n", "next", "n"), keymap.Bind("enter", "open", "enter"), keymap.Bind("?", "more", "?")
	tuitest.Matrix(t, "keys", host(next, open, more))

	off := keymap.Bind("a", "approve", "a")
	off.SetEnabled(false)
	tuitest.Matrix(t, "disabled-key-left-out", host(next, off, more))

	long := keymap.Bind("n", "next thing that needs you", "n")
	tuitest.Matrix(t, "overflow", host(long, open, keymap.Bind("s", "send back with a note", "s"), more))
}
